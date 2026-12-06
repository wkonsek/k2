package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"k2/internal/shell"

	"github.com/charmbracelet/x/ansi"
)

func withHelmCLI(t *testing.T) {
	t.Helper()
	lookPath = func(string) (string, error) { return "/usr/bin/helm", nil }
	t.Cleanup(func() { lookPath = defaultLookPath })
}

const searchOut = `NAME                   	CHART VERSION	APP VERSION	DESCRIPTION
kafbat-ui/kafka-ui     	1.4.0        	v1.2.0     	A UI for Apache Kafka
bitnami/nginx          	18.2.0       	1.27.0     	nginx
`

const searchVers = `NAME                   	CHART VERSION	APP VERSION	DESCRIPTION
kafbat-ui/kafka-ui     	1.4.0        	v1.2.0     	A UI for Apache Kafka
kafbat-ui/kafka-ui     	1.3.1        	v1.1.0     	A UI for Apache Kafka
`

func helmSearchJSON(line string) string {
	type hit struct {
		Name, Version, App, Desc string
	}
	all := []hit{
		{"kafbat-ui/kafka-ui", "1.4.0", "v1.2.0", "A UI for Apache Kafka"},
		{"kafbat-ui/kafka-ui", "1.3.1", "v1.1.0", "A UI for Apache Kafka"},
		{"bitnami/nginx", "18.2.0", "1.27.0", "nginx"},
		{"bitnami/nginx", "1.2.0", "1.25.0", "nginx"},
		{"jetstack/cert-manager", "v1.22.0", "v1.22.0", "cert-manager"},
		{"jetstack/cert-manager", "v1.21.3", "v1.21.3", "cert-manager"},
		{"metrics-server/metrics-server", "3.13.0", "0.8.0", "metrics-server"},
		{"metrics-server/metrics-server", "3.12.0", "0.7.2", "metrics-server"},
		{"metallb/metallb", "0.15.2", "v0.15.2", "metallb"},
		{"metallb/metallb", "0.14.9", "v0.14.9", "metallb"},
		{"sealed-secrets/sealed-secrets", "2.18.0", "0.29.0", "sealed-secrets"},
		{"argo/argo-cd", "8.0.0", "v3.0.0", "argo-cd"},
		{"prometheus-community/kube-prometheus-stack", "70.0.0", "v0.80.0", "kube-prometheus-stack"},
		{"prometheus-community/kube-prometheus-stack", "65.1.0", "v0.77.1", "kube-prometheus-stack"},
		{"istio/base", "1.24.0", "1.24.0", "istio base"},
		{"istio/istiod", "1.24.0", "1.24.0", "istiod"},
	}
	query, versions := "", strings.Contains(line, "--versions")
	f := strings.Fields(line)
	for i, a := range f {
		if a == "repo" && i+1 < len(f) && !strings.HasPrefix(f[i+1], "-") {
			query = f[i+1]
			break
		}
	}
	var rows []hit
	seen := map[string]bool{}
	for _, h := range all {
		if query != "" && h.Name != query && !strings.Contains(h.Name, query) && !strings.HasSuffix(h.Name, "/"+query) {
			continue
		}
		if !versions && seen[h.Name] {
			continue
		}
		seen[h.Name] = true
		rows = append(rows, h)
	}
	var b strings.Builder
	b.WriteByte('[')
	for i, h := range rows {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(`{"name":"` + h.Name + `","version":"` + h.Version + `","app_version":"` + h.App + `","description":"` + h.Desc + `"}`)
	}
	b.WriteByte(']')
	return b.String()
}

func helmSearchReply(line string) string {
	if strings.Contains(line, "-o json") || strings.Contains(line, "-o=json") {
		return helmSearchJSON(line)
	}
	if strings.Contains(line, "--versions") && strings.Contains(line, "kafbat-ui/kafka-ui") {
		return searchVers
	}
	return searchOut
}

const kafkaManifest = `---
apiVersion: v1
kind: Service
metadata:
  name: kafbat-ui
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: kafbat-ui
`

func helmInstallFake(t *testing.T, secrets string) *shell.Fake {
	t.Helper()
	base := appCluster(t)
	var mu sync.Mutex
	cur := secrets
	if cur == "" {
		cur = appHelm()
	}
	parent := base.Handler
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if r.Name == "helm" {
			line := strings.Join(r.Args, " ")
			switch {
			case strings.HasPrefix(line, "search repo"):
				return shell.OK(helmSearchReply(line))
			case strings.HasPrefix(line, "show chart"):
				return shell.OK("apiVersion: v2\nname: kafka-ui\nversion: 1.4.0\n")
			case strings.HasPrefix(line, "repo update"):
				return shell.OK("Hang tight while we grab the latest from your chart repositories...\nUpdate Complete.\n")
			case strings.HasPrefix(line, "show values"):
				return shell.OK("replicaCount: 1\nservice:\n  type: ClusterIP\n")
			case strings.HasPrefix(line, "template "):
				return shell.OK(kafkaManifest)
			case strings.HasPrefix(line, "install "):
				if strings.Contains(line, "already-there") {
					return shell.Fail(1, "Error: cannot re-use a name that is still in use")
				}
				return shell.OK("NAME: kafbat-ui\nNAMESPACE: kafka\nSTATUS: deployed\nREVISION: 1\nNOTES:\nGet the UI:\n  kubectl -n kafka port-forward svc/kafbat-ui 8080:80\n")
			case strings.HasPrefix(line, "upgrade "):
				name, ns := "web", "shop"
				f := strings.Fields(line)
				if len(f) > 1 {
					name = f[1]
				}
				for i, a := range f {
					if a == "-n" && i+1 < len(f) {
						ns = f[i+1]
					}
				}
				return shell.OK("Release \"" + name + "\" has been upgraded. Happy Helming!\nNAME: " + name + "\nNAMESPACE: " + ns + "\nSTATUS: deployed\nREVISION: 3\nNOTES:\nupgraded notes\n")
			default:
				return shell.OK("ok")
			}
		}
		line := strings.Join(r.Args, " ")
		if strings.HasPrefix(line, "get secrets") && strings.Contains(line, "owner=helm") {
			mu.Lock()
			out := cur
			mu.Unlock()
			return shell.OK(out)
		}
		return parent(r)
	}}
}

func TestHelmInstallFormAndPreview(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = pressSettle(t, m, "A")
	if m.dlg == nil || m.dlg.act != "helminstall" {
		t.Fatalf("form %+v", m.dlg)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"helm install", "release", "chart", "version", "namespace", "create ns", "values", "shop"} {
		if !strings.Contains(view, want) {
			t.Fatalf("form lacks %q:\n%s", want, view)
		}
	}
	if strings.Count(view, "^s save and preview") != 1 {
		t.Fatalf("hint should appear once:\n%s", view)
	}
	if strings.Contains(view, "enter preview") {
		t.Fatalf("enter should not submit:\n%s", view)
	}
	setHelmField(m.dlg, "name", "kafbat-ui")
	setHelmField(m.dlg, "chart", "kafbat-ui/kafka-ui")
	setHelmField(m.dlg, "version", "1.4.0")
	setHelmField(m.dlg, "ns", "kafka")
	m.dlg.hcreate = true
	m = settle(t, m, nil)
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	if m.stage != "htpl" || !strings.Contains(m.logText, "Service ×1") || !strings.Contains(m.logText, "kind: Deployment") {
		t.Fatalf("preview stage %s text:\n%s", m.stage, m.logText)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || !m.dlg.danger || !strings.Contains(m.dlg.ask, "install kafbat-ui into kafka?") {
		t.Fatalf("confirm %+v", m.dlg)
	}
	view = ansi.Strip(m.View())
	for _, want := range []string{"helm install", "release kafka/kafbat-ui", "chart kafbat-ui/kafka-ui@1.4.0", "kind-dev", "default no"} {
		if !strings.Contains(view, want) {
			t.Fatalf("confirm lacks %q:\n%s", want, view)
		}
	}
	m = pressSettle(t, m, "enter")
	before := helmVerbCalls(f, "install")
	if len(before) != 0 {
		t.Fatalf("enter installed: %v", before)
	}
	m = pressSettle(t, m, "y")
	got := helmVerbCalls(f, "install")
	if len(got) != 1 || !strings.Contains(got[0], "install kafbat-ui kafbat-ui/kafka-ui -n kafka") || !strings.Contains(got[0], "--create-namespace") || !strings.Contains(got[0], "--version 1.4.0") || !strings.Contains(got[0], "--kube-context kind-dev") {
		t.Fatalf("install args %v", got)
	}
	if strings.Contains(got[0], "--wait") {
		t.Fatal("unexpected --wait")
	}
	view = ansi.Strip(m.View())
	if m.stage != "helm" || m.dlg == nil || m.dlg.act != "helmresult" || m.dlg.danger {
		t.Fatalf("after install stage %s dlg %+v", m.stage, m.dlg)
	}
	if !strings.Contains(m.status, "installed kafbat-ui") || !strings.Contains(view, "port-forward") {
		t.Fatalf("after install status %q view:\n%s", m.status, view)
	}
	for _, want := range []string{"release  kafka/kafbat-ui", "revision 1", "status   deployed", "NOTES"} {
		if !strings.Contains(view, want) {
			t.Fatalf("result lacks %q:\n%s", want, view)
		}
	}
	if m.namespace != "shop" || m.vs.helmAll {
		t.Fatalf("view after install: ns %s all %v", m.namespace, m.vs.helmAll)
	}
	m = pressSettle(t, m, "q")
	if m.dlg != nil || m.stage != "helm" || m.namespace != "shop" {
		t.Fatalf("q left helm: stage %s ns %s dlg %v", m.stage, m.namespace, m.dlg != nil)
	}
}

func TestHelmInstallCommandPrefill(t *testing.T) {
	withHelmCLI(t)
	dir := t.TempDir()
	values := filepath.Join(dir, "values.yaml")
	if err := os.WriteFile(values, []byte("replicaCount: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	next, cmd := m.runCommand("helm install kafbat-ui kafbat-ui/kafka-ui -n kafka --create-namespace -f " + values + " --version 1.4.0")
	m = settle(t, next.(model), cmd)
	if m.dlg == nil || m.dlg.act != "helminstall" {
		t.Fatalf("form %+v status %q", m.dlg, m.status)
	}
	if helmFieldValue(m.dlg, "name") != "kafbat-ui" || helmFieldValue(m.dlg, "chart") != "kafbat-ui/kafka-ui" || helmFieldValue(m.dlg, "version") != "1.4.0" || helmFieldValue(m.dlg, "ns") != "kafka" || !m.dlg.hcreate || helmFieldValue(m.dlg, "values") != values {
		t.Fatalf("prefill name=%s chart=%s ver=%s ns=%s create=%v values=%s", helmFieldValue(m.dlg, "name"), helmFieldValue(m.dlg, "chart"), helmFieldValue(m.dlg, "version"), helmFieldValue(m.dlg, "ns"), m.dlg.hcreate, helmFieldValue(m.dlg, "values"))
	}
}

func TestHelmUpgradePreviewAndConfirm(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m.cfg.Prod = []string{"kind-dev"}
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	if m.dlg == nil || m.dlg.act != "helminstall" || !strings.Contains(m.dlg.title, "upgrade") {
		t.Fatalf("upgrade form %+v", m.dlg)
	}
	if helmFieldValue(m.dlg, "name") != "web" || helmFieldValue(m.dlg, "ns") != "shop" {
		t.Fatalf("locked fields %s %s", helmFieldValue(m.dlg, "name"), helmFieldValue(m.dlg, "ns"))
	}
	for _, f := range m.dlg.hfields {
		if (f.key == "name" || f.key == "chart" || f.key == "ns") && !f.locked {
			t.Fatalf("%s not locked", f.key)
		}
		if f.key == "create" {
			t.Fatal("create-namespace on upgrade")
		}
	}
	if helmFieldValue(m.dlg, "values") == "" {
		t.Fatal("values not prefilled")
	}
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	if m.stage != "htpl" || !strings.Contains(m.logText, "upgrade web") {
		t.Fatalf("upgrade preview %s:\n%s", m.stage, m.logText)
	}
	preview := ansi.Strip(m.View())
	if !strings.Contains(preview, "enter confirm") || !strings.Contains(preview, "esc back") {
		t.Fatalf("htpl hint missing confirm/back:\n%s", preview)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "upgrade web in shop?") {
		t.Fatalf("confirm %+v", m.dlg)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, skull) || !strings.Contains(view, "production") {
		t.Fatalf("prod confirm:\n%s", view)
	}
	m = pressSettle(t, m, "y")
	got := helmVerbCalls(f, "upgrade")
	if len(got) != 1 || !strings.Contains(got[0], "upgrade web") || !strings.Contains(got[0], "-n shop") || strings.Contains(got[0], "--create-namespace") || strings.Contains(got[0], "--wait") {
		t.Fatalf("upgrade args %v", got)
	}
}

func TestHelmValuesOnlyUpgradeShowsPreview(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	path := helmFieldValue(m.dlg, "values")
	ver := helmFieldValue(m.dlg, "version")
	if path == "" || ver != "1.2.0" {
		t.Fatalf("prefill values %q version %q", path, ver)
	}
	before, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(before), "replicas: 3") {
		t.Fatalf("current values %q err %v", before, err)
	}
	if err := os.WriteFile(path, []byte("replicas: 9\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	if m.stage != "htpl" || m.asking() != "" {
		t.Fatalf("preview stage %s confirm %q\n%s", m.stage, m.asking(), m.logText)
	}
	if !strings.Contains(m.logText, "upgrade web") || !strings.Contains(m.logText, "@1.2.0") && !strings.Contains(m.logText, "1.2.0") {
		t.Fatalf("same version preview:\n%s", m.logText)
	}
	if !strings.Contains(m.logText, "=== ~ values (user-supplied)") || !strings.Contains(m.logText, "-replicas: 3") || !strings.Contains(m.logText, "+replicas: 9") {
		t.Fatalf("missing values diff:\n%s", m.logText)
	}
	view := m.View()
	if !strings.Contains(view, okStyle.Render("+replicas: 9")) || !strings.Contains(view, errStyle.Render("-replicas: 3")) {
		t.Fatalf("values diff not colored like the manifest:\n%s", ansi.Strip(view))
	}
}

func TestHelmInstallPreviewShowsAddedValues(t *testing.T) {
	withHelmCLI(t)
	dir := t.TempDir()
	values := filepath.Join(dir, "values.yaml")
	if err := os.WriteFile(values, []byte("replicaCount: 2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = pressSettle(t, m, "A")
	setHelmField(m.dlg, "name", "kafbat-ui")
	setHelmField(m.dlg, "chart", "kafbat-ui/kafka-ui")
	setHelmField(m.dlg, "version", "1.4.0")
	setHelmField(m.dlg, "ns", "kafka")
	setHelmField(m.dlg, "values", values)
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	if m.stage != "htpl" || m.asking() != "" {
		t.Fatalf("preview stage %s confirm %q\n%s", m.stage, m.asking(), m.logText)
	}
	if !strings.Contains(m.logText, "=== + values (user-supplied) (added)") || !strings.Contains(m.logText, "+replicaCount: 2") {
		t.Fatalf("missing added values:\n%s", m.logText)
	}
	if !strings.Contains(m.View(), okStyle.Render("+replicaCount: 2")) {
		t.Fatalf("added values not green:\n%s", ansi.Strip(m.View()))
	}
}

func TestHelmInstallReadOnlyBlocks(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m.readOnly = true
	if got := press(t, m, "A"); got.dlg != nil || !strings.Contains(got.status, "read-only") {
		t.Fatalf("install key: dlg %v status %q", got.dlg != nil, got.status)
	}
	m = selectRow(t, m, "web")
	if got := press(t, m, "u"); got.dlg != nil || !strings.Contains(got.status, "read-only") {
		t.Fatalf("upgrade key: dlg %v status %q", got.dlg != nil, got.status)
	}
	next, cmd := m.runCommand("helm install kafbat-ui kafbat-ui/kafka-ui -n kafka")
	got := settle(t, next.(model), cmd)
	if got.dlg != nil || !strings.Contains(got.status, "read-only") {
		t.Fatalf("cmdline: dlg %v status %q", got.dlg != nil, got.status)
	}
	m.readOnly = false
	m = pressSettle(t, m, "A")
	setHelmField(m.dlg, "name", "kafbat-ui")
	setHelmField(m.dlg, "chart", "kafbat-ui/kafka-ui")
	next, cmd = m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatal("expected confirm")
	}
	m.readOnly = true
	got = press(t, m, "y")
	if len(helmVerbCalls(f, "install")) != 0 || !strings.Contains(got.status, "read-only") {
		t.Fatalf("confirm yes: calls %v status %q", helmVerbCalls(f, "install"), got.status)
	}
}

func TestHelmInstallNeedsCLI(t *testing.T) {
	lookPath = func(string) (string, error) { return "", os.ErrNotExist }
	t.Cleanup(func() { lookPath = defaultLookPath })
	m := open(t, appModel(t, appCluster(t)), "helm")
	m = pressSettle(t, m, "A")
	if m.dlg != nil || !strings.Contains(m.status, "needs the helm CLI") {
		t.Fatalf("status %q dlg %v", m.status, m.dlg != nil)
	}
}

func TestHelmInstallErrorPopup(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = pressSettle(t, m, "A")
	setHelmField(m.dlg, "name", "already-there")
	setHelmField(m.dlg, "chart", "kafbat-ui/kafka-ui")
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter", "y")
	if m.stage != "helm" || m.dlg == nil || m.dlg.act != "helmresult" || !m.dlg.danger || !strings.Contains(strings.Join(m.dlg.details, "\n"), "cannot re-use a name") {
		t.Fatalf("error popup stage %s %+v last %q", m.stage, m.dlg, m.lastErr.text)
	}
	if m.namespace != "shop" {
		t.Fatalf("error switched namespace to %s", m.namespace)
	}
	m = pressSettle(t, m, "esc")
	if m.dlg != nil || m.stage != "helm" {
		t.Fatalf("esc left helm: stage %s dlg %v", m.stage, m.dlg != nil)
	}
}

func TestParseHelmCmd(t *testing.T) {
	op, ok, err := parseHelmCmd("install kafbat-ui kafbat-ui/kafka-ui -n kafka --create-namespace -f values.yaml --version 1.4.0")
	if !ok || err != "" || op.name != "kafbat-ui" || op.chart != "kafbat-ui/kafka-ui" || op.ns != "kafka" || !op.createNS || op.values != "values.yaml" || op.version != "1.4.0" {
		t.Fatalf("%+v ok=%v err=%q", op, ok, err)
	}
	if _, ok, _ := parseHelmCmd("all"); ok {
		t.Fatal("all is not install")
	}
}

func helmVerbCalls(f *shell.Fake, verb string) []string {
	var out []string
	for _, c := range helmCalls(f) {
		if strings.HasPrefix(c, verb+" ") {
			out = append(out, c)
		}
	}
	return out
}

func TestHelmUpgradeValuesPathEllipsis(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m.cfg.UI.SidebarPosition = "left"
	m.refit()
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	if m.dlg == nil {
		t.Fatal("no form")
	}
	long := "/tmp/k2-helm-54192100-very-long-directory-name/kafbat-ui-values.yaml"
	setHelmField(m.dlg, "values", long)
	view := ansi.Strip(m.View())
	if strings.Contains(view, long) {
		t.Fatalf("full path shown:\n%s", view)
	}
	if !strings.Contains(view, "…") || !strings.Contains(view, "values.yaml") {
		t.Fatalf("expected mid ellipsis:\n%s", view)
	}
	if strings.Count(view, "enter versions") != 1 {
		t.Fatalf("version hint should appear once:\n%s", view)
	}
}

func TestHelmFormWalksEveryField(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = pressSettle(t, m, "A")
	walkHelmFields(t, m, "install")

	m = appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	walkHelmFields(t, m, "upgrade")
}

func walkHelmFields(t *testing.T, m model, kind string) {
	t.Helper()
	if m.dlg == nil || m.dlg.act != "helminstall" || len(m.dlg.hfields) == 0 {
		t.Fatalf("%s: no form %+v", kind, m.dlg)
	}
	n := len(m.dlg.hfields)
	start := m.dlg.idx
	unlocked := 0
	for _, f := range m.dlg.hfields {
		if !f.locked {
			unlocked++
		}
		if f.input.Prompt == "" {
			t.Fatalf("%s field %s: input not created with textinput.New", kind, f.key)
		}
	}
	if unlocked == 0 {
		t.Fatalf("%s: no movable fields", kind)
	}
	for _, key := range []string{"tab", "shift+tab", "down", "up", "j", "k"} {
		m.dlg.idx = start
		m = m.moveHelmField(0)
		seen := map[int]bool{m.dlg.idx: true}
		for i := 0; i < n*2+2; i++ {
			m = pressSettle(t, m, key)
			if m.dlg == nil {
				t.Fatalf("%s %s: form closed at step %d", kind, key, i)
			}
			if m.dlg.idx < 0 || m.dlg.idx >= n {
				t.Fatalf("%s %s: idx %d out of %d", kind, key, m.dlg.idx, n)
			}
			if m.dlg.hfields[m.dlg.idx].locked {
				t.Fatalf("%s %s landed on locked %s", kind, key, m.dlg.hfields[m.dlg.idx].key)
			}
			seen[m.dlg.idx] = true
			_ = m.View()
		}
		if key == "tab" || key == "shift+tab" {
			continue
		}
		for i, f := range m.dlg.hfields {
			if f.locked {
				continue
			}
			if !seen[i] {
				t.Fatalf("%s %s never reached %s", kind, key, f.key)
			}
		}
	}
	last := m.dlg.hfields[n-1].key
	if last != "defaults" {
		t.Fatalf("%s last field %s, want defaults", kind, last)
	}
}

func TestHelmFormTypesJAndK(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = pressSettle(t, open(t, m, "helm"), "A")
	if m.dlg == nil {
		t.Fatal("no form")
	}
	cases := []struct {
		key, typed string
	}{
		{"name", "kafbat"},
		{"chart", "kube-prometheus-stack"},
		{"ns", "jetstack"},
	}
	for _, tc := range cases {
		m = focusHelmField(t, m, tc.key)
		m = pressSettle(t, m, "enter")
		if m.dlg == nil || !m.dlg.editing {
			t.Fatalf("%s: enter should start edit", tc.key)
		}
		start := m.dlg.idx
		setHelmField(m.dlg, tc.key, "")
		for _, r := range tc.typed {
			m = pressSettle(t, m, string(r))
			if m.dlg == nil {
				t.Fatalf("%s: form closed while typing %q", tc.key, tc.typed)
			}
			if !m.dlg.editing || m.dlg.idx != start || m.dlg.hfields[m.dlg.idx].key != tc.key {
				t.Fatalf("typing %q into %s left edit or moved to %s", string(r), tc.key, m.dlg.hfields[m.dlg.idx].key)
			}
		}
		if got := helmFieldValue(m.dlg, tc.key); got != tc.typed {
			t.Fatalf("%s: got %q want %q", tc.key, got, tc.typed)
		}
		m = pressSettle(t, m, "esc")
		if m.dlg == nil || m.dlg.editing {
			t.Fatalf("%s: esc should leave edit", tc.key)
		}
	}
	m = focusHelmField(t, m, "create")
	if m.dlg.hfields[m.dlg.idx].key != "create" && !m.dlg.hfields[m.dlg.idx].toggle {
		// create-ns toggle key may be "create" or similar; find any toggle
		for i, f := range m.dlg.hfields {
			if f.toggle {
				m.dlg.idx = i
				m = m.moveHelmField(0)
				break
			}
		}
	}
	for _, f := range m.dlg.hfields {
		if !f.toggle && !f.action {
			continue
		}
		m = focusHelmField(t, m, f.key)
		start := m.dlg.idx
		m = pressSettle(t, m, "j")
		if m.dlg == nil || m.dlg.idx == start {
			t.Fatalf("j on %s should move in nav (idx %d)", f.key, start)
		}
		m = pressSettle(t, m, "k")
		if m.dlg == nil || m.dlg.idx != start {
			t.Fatalf("k on %s should move back (idx %d -> %d)", f.key, start, m.dlg.idx)
		}
	}
}

func TestHelmUpgradeFocusedValuesPathDoesNotWrap(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	if m.dlg == nil {
		t.Fatal("no form")
	}
	long := "/tmp/k2-helm-2583312956/kafbat-ui-values.yaml"
	setHelmField(m.dlg, "values", long)
	for i, f := range m.dlg.hfields {
		if f.key == "values" {
			m = m.moveHelmField(i - m.dlg.idx)
			break
		}
	}
	if m.dlg.hfields[m.dlg.idx].key != "values" {
		t.Fatalf("focused %s", m.dlg.hfields[m.dlg.idx].key)
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "enter") || !strings.Contains(view, "edit") {
		t.Fatalf("focused values footer missing enter edit:\n%s", view)
	}
	for _, line := range strings.Split(view, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "yaml" || strings.HasPrefix(trim, "yaml ") {
			t.Fatalf("path wrapped onto column 0:\n%s", view)
		}
	}
	if !strings.Contains(view, "values") || !(strings.Contains(view, "kafbat-ui-values.yaml") || strings.Contains(view, "values.yaml") || strings.Contains(view, "…")) {
		t.Fatalf("focused values path missing:\n%s", view)
	}
}

func focusHelmField(t *testing.T, m model, key string) model {
	t.Helper()
	if m.dlg == nil {
		t.Fatal("no form")
	}
	for i, f := range m.dlg.hfields {
		if f.key == key {
			return m.moveHelmField(i - m.dlg.idx)
		}
	}
	t.Fatalf("no field %s", key)
	return m
}

func TestHelmFormEnterEditsValues(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m.cfg.UI.EditorInline = false
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	m = focusHelmField(t, m, "values")
	orig := helmFieldValue(m.dlg, "values")
	if orig == "" {
		t.Fatal("values not prefilled")
	}
	before, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	var opened string
	old := vimCommand
	vimCommand = func(path string) *exec.Cmd {
		opened = path
		return exec.Command("true")
	}
	t.Cleanup(func() { vimCommand = old })
	next, cmd := m.Update(key(t, "enter"))
	m = next.(model)
	if opened == "" || cmd == nil {
		t.Fatalf("enter: opened %q cmd %v", opened, cmd != nil)
	}
	if opened != orig {
		t.Fatalf("enter opened %q, want existing values %q", opened, orig)
	}
	after, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("enter changed the values file:\n%s", after)
	}
}

func TestHelmChartDefaultsPreviewDoesNotClobberValues(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	orig := helmFieldValue(m.dlg, "values")
	if orig == "" {
		t.Fatal("values not prefilled")
	}
	before, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(before), "replicas: 3") {
		t.Fatalf("user values:\n%s", before)
	}
	m.readOnly = true
	m = focusHelmField(t, m, "defaults")
	next, cmd := m.Update(key(t, "enter"))
	m = settle(t, next.(model), cmd)
	if m.stage != "yaml" || !strings.Contains(m.logText, "chart defaults") || !strings.Contains(m.logText, "replicaCount: 1") {
		t.Fatalf("defaults preview %s:\n%s", m.stage, m.logText)
	}
	if m.dlg != nil {
		t.Fatalf("dialog still open %+v", m.dlg)
	}
	if m.vs.hop == nil || m.vs.hop.values != orig {
		t.Fatalf("hop.values clobbered: %+v", m.vs.hop)
	}
	after, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("values file overwritten:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if strings.Contains(string(after), "replicaCount:") {
		t.Fatal("chart defaults written into the values file")
	}
	m = pressSettle(t, m, "esc")
	if m.dlg == nil || m.dlg.act != "helminstall" {
		t.Fatalf("back to form: %+v stage %s", m.dlg, m.stage)
	}
	if helmFieldValue(m.dlg, "values") != orig || m.vs.hop.values != orig {
		t.Fatalf("values path after back: field %q hop %q", helmFieldValue(m.dlg, "values"), m.vs.hop.values)
	}
	got, err := os.ReadFile(orig)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(before) {
		t.Fatalf("values file changed after back:\n%s", got)
	}
}

func TestHelmUpgradeResultPopup(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter", "y")
	view := ansi.Strip(m.View())
	if m.stage != "helm" || m.dlg == nil || m.dlg.act != "helmresult" || m.dlg.danger {
		t.Fatalf("after upgrade stage %s dlg %+v", m.stage, m.dlg)
	}
	for _, want := range []string{"helm upgrade", "release  shop/web", "revision 2 → 3", "status   deployed", "NOTES", "upgraded notes"} {
		if !strings.Contains(view, want) {
			t.Fatalf("result lacks %q:\n%s", want, view)
		}
	}
	if m.namespace != "shop" || m.vs.helmAll {
		t.Fatalf("view after upgrade: ns %s all %v", m.namespace, m.vs.helmAll)
	}
	m = pressSettle(t, m, "N")
	if m.stage != "helm" || m.dlg == nil {
		t.Fatalf("N closed the popup or left helm: stage %s dlg %v", m.stage, m.dlg != nil)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg != nil || m.stage != "helm" {
		t.Fatalf("enter left helm: stage %s dlg %v", m.stage, m.dlg != nil)
	}
	m = pressSettle(t, m, "N")
	if m.stage != "view" || m.dlg != nil || !strings.Contains(m.subject, "notes") || m.vs.vback != "helm" {
		t.Fatalf("notes view: stage %s subject %q dlg %v", m.stage, m.subject, m.dlg != nil)
	}
	m = pressSettle(t, m, "q")
	if m.stage != "helm" {
		t.Fatalf("notes back went to %s", m.stage)
	}
}

func TestHelmUpgradeAllNamespaces(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	if m.namespace != "shop" || m.vs.helmAll {
		t.Fatalf("start: ns %s all %v", m.namespace, m.vs.helmAll)
	}
	m = pressSettle(t, m, "0")
	if !m.vs.helmAll || !strings.Contains(ansi.Strip(m.View()), "all/helm") {
		t.Fatalf("all namespaces:\n%s", ansi.Strip(m.View()))
	}
	m = selectRow(t, m, "lab/api")
	m = pressSettle(t, m, "u")
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter", "y")
	got := helmVerbCalls(f, "upgrade")
	if len(got) != 1 || !strings.Contains(got[0], "upgrade api") || !strings.Contains(got[0], "-n lab") || !strings.Contains(got[0], "--kube-context kind-dev") || !strings.Contains(got[0], "--kubeconfig /kc") {
		t.Fatalf("upgrade args %v", got)
	}
	if strings.Contains(got[0], "-n shop") {
		t.Fatalf("used the pane namespace: %v", got)
	}
	view := ansi.Strip(m.View())
	if m.stage != "helm" || !m.vs.helmAll || m.namespace != "shop" {
		t.Fatalf("after upgrade stage %s ns %s all %v", m.stage, m.namespace, m.vs.helmAll)
	}
	if !strings.Contains(view, "all/helm") {
		t.Fatalf("left all/helm:\n%s", view)
	}
	if m.dlg == nil || m.dlg.act != "helmresult" || !strings.Contains(view, "release  lab/api") || !strings.Contains(view, "revision 1 → 3") {
		t.Fatalf("result popup:\n%s", view)
	}
	r, ok := m.selectedRelease()
	if !ok || r.Name != "api" || r.Namespace != "lab" {
		t.Fatalf("selected %+v ok %v", r, ok)
	}
	m = pressSettle(t, m, "q")
	if m.dlg != nil || m.stage != "helm" || !m.vs.helmAll || m.namespace != "shop" {
		t.Fatalf("q: stage %s ns %s all %v dlg %v", m.stage, m.namespace, m.vs.helmAll, m.dlg != nil)
	}
	if !strings.Contains(ansi.Strip(m.View()), "all/helm") {
		t.Fatalf("q left all/helm:\n%s", ansi.Strip(m.View()))
	}
	r, ok = m.selectedRelease()
	if !ok || r.Name != "api" || r.Namespace != "lab" {
		t.Fatalf("q selected %+v ok %v", r, ok)
	}
}

func TestParseHelmApplyOut(t *testing.T) {
	notes, status, rev := parseHelmApplyOut("NAME: web\nSTATUS: deployed\nREVISION: 10\nNOTES:\nhello\n  there\n")
	if notes != "hello\n  there" || status != "deployed" || rev != 10 {
		t.Fatalf("got notes=%q status=%q rev=%d", notes, status, rev)
	}
	notes, status, rev = parseHelmApplyOut("Error: UPGRADE FAILED: values don't exist")
	if notes != "" || status != "" || rev != 0 {
		t.Fatalf("error parse notes=%q status=%q rev=%d", notes, status, rev)
	}
}

func helmReleaseList(rels ...string) string {
	return `{"kind":"List","items":[` + strings.Join(rels, ",") + `]}`
}

func helmReleaseItem(name, ns, chart, version string, rev int) string {
	r := map[string]any{
		"name": name, "namespace": ns, "version": rev,
		"info":     map[string]any{"status": "deployed", "last_deployed": "2026-11-01T08:00:00Z", "notes": "ok"},
		"chart":    map[string]any{"metadata": map[string]any{"name": chart, "version": version, "appVersion": version}, "values": map[string]any{}},
		"config":   map[string]any{},
		"manifest": "---\nkind: Deployment\nmetadata:\n  name: " + name + "\n",
	}
	return fmt.Sprintf(`{"kind":"Secret","type":"helm.sh/release.v1","metadata":{"name":"sh.helm.release.v1.%s.v%d","namespace":%q,"labels":{"owner":"helm","name":%q,"version":"%d","status":"deployed"}},"data":{"release":%q}}`,
		name, rev, ns, name, rev, helmPayload(r))
}

func TestHelmUpgradeResolvesCertManagerChart(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, helmReleaseList(helmReleaseItem("cert-manager", "cert-manager", "cert-manager", "v1.21.3", 1)))
	m := appModel(t, f)
	m.namespace = "cert-manager"
	m = open(t, m, "helm")
	m = selectRow(t, m, "cert-manager")
	m = pressSettle(t, m, "u")
	if m.dlg == nil || m.dlg.act != "helminstall" {
		t.Fatalf("form %+v", m.dlg)
	}
	if helmFieldValue(m.dlg, "chart") == "cert-manager-v1.21.3" {
		t.Fatalf("chart still name-version %q", helmFieldValue(m.dlg, "chart"))
	}
	if helmFieldValue(m.dlg, "chart") != "jetstack/cert-manager" {
		t.Fatalf("chart %q", helmFieldValue(m.dlg, "chart"))
	}
	if helmFieldValue(m.dlg, "version") != "v1.21.3" {
		t.Fatalf("version %q", helmFieldValue(m.dlg, "version"))
	}
	var locked bool
	for _, f := range m.dlg.hfields {
		if f.key == "chart" {
			locked = f.locked
		}
	}
	if !locked {
		t.Fatal("resolved chart should be locked")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "newest v1.22.0 available") {
		t.Fatalf("missing newest status:\n%s", view)
	}
	if strings.Contains(view, "up to date") {
		t.Fatalf("should not be up to date:\n%s", view)
	}
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("confirm %+v", m.dlg)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "v1.21.3 → v1.21.3") {
		t.Fatalf("confirm version: %q", details)
	}
	if strings.Contains(details, "cert-manager-v1.21.3") || strings.Contains(m.dlg.ask, "cert-manager-v1.21.3") {
		t.Fatalf("name-version leaked into confirm: %q %q", m.dlg.ask, details)
	}
	m = pressSettle(t, m, "y")
	got := helmVerbCalls(f, "upgrade")
	if len(got) != 1 || !strings.Contains(got[0], "upgrade cert-manager jetstack/cert-manager") || strings.Contains(got[0], "cert-manager-v1.21.3") {
		t.Fatalf("upgrade args %v", got)
	}
}

func TestHelmUpgradeUnresolvedChartRefused(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, helmReleaseList(helmReleaseItem("orphan", "shop", "mystery", "v0.1.0", 1)))
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = selectRow(t, m, "orphan")
	m = pressSettle(t, m, "u")
	if helmFieldValue(m.dlg, "chart") != "mystery" {
		t.Fatalf("chart %q, want mystery (not name-version)", helmFieldValue(m.dlg, "chart"))
	}
	var locked bool
	for _, f := range m.dlg.hfields {
		if f.key == "chart" {
			locked = f.locked
		}
	}
	if locked {
		t.Fatal("unresolved chart should be editable")
	}
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	if m.dlg == nil || !strings.Contains(m.dlg.msg, "repo/chart or oci://") {
		t.Fatalf("want inline chart error, got %+v", m.dlg)
	}
	if len(helmVerbCalls(f, "upgrade")) != 0 {
		t.Fatalf("upgrade ran: %v", helmVerbCalls(f, "upgrade"))
	}
}

func TestHelmUpgradeVersionPickerAndConfirm(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = open(t, m, "helm")
	m = selectRow(t, m, "web")
	m = pressSettle(t, m, "u")
	if helmFieldValue(m.dlg, "chart") != "bitnami/nginx" {
		t.Fatalf("chart %q", helmFieldValue(m.dlg, "chart"))
	}
	if helmFieldValue(m.dlg, "version") != "1.2.0" {
		t.Fatalf("version changed on open: %q", helmFieldValue(m.dlg, "version"))
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "newest 18.2.0 available") {
		t.Fatalf("missing newest status:\n%s", view)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || len(m.dlg.pickVers) == 0 || m.dlg.pickAt != 0 || m.dlg.pickVers[0] != "18.2.0" {
		t.Fatalf("picker %+v", m.dlg)
	}
	view = ansi.Strip(m.View())
	if !strings.Contains(view, "newest") || m.stage != "helm" {
		t.Fatalf("picker view stage %s:\n%s", m.stage, view)
	}
	if helmFieldValue(m.dlg, "version") != "1.2.0" {
		t.Fatalf("enter opened list but changed version to %q", helmFieldValue(m.dlg, "version"))
	}
	m = pressSettle(t, m, "enter")
	if helmFieldValue(m.dlg, "version") != "18.2.0" {
		t.Fatalf("pick newest %q", helmFieldValue(m.dlg, "version"))
	}
	next, cmd := m.submitHelmForm()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "enter")
	view = ansi.Strip(m.View())
	if !strings.Contains(view, "1.2.0 → 18.2.0") {
		t.Fatalf("confirm version:\n%s", view)
	}
}

func TestSplitReleaseChartAcceptsVPrefix(t *testing.T) {
	name, ver := splitReleaseChart("cert-manager-v1.21.3")
	if name != "cert-manager" || ver != "v1.21.3" {
		t.Fatalf("%s %s", name, ver)
	}
}

func TestHelmFormModalNavAndEdit(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = pressSettle(t, open(t, m, "helm"), "A")
	if m.dlg == nil || m.dlg.editing {
		t.Fatalf("form should open in nav: %+v", m.dlg)
	}
	m = focusHelmField(t, m, "name")
	setHelmField(m.dlg, "name", "keep")
	m = pressSettle(t, m, "x")
	if helmFieldValue(m.dlg, "name") != "keep" || m.dlg.editing {
		t.Fatalf("nav typing should be ignored: %q editing=%v", helmFieldValue(m.dlg, "name"), m.dlg.editing)
	}
	m = pressSettle(t, m, "enter")
	if !m.dlg.editing {
		t.Fatal("enter on name should start edit")
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "done") || !strings.Contains(view, "^s save and preview") {
		t.Fatalf("edit hint:\n%s", view)
	}
	setHelmField(m.dlg, "name", "")
	for _, r := range "jqk" {
		m = pressSettle(t, m, string(r))
	}
	if helmFieldValue(m.dlg, "name") != "jqk" {
		t.Fatalf("edit typed %q", helmFieldValue(m.dlg, "name"))
	}
	m = pressSettle(t, m, "esc")
	if m.dlg == nil || m.dlg.act != "helminstall" || m.dlg.editing {
		t.Fatalf("esc should leave edit, keep form: %+v", m.dlg)
	}
	if helmFieldValue(m.dlg, "name") != "jqk" {
		t.Fatalf("value lost after esc: %q", helmFieldValue(m.dlg, "name"))
	}
	m = pressSettle(t, m, "enter")
	m = pressSettle(t, m, "q")
	if m.dlg == nil || m.dlg.act != "helminstall" || !m.dlg.editing {
		t.Fatalf("q in edit should type, not cancel: %+v", m.dlg)
	}
	if helmFieldValue(m.dlg, "name") != "jqkq" {
		t.Fatalf("q not typed: %q", helmFieldValue(m.dlg, "name"))
	}
	m = pressSettle(t, m, "enter")
	if m.dlg.editing {
		t.Fatal("enter should leave edit")
	}
	m = pressSettle(t, m, "q")
	if m.dlg != nil {
		t.Fatalf("q in nav should cancel: %+v", m.dlg)
	}
}

func TestHelmFormSubmitFromAnyRow(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = pressSettle(t, open(t, m, "helm"), "A")
	setHelmField(m.dlg, "name", "kafbat-ui")
	setHelmField(m.dlg, "chart", "kafbat-ui/kafka-ui")
	setHelmField(m.dlg, "version", "1.4.0")
	setHelmField(m.dlg, "ns", "kafka")
	m = focusHelmField(t, m, "ns")
	m = pressSettle(t, m, "ctrl+s")
	if m.stage != "htpl" || !strings.Contains(m.logText, "kind: Deployment") {
		t.Fatalf("ctrl+s from ns: stage %s text:\n%s", m.stage, m.logText)
	}
}

func TestHelmUpgradeLockedRowsVisible(t *testing.T) {
	withHelmCLI(t)
	f := helmInstallFake(t, "")
	m := appModel(t, f)
	m = selectRow(t, open(t, m, "helm"), "web")
	m = pressSettle(t, m, "u")
	if m.dlg == nil {
		t.Fatal("no form")
	}
	view := ansi.Strip(m.View())
	if strings.Count(view, "locked") < 1 {
		t.Fatalf("upgrade form should mark locked rows:\n%s", view)
	}
	var locked []string
	for _, f := range m.dlg.hfields {
		if f.locked {
			locked = append(locked, f.key)
		}
	}
	if len(locked) == 0 {
		t.Fatal("no locked fields")
	}
	start := m.dlg.idx
	if m.dlg.hfields[start].locked {
		t.Fatalf("cursor started on locked %s", m.dlg.hfields[start].key)
	}
	m = pressSettle(t, m, "k")
	if m.dlg.hfields[m.dlg.idx].locked {
		t.Fatalf("k landed on locked %s", m.dlg.hfields[m.dlg.idx].key)
	}
	for i := 0; i < len(m.dlg.hfields)*2; i++ {
		m = pressSettle(t, m, "j")
		if m.dlg.hfields[m.dlg.idx].locked {
			t.Fatalf("j landed on locked %s", m.dlg.hfields[m.dlg.idx].key)
		}
	}
}
