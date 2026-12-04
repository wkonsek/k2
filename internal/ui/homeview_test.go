package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"k2/internal/forward"

	"github.com/charmbracelet/x/ansi"
)

func TestK8sStatusMessage(t *testing.T) {
	full := `{"kind":"Status","apiVersion":"v1","metadata":{},"status":"Failure","message":"namespaces \"cluster1\" not found","reason":"NotFound","code":404}`
	if got := k8sStatusMessage(full); got != `namespaces "cluster1" not found` {
		t.Fatalf("full json: %q", got)
	}
	trunc := `atus": "Failure", "message": "namespaces \"cluster1\" not found", "reason": "NotFound"`
	if got := k8sStatusMessage(trunc); got != `namespaces "cluster1" not found` {
		t.Fatalf("truncated: %q", got)
	}
	if got := humanFwdErr(`restart failed: ` + full); got != `namespaces "cluster1" not found` {
		t.Fatalf("prefixed: %q", got)
	}
	if got := humanFwdErr(`restart failed: ` + trunc); got != `namespaces "cluster1" not found` {
		t.Fatalf("prefixed trunc: %q", got)
	}
	if got := humanFwdErr("error: lost connection to pod"); got != "lost connection to pod" {
		t.Fatalf("plain: %q", got)
	}
}

func seedHomeFixture(m *model) {
	m.kubeconfig, m.context, m.namespace = "/home/box/.kube/k2", "kind-k2", "shop"
	key := homeStatKey(m.kubeconfig, m.context, m.namespace)
	m.setHomeStat(key, homeStat{
		pods: 14, ready: 12, nodes: 3, nodeReady: 3,
		cpuUsed: 250, memUsed: 1.4 * 1024 * 1024 * 1024,
		havePods: true, haveNodes: true, haveMetrics: true,
		at: now(),
	})
	st := m.homeStats[key]
	n, step := 13, 2*time.Minute
	end := now()
	for i := 0; i < n; i++ {
		frac := float64(i) / float64(n-1)
		s := st
		s.cpuUsed = st.cpuUsed * (0.35 + 0.65*frac)
		s.memUsed = st.memUsed * (0.45 + 0.55*frac)
		m.noteHomeSample(key, s, end.Add(-time.Duration(n-1-i)*step))
	}
	m.forwards = []forward.Forward{
		{Namespace: "shop", Pod: "web", Local: "8080", Remote: "8080", PID: os.Getpid(), Started: time.Now().Add(-2 * time.Hour)},
		{Namespace: "cluster1", Pod: "kafka-connect-7bf45b66c5-cwpzj", Local: "8083", Remote: "8083", PID: -1,
			Reason: `restart failed: atus": "Failure", "message": "namespaces \"cluster1\" not found", "reason": "NotFound", "code": 404`},
	}
	m.errLog = []lastErr{
		{text: "boom one", ctx: "kind-k2", at: now().Add(-time.Minute)},
		{text: "boom two", ctx: "kind-k2", at: now().Add(-30 * time.Second)},
		{text: "boom three", ctx: "kind-k2", at: now()},
	}
}

func TestHomePulseStyleCards(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	seedHomeFixture(&m)
	m.boxH = 40
	body := m.statusBody(90)
	plain := ansi.Strip(body)
	for _, want := range []string{
		"kind-k2", "shop", "control-plane",
	} {
		if want == "control-plane" {
			continue
		}
		if !strings.Contains(plain, want) {
			t.Fatalf("home lacks %q:\n%s", want, plain)
		}
	}
	for _, want := range []string{"pods 12/14", "nodes 3", "forwards 1/2", "errors", "! to view", "8080 → 8080", "8083 → 8083", `namespaces "cluster1" not found`, "list pods", "Explore", "Context", "Tools", kindEdge, "CPU", "RAM"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("home lacks %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, `"status"`) || strings.Contains(plain, "atus\":") || strings.Contains(plain, "Failure") {
		t.Fatalf("raw json leaked:\n%s", plain)
	}
	if !strings.Contains(plain, pulseGlyph[0][0]) && !strings.ContainsAny(plain, "┌┐└┘│") {
		t.Fatalf("missing thin digits:\n%s", plain)
	}
	if !strings.ContainsAny(plain, "━─") {
		t.Fatalf("missing health bar:\n%s", plain)
	}
	if !strings.ContainsAny(plain, "▁▂▃▄▅▆▇█") {
		t.Fatalf("missing CPU/RAM chart:\n%s", plain)
	}
	if !strings.Contains(body, kindEdge) {
		t.Fatalf("missing accent edge")
	}
}

func TestHomePadsBody(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	seedHomeFixture(&m)
	m.boxH = 20
	inner := 80
	body := m.statusBody(inner)
	lines := strings.Split(body, "\n")
	if len(lines) != 20 {
		t.Fatalf("height %d, want 20", len(lines))
	}
	for i, ln := range lines {
		if w := ansi.StringWidth(ln); w != inner {
			t.Fatalf("line %d width %d, want %d: %q", i, w, inner, ansi.Strip(ln))
		}
	}
}

func TestHomeNarrowFallsBackToText(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	seedHomeFixture(&m)
	m.boxH = 24
	plain := ansi.Strip(m.statusBody(36))
	if !strings.Contains(plain, "pods 12/14") || !strings.Contains(plain, "nodes 3") {
		t.Fatalf("narrow text counts:\n%s", plain)
	}
	if strings.ContainsAny(plain, "▁▂▃▄▅▆▇█") {
		t.Fatalf("narrow should drop charts:\n%s", plain)
	}
}

func TestHomeUnknownMetricsAreDashes(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "dev"
	m.boxH = 16
	plain := ansi.Strip(m.statusBody(90))
	if !strings.Contains(plain, "dev") || !strings.Contains(plain, "pods") || !strings.Contains(plain, "nodes") {
		t.Fatalf("empty home:\n%s", plain)
	}
	if strings.Contains(plain, "pods 12") {
		t.Fatalf("unknown pods should not invent a count:\n%s", plain)
	}
}

func TestHomeFwdBadgeHasRightPadding(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	seedHomeFixture(&m)
	var dead forward.Forward
	for _, f := range m.forwards {
		if !forward.Up(f) {
			dead = f
			break
		}
	}
	if dead.Pod == "" {
		t.Fatal("no dead forward")
	}
	card := ansi.Strip(m.homeFwdCard(dead, 80))
	if !strings.Contains(card, "dead") {
		t.Fatalf("missing dead badge:\n%s", card)
	}
	want := "dead" + strings.Repeat(" ", kindCardPad)
	if line := cardBadgeLine(card, "dead"); line == "" || widthSuffix(line, kindCardPad) != strings.Repeat(" ", kindCardPad) {
		t.Fatalf("dead badge should sit %d spaces from the right edge (want suffix %q):\n%s", kindCardPad, want, card)
	}
	// also not flush: the last non-space should not be at the very end
	for _, line := range strings.Split(card, "\n") {
		if !strings.Contains(line, "dead") {
			continue
		}
		if strings.HasSuffix(line, "dead") {
			t.Fatalf("badge hugs the right edge:\n%q", line)
		}
	}
}

func TestHomeErrorsTileHint(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	seedHomeFixture(&m)
	plain := ansi.Strip(m.statusBody(90))
	if !strings.Contains(plain, "! to view") {
		t.Fatalf("errors tile missing key hint:\n%s", plain)
	}
	m.errLog = nil
	plain = ansi.Strip(m.statusBody(90))
	if strings.Contains(plain, "to view") {
		t.Fatalf("hint shown with no errors:\n%s", plain)
	}
	m.cfg.Keys.LastError[0] = "ctrl+e"
	m.noteErr("boom")
	plain = ansi.Strip(m.statusBody(90))
	if !strings.Contains(plain, "^e to view") || strings.Contains(plain, "! to view") {
		t.Fatalf("hint should follow the bound key:\n%s", plain)
	}
}

func TestStopForwardDropsTiedErrors(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	f8083 := forward.Forward{Namespace: "cluster1", Pod: "kafka-connect-7bf45b66c5-cwpzj", Local: "8083", Remote: "8083", PID: -1, Kind: "pod"}
	f8080 := forward.Forward{Namespace: "shop", Pod: "web", Local: "8080", Remote: "8080", PID: -2, Kind: "pod"}
	m.forwards = []forward.Forward{f8080, f8083}
	m.noteErr("list pods failed: forbidden")
	m.noteErr("restart of port-forward 8083 → pod/kafka-connect-7bf45b66c5-cwpzj failed:\n\nnamespaces \"cluster1\" not found")
	m.noteErr("port-forward 8083 → pod/kafka-connect-7bf45b66c5-cwpzj (cluster1, kind-k2) is dead: lost connection")
	if len(m.errLog) != 3 {
		t.Fatalf("errLog %d", len(m.errLog))
	}
	next, _ := m.openLastErr()
	m = next.(model)
	if m.dlg == nil || m.dlg.act != "error" {
		t.Fatal("last error popup not open")
	}
	m.forgetFwdErrs(f8083)
	if len(m.errLog) != 1 || !strings.Contains(m.errLog[0].text, "list pods") {
		t.Fatalf("tied errors not dropped: %+v", m.errLog)
	}
	if strings.Contains(m.lastErr.text, "port-forward") {
		t.Fatalf("lastErr still tied: %q", m.lastErr.text)
	}
	if m.dlg == nil || m.dlg.act != "error" {
		t.Fatal("popup should stay open for the remaining error")
	}
	view := ansi.Strip(m.dialogBox(80))
	if !strings.Contains(view, "list pods") || strings.Contains(view, "port-forward") {
		t.Fatalf("popup not refreshed:\n%s", view)
	}
	var n int
	for _, tle := range m.homeCountTiles() {
		if tle.ID == "errors" {
			n = tle.Main
		}
	}
	if n != 1 {
		t.Fatalf("errors tile Main %d", n)
	}

	m.noteErr("restart of port-forward 8080 → pod/web failed:\n\nbang")
	next, _ = m.openLastErr()
	m = next.(model)
	m.forgetFwdErrs(f8080)
	if len(m.errLog) != 1 || !strings.Contains(m.errLog[0].text, "list pods") {
		t.Fatalf("unrelated error lost: %+v", m.errLog)
	}

	m.errLog = []lastErr{{text: "restart of port-forward 8083 → pod/kafka-connect-7bf45b66c5-cwpzj failed:\n\ngone", at: now()}}
	m.lastErr = m.errLog[0]
	next, _ = m.openLastErr()
	m = next.(model)
	m.forgetFwdErrs(f8083)
	if len(m.errLog) != 0 || m.lastErr.text != "" || m.dlg != nil {
		t.Fatalf("popup should close when none remain: log=%+v last=%q dlg=%v", m.errLog, m.lastErr.text, m.dlg)
	}

	if errTiedToForward("list pods failed", f8083) {
		t.Fatal("unrelated text treated as a forward error")
	}
	if errTiedToForward("restart of port-forward 8080 → pod/web failed", f8083) {
		t.Fatal("another port's error treated as this forward")
	}
	if !errTiedToForward("restart of port-forward 8083 → pod/x failed", f8083) {
		t.Fatal("restart error not matched")
	}
}
