package ui

import (
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"k2/internal/kube"
	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

type proxyFake struct {
	state string
	*shell.Fake
}

func kindProxyFake(t *testing.T, clusters []string, state string) *proxyFake {
	t.Helper()
	kube.RegistryProxyCAWait = time.Millisecond
	base := kindFake(t, clusters)
	parent := base.Handler
	p := &proxyFake{state: state}
	p.Fake = &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		if r.Name == "kind" && strings.HasPrefix(line, "get nodes --name ") {
			return shell.OK(strings.TrimPrefix(line, "get nodes --name ") + "-control-plane\n")
		}
		if r.Name != "docker" || len(r.Args) == 0 {
			return parent(r)
		}
		switch {
		case r.Args[0] == "inspect" && strings.Contains(line, "k2-registry-proxy"):
			if p.state == "" {
				return shell.Fail(1, "Error: No such object: k2-registry-proxy")
			}
			return shell.OK(`[{"State":{"Status":"` + p.state + `","StartedAt":"2026-11-27T08:00:00Z"},"Config":{"Env":["REGISTRIES=registry.k8s.io gcr.io quay.io ghcr.io"]},"NetworkSettings":{"Networks":{"kind":{}}}}]`)
		case r.Args[0] == "network" && len(r.Args) == 3:
			return shell.OK("[]")
		case r.Args[0] == "run":
			p.state = "running"
			return shell.OK("deadbeef")
		case r.Args[0] == "start":
			p.state = "running"
			return shell.OK("k2-registry-proxy")
		case r.Args[0] == "stop" && strings.Contains(line, "k2-registry-proxy"):
			p.state = "exited"
			return shell.OK("k2-registry-proxy")
		case r.Args[0] == "rm":
			p.state = ""
			return shell.OK("k2-registry-proxy")
		case r.Args[0] == "exec" && len(r.Args) > 1 && r.Args[1] == "k2-registry-proxy":
			return shell.OK("-----BEGIN CERTIFICATE-----\nx\n-----END CERTIFICATE-----\n")
		case r.Args[0] == "logs" && strings.Contains(line, "k2-registry-proxy"):
			return shell.OK("proxy ready\nGET /v2/ cached\n")
		}
		return parent(r)
	}}
	return p
}

func proxyModel(t *testing.T, f *proxyFake) model {
	t.Helper()
	m := appModel(t, f.Fake)
	m.cfg.Kind.RegistryProxy.CacheDir = t.TempDir()
	return m
}

func proxyCalls(f *shell.Fake, sub string) []string {
	var out []string
	for _, c := range f.Calls() {
		if c.Name == "docker" && strings.Contains(strings.Join(c.Args, " "), sub) {
			out = append(out, strings.Join(c.Args, " "))
		}
	}
	return out
}

func TestKindProxyShortcutWorksWithNoClusters(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "")
	m := open(t, proxyModel(t, f), "kind")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "no kind clusters") || !strings.Contains(view, "p for a registry proxy") {
		t.Fatalf("empty view:\n%s", view)
	}
	m = pressSettle(t, m, "p")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "set up registry proxy k2-registry-proxy?") {
		t.Fatalf("confirm %+v", m.dlg)
	}
	view = ansi.Strip(m.View())
	for _, want := range []string{"rpardini/docker-registry-proxy:0.8.0", "registry.k8s.io", "ghcr.io"} {
		if !strings.Contains(view, want) {
			t.Fatalf("confirm lacks %q:\n%s", want, view)
		}
	}
	m = pressSettle(t, m, "y")
	run := proxyCalls(f.Fake, "run -d --name k2-registry-proxy")
	if len(run) != 1 || !strings.Contains(run[0], "--network kind") || !strings.Contains(run[0], "REGISTRIES=registry.k8s.io gcr.io quay.io ghcr.io") {
		t.Fatalf("run %v", run)
	}
	if !m.kindProxy.Running() || !m.kindProxySelected() || m.kindProxyOp != "" {
		t.Fatalf("proxy %+v sel %d op %q", m.kindProxy, m.vs.kindSel, m.kindProxyOp)
	}
	view = ansi.Strip(m.View())
	for _, want := range []string{"registry proxy", "k2-registry-proxy", "running", "not a cluster", "docker.io"} {
		if !strings.Contains(view, want) {
			t.Fatalf("card lacks %q:\n%s", want, view)
		}
	}
	m = pressSettle(t, m, "p")
	if m.dlg != nil || !strings.Contains(m.status, "already running") {
		t.Fatalf("second p: dlg %+v status %q", m.dlg, m.status)
	}
}

func TestKindProxyStartsStoppedContainer(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, []string{"lab"}, "exited")
	m := open(t, proxyModel(t, f), "kind")
	if !strings.Contains(ansi.Strip(m.View()), "exited") {
		t.Fatalf("stopped card missing:\n%s", ansi.Strip(m.View()))
	}
	m = pressSettle(t, m, "p")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "start registry proxy") {
		t.Fatalf("confirm %+v", m.dlg)
	}
	m = pressSettle(t, m, "y")
	if len(proxyCalls(f.Fake, "start k2-registry-proxy")) != 1 || len(proxyCalls(f.Fake, "run -d")) != 0 {
		t.Fatalf("calls %v", f.Calls())
	}
}

func TestKindProxyReadOnlyBlocks(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "running")
	m := open(t, proxyModel(t, f), "kind")
	m.readOnly = true
	m = pressSettle(t, m, "p")
	if m.dlg != nil || !strings.Contains(m.status, "read-only") {
		t.Fatalf("p in read-only: dlg %+v status %q", m.dlg, m.status)
	}
	m.selectKindProxy()
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg != nil || len(proxyCalls(f.Fake, "rm -f")) != 0 {
		t.Fatalf("ctrl+d in read-only: dlg %+v", m.dlg)
	}
	m.readOnly = false
	m.kindProxy = kube.ProxyStatus{}
	m = pressSettle(t, m, "p")
	if m.dlg == nil {
		t.Fatal("p should ask once read-only is off")
	}
}

func TestKindProxyCardSelectionLogsAndBack(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, []string{"lab"}, "running")
	m := open(t, proxyModel(t, f), "kind")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "lab") || !strings.Contains(view, "registry proxy") || !strings.Contains(view, "up ") {
		t.Fatalf("view:\n%s", view)
	}
	if m.kindCardCount() != 2 || m.kindProxySelected() {
		t.Fatalf("count %d sel %d", m.kindCardCount(), m.vs.kindSel)
	}
	m = pressSettle(t, m, "j")
	if !m.kindProxySelected() {
		t.Fatalf("j should reach the proxy card, sel %d", m.vs.kindSel)
	}
	if _, ok := m.selectedKind(); ok {
		t.Fatal("proxy card is not a cluster")
	}
	m = pressSettle(t, m, "j")
	if !m.kindProxySelected() {
		t.Fatal("proxy is the last card")
	}
	m = pressSettle(t, m, " ")
	if !strings.Contains(m.status, "not a cluster") || m.context != "kind-dev" {
		t.Fatalf("space on proxy: status %q ctx %s", m.status, m.context)
	}
	m = pressSettle(t, m, "e")
	if m.dlg != nil || !strings.Contains(m.status, "not a cluster") {
		t.Fatalf("e on proxy: dlg %+v", m.dlg)
	}
	m = pressSettle(t, m, "enter")
	if m.stage != "kindlog" || m.vs.kindLog != kindProxyLog || m.subject != "registry proxy" {
		t.Fatalf("logs stage %s log %q subject %q", m.stage, m.vs.kindLog, m.subject)
	}
	if got := proxyCalls(f.Fake, "logs --tail 200 -f k2-registry-proxy"); len(got) != 1 {
		t.Fatalf("logs %v", got)
	}
	if !strings.Contains(m.logText, "proxy ready") {
		t.Fatalf("log text %q", m.logText)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "kind" || !m.kindProxySelected() {
		t.Fatalf("back: stage %s sel %d", m.stage, m.vs.kindSel)
	}
	m = pressSettle(t, m, "enter")
	if m.stage != "kindlog" || m.vs.kindLog != kindProxyLog {
		t.Fatalf("reopen stage %s log %q", m.stage, m.vs.kindLog)
	}
	if got := proxyCalls(f.Fake, "logs --tail 200 -f k2-registry-proxy"); len(got) != 2 {
		t.Fatalf("reopen logs %v", got)
	}
	if !strings.Contains(m.logText, "proxy ready") {
		t.Fatalf("reopen log text %q", m.logText)
	}
}

func TestKindProxyRemoveKeepsCacheAndClusterDeleteKeepsProxy(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, []string{"lab"}, "running")
	m := open(t, proxyModel(t, f), "kind")
	m = selectKindTile(t, m, "lab")
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "delete kind cluster lab?") {
		t.Fatalf("cluster delete %+v", m.dlg)
	}
	m = pressSettle(t, m, "y")
	if len(proxyCalls(f.Fake, "rm -f")) != 0 || !m.kindProxy.Running() {
		t.Fatal("deleting a cluster must not touch the proxy")
	}
	m.selectKindProxy()
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg == nil || !m.dlg.danger || !strings.Contains(m.dlg.ask, "remove registry proxy k2-registry-proxy?") {
		t.Fatalf("proxy delete %+v", m.dlg)
	}
	if view := ansi.Strip(m.View()); !strings.Contains(strings.Join(m.dlg.details, " "), "stay on disk") || !strings.Contains(view, "stay on") {
		t.Fatalf("confirm should say the cache stays:\n%s", view)
	}
	m = pressSettle(t, m, "y")
	if len(proxyCalls(f.Fake, "rm -f k2-registry-proxy")) != 1 {
		t.Fatalf("rm %v", f.Calls())
	}
	if m.kindProxyShown() || !strings.Contains(m.status, "cache kept") {
		t.Fatalf("after remove: %+v status %q", m.kindProxy, m.status)
	}
}

func TestKindCreateCacheToggleDefaults(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "")
	m := open(t, proxyModel(t, f), "kind")
	m = pressSettle(t, m, "A")
	if m.dlg == nil || helmFieldOn(m.dlg, "cache") {
		t.Fatalf("cache should default to no without a running proxy: %+v", m.dlg)
	}
	if !strings.Contains(ansi.Strip(m.View()), "registry cache") {
		t.Fatalf("form lacks registry cache:\n%s", ansi.Strip(m.View()))
	}
	m.dlg = nil
	f.state = "running"
	m = pressSettle(t, m, "r")
	m = pressSettle(t, m, "A")
	if m.dlg == nil || !helmFieldOn(m.dlg, "cache") {
		t.Fatalf("cache should default to yes with a running proxy")
	}
	m = focusKindField(t, m, "cache")
	m = pressSettle(t, m, " ")
	if helmFieldOn(m.dlg, "cache") {
		t.Fatal("space should toggle cache off")
	}
	if !strings.Contains(ansi.Strip(m.View()), "space toggle") {
		t.Fatalf("footer:\n%s", ansi.Strip(m.View()))
	}
}

func TestKindCreateWithCacheStartsProxyAndWiresNodes(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "")
	m := open(t, proxyModel(t, f), "kind")
	m = pressSettle(t, m, "A")
	m = focusKindField(t, m, "cache")
	m = pressSettle(t, m, " ")
	next, cmd := m.submitKindForm()
	m = settle(t, next.(model), cmd)
	view := ansi.Strip(m.View())
	if m.dlg == nil || !strings.Contains(view, kindDetail("registry cache", "yes (k2-registry-proxy) · starts first")) {
		t.Fatalf("confirm lacks registry cache:\n%s", view)
	}
	m = pressSettle(t, m, "y")
	if len(kindCalls(f.Fake, "create cluster")) != 1 {
		t.Fatalf("create %v", kindCalls(f.Fake, "create cluster"))
	}
	if len(proxyCalls(f.Fake, "run -d --name k2-registry-proxy")) != 1 {
		t.Fatalf("proxy not started: %v", f.Calls())
	}
	ca := proxyCalls(f.Fake, "exec -i k2-control-plane sh -c cat > /usr/local/share/ca-certificates/docker_registry_proxy.crt")
	drop := proxyCalls(f.Fake, "exec -i k2-control-plane sh -c mkdir -p /etc/systemd/system/containerd.service.d")
	if len(ca) != 1 || len(drop) != 1 {
		t.Fatalf("node wiring ca=%v drop=%v", ca, drop)
	}
	var stdin string
	for _, c := range f.Calls() {
		if c.Name == "docker" && strings.Contains(strings.Join(c.Args, " "), "http-proxy.conf") && strings.TrimSpace(c.Stdin) != "" {
			stdin = c.Stdin
		}
	}
	if !strings.Contains(stdin, "HTTP_PROXY=http://k2-registry-proxy:3128/") || !strings.Contains(stdin, "172.18.0.0/16") || !strings.Contains(stdin, "k2-control-plane") {
		t.Fatalf("drop-in %q", stdin)
	}
	if j := m.kindJobs["k2"]; j != nil && j.status != "running" {
		t.Fatalf("job %+v", j)
	}
	log := kindJobLog(m, "k2")
	if !strings.Contains(log, "starting registry cache") || !strings.Contains(log, "registry cache: k2-registry-proxy") {
		t.Fatalf("log %q", log)
	}
	var runAt, wireAt = -1, -1
	for i, c := range f.Calls() {
		line := strings.Join(c.Args, " ")
		if c.Name == "docker" && strings.Contains(line, "run -d --name k2-registry-proxy") && runAt < 0 {
			runAt = i
		}
		if c.Name == "docker" && strings.Contains(line, "update-ca-certificates") && wireAt < 0 {
			wireAt = i
		}
	}
	if runAt < 0 || wireAt < 0 || runAt > wireAt {
		t.Fatalf("proxy start should precede node wiring: run=%d wire=%d calls=%v", runAt, wireAt, f.Calls())
	}
}

func TestKindCreateWithoutCacheSkipsProxy(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "")
	m := open(t, proxyModel(t, f), "kind")
	m = pressSettle(t, m, "A")
	next, cmd := m.submitKindForm()
	m = settle(t, next.(model), cmd)
	if strings.Contains(ansi.Strip(m.View()), "registry cache") {
		t.Fatalf("confirm should not mention the cache:\n%s", ansi.Strip(m.View()))
	}
	pressSettle(t, m, "y")
	if len(proxyCalls(f.Fake, "run -d")) != 0 || len(proxyCalls(f.Fake, "mkdir -p /etc/systemd/system/containerd.service.d")) != 0 {
		t.Fatalf("calls %v", f.Calls())
	}
}

func TestKindProxyCardRendersDistinctFromClusters(t *testing.T) {
	m := newTestModel(t, testEnv(t), &shell.Fake{})
	m.kindProxy = kube.ProxyStatus{State: "running", StartedAt: now().Add(-3 * time.Hour), Registries: []string{"quay.io"}, CacheOK: true, CacheBytes: 3 << 20}
	out := ansi.Strip(m.renderKindProxy(true, 90))
	for _, want := range []string{"▸  k2-registry-proxy", "⇄ registry proxy", "up 3h", "3.0", "docker.io, quay.io", "http://k2-registry-proxy:3128/"} {
		if !strings.Contains(out, want) {
			t.Fatalf("card lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "control-plane  ") || strings.Contains(out, "⬡") {
		t.Fatalf("proxy card looks like a cluster:\n%s", out)
	}
	if strings.ContainsAny(out, "╭╮╰╯") && strings.HasPrefix(strings.TrimSpace(out), "╭") {
		t.Fatalf("proxy card should be borderless:\n%s", out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "…") {
			t.Fatalf("truncated line %q", line)
		}
	}
	m.kindProxy = kube.ProxyStatus{State: "exited"}
	if out := ansi.Strip(m.renderKindProxy(false, 90)); !strings.Contains(out, "□  exited") || strings.Contains(out, "▸") {
		t.Fatalf("stopped card:\n%s", out)
	}
}

func TestKindCreateStartsRegistryDuringCreate(t *testing.T) {
	withKindCLIs(t)
	f := kindProxyFake(t, nil, "")
	started := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var events []string
	parent := f.Handler
	f.Handler = func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		if r.Name == "kind" && strings.HasPrefix(line, "create cluster") {
			mu.Lock()
			events = append(events, "create-start")
			mu.Unlock()
			<-started
			res := parent(r)
			mu.Lock()
			events = append(events, "create-end")
			mu.Unlock()
			return res
		}
		res := parent(r)
		if r.Name == "docker" && len(r.Args) > 0 && r.Args[0] == "run" {
			mu.Lock()
			events = append(events, "run")
			mu.Unlock()
			once.Do(func() { close(started) })
		}
		return res
	}
	m := open(t, proxyModel(t, f), "kind")
	m = pressSettle(t, m, "A")
	m = focusKindField(t, m, "cache")
	m = pressSettle(t, m, " ")
	next, cmd := m.submitKindForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "y")
	if len(kindCalls(f.Fake, "create cluster")) != 1 {
		t.Fatalf("create %v", kindCalls(f.Fake, "create cluster"))
	}
	if len(proxyCalls(f.Fake, "run -d --name k2-registry-proxy")) != 1 {
		t.Fatalf("proxy not started: %v", f.Calls())
	}
	if len(proxyCalls(f.Fake, "exec -i k2-control-plane sh -c cat > /usr/local/share/ca-certificates/docker_registry_proxy.crt")) != 1 {
		t.Fatalf("node wiring missing: %v", f.Calls())
	}
	mu.Lock()
	got := append([]string(nil), events...)
	mu.Unlock()
	runAt, endAt := -1, -1
	for i, e := range got {
		if e == "run" && runAt < 0 {
			runAt = i
		}
		if e == "create-end" {
			endAt = i
		}
	}
	if runAt < 0 || endAt < 0 || runAt > endAt {
		t.Fatalf("registry should start before kind create finishes: %v", got)
	}
	log := kindJobLog(m, "k2")
	if !strings.Contains(log, "starting registry cache") {
		t.Fatalf("log %q", log)
	}
}

func TestKindDeployPanelShowsRegistryCacheEarly(t *testing.T) {
	withKindCLIs(t)
	m := open(t, proxyModel(t, kindProxyFake(t, nil, "")), "kind")
	m.vs.kindNames = []string{"k2"}
	m.vs.kindNodes = map[string]kube.KindNodes{"k2": {Planes: 1, Workers: 0, Running: 1, Total: 1, Version: "v1.37.0"}}
	m.kindJobs = map[string]*kindJob{"k2": {
		name: "k2", status: "deploying", step: "creating cluster", cacheStart: "starting",
		last: "Waiting ≤ 5m0s for control-plane = Ready", started: now().Add(-19 * time.Second),
		create: true, op: kindOp{name: "k2", cache: true},
	}}
	m.selectKind("k2")
	view := ansi.Strip(m.View())
	for _, want := range []string{"deploying", "19s", "v1.37.0", "creating cluster", "Waiting ≤ 5m0s for control-plane = Ready", "registry cache", "starting"} {
		if !strings.Contains(view, want) {
			t.Fatalf("panel lacks %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "installing charts") {
		t.Fatalf("create wait should not look like charts:\n%s", view)
	}
	if dir := os.Getenv("K2_SHOT"); dir != "" {
		next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 22})
		m = next.(model)
		if err := os.WriteFile(dir+"/k2-kind-registry.ansi", []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
		m.kindJobs["k2"].cacheStart = "ready"
		if err := os.WriteFile(dir+"/k2-kind-registry-ready.ansi", []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestKindStepKeepsKindCreateLines(t *testing.T) {
	cases := map[string]string{
		` • Installing CNI 🔌`:                             "creating cluster",
		` • Installing StorageClass 💾`:                    "creating cluster",
		` • Waiting ≤ 5m0s for control-plane = Ready ⏳`:   "creating cluster",
		`Creating cluster "k2" ...`:                       "creating cluster",
		` • Starting control-plane 🕹️`:                    "creating cluster",
		` • Ensuring node image (kindest/node:v1.37.0) 🖼`: "creating cluster",
		` • Preparing nodes 📦`:                            "creating cluster",
		` • Writing configuration 📜`:                      "creating cluster",
		"helm install metallb metallb/metallb":            "installing metallb",
		"installing charts":                               "installing charts",
	}
	for line, want := range cases {
		if got := kindStep(line); got != want {
			t.Fatalf("%q: got %q want %q", line, got, want)
		}
	}
}

func helmFieldOn(d *dialog, key string) bool {
	for _, f := range d.hfields {
		if f.key == key {
			return f.on
		}
	}
	return false
}
