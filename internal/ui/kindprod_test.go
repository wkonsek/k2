package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const kindProdContext = "prod-eu-1"

var kindProdRGB = regexp.MustCompile(`48;2;\d+;\d+;\d+`)

func kindProdFill(hot bool) string {
	return kindProdRGB.FindString(lipgloss.NewStyle().Background(popupFill(hot)).Render("x"))
}

func kindProd(t *testing.T, m model) model {
	t.Helper()
	m.cfg.Prod = []string{"*prod*"}
	m.context = kindProdContext
	if !m.dangerous() {
		t.Fatal("prod context not detected")
	}
	return m
}

func assertKindDialogLocal(t *testing.T, m model, label string, danger bool) {
	t.Helper()
	if m.dlg == nil {
		t.Fatalf("%s: no dialog, status %q", label, m.status)
	}
	box := m.dialogBox(72)
	plain := ansi.Strip(box)
	if strings.Contains(m.dlg.where, m.context) {
		t.Errorf("%s: where %q", label, m.dlg.where)
	}
	if strings.Contains(plain, m.context) {
		t.Errorf("%s: shows the active kube context %q:\n%s", label, m.context, plain)
	}
	if strings.Contains(plain, skull) {
		t.Errorf("%s: shows the prod skull:\n%s", label, plain)
	}
	if got := strings.Contains(box, kindProdFill(true)); got != danger {
		t.Errorf("%s: prod fill present %v, want %v", label, got, danger)
	}
	if !danger && !strings.Contains(box, kindProdFill(false)) {
		t.Errorf("%s: missing the normal fill", label)
	}
}

func TestKindDialogsIgnoreProdContext(t *testing.T) {
	trueColor(t)
	withKindCLIs(t)

	m := kindProd(t, appModel(t, kindFake(t, []string{"lab"})))
	m = pressSettle(t, open(t, m, "kind"), "A")
	if m.dlg == nil || m.dlg.act != "kindcreate" {
		t.Fatalf("create form %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind create form", false)
	m = focusKindField(t, m, "c:sealed-secrets")
	m = pressSettle(t, m, "m")
	if m.dlg == nil || m.dlg.act != "fpath" {
		t.Fatalf("master key picker %+v", m.dlg)
	}
	assertKindDialogLocal(t, m, "kind master key picker", false)
	m = pressSettle(t, m, "esc")
	if m.dlg == nil || m.dlg.act != "kindcreate" {
		t.Fatalf("back from picker %+v", m.dlg)
	}
	assertKindDialogLocal(t, m, "kind create form after picker", false)
	next, cmd := m.submitKindForm()
	m = settle(t, next.(model), cmd)
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("create confirm %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind create confirm", m.dlg.danger)
	m = pressSettle(t, m, "esc")
	if m.dlg != nil && m.dlg.ask == "" {
		assertKindDialogLocal(t, m, "kind create form after back", false)
	}

	m = kindProd(t, appModel(t, kindFake(t, []string{"lab"})))
	writeKindKC(t, "lab")
	m = selectKindTile(t, open(t, m, "kind"), "lab")
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "delete kind cluster lab?") {
		t.Fatalf("delete confirm %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind delete confirm", true)
	m = pressSettle(t, m, "esc")
	m = selectKindTile(t, m, "lab")
	m = pressSettle(t, m, "e")
	if m.dlg == nil || m.dlg.act != "kindcharts" {
		t.Fatalf("charts form %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind charts form", false)
	m = focusKindField(t, m, "c:metallb")
	m = pressSettle(t, m, "enter")
	next, cmd = m.submitKindCharts()
	m = settle(t, next.(model), cmd)
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("charts confirm %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind charts confirm", m.dlg.danger)
	m = pressSettle(t, m, "esc")
	if m.dlg != nil && m.dlg.ask == "" {
		assertKindDialogLocal(t, m, "kind charts form after back", false)
	}

	f := kindStateFake(t, map[string]bool{"lab": true})
	writeKindKC(t, "lab")
	m = kindProd(t, appModel(t, f.Fake))
	m = selectKindTile(t, open(t, m, "kind"), "lab")
	m = pressSettle(t, m, "s")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "stop kind cluster lab?") {
		t.Fatalf("stop confirm %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "kind stop confirm", m.dlg.danger)

	pf := kindProxyFake(t, []string{"lab"}, "exited")
	m = kindProd(t, proxyModel(t, pf))
	m = pressSettle(t, open(t, m, "kind"), "p")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "registry proxy") {
		t.Fatalf("proxy confirm %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "registry proxy start confirm", m.dlg.danger)
	m = pressSettle(t, m, "esc")
	pf = kindProxyFake(t, []string{"lab"}, "running")
	m = kindProd(t, proxyModel(t, pf))
	m = open(t, m, "kind")
	m.selectKindProxy()
	m = pressSettle(t, m, "s")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "stop registry proxy") {
		t.Fatalf("proxy stop %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "registry proxy stop confirm", m.dlg.danger)
	m = pressSettle(t, m, "esc")
	m.selectKindProxy()
	m = pressSettle(t, m, "ctrl+d")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "remove registry proxy") {
		t.Fatalf("proxy remove %+v status %q", m.dlg, m.status)
	}
	assertKindDialogLocal(t, m, "registry proxy remove confirm", true)
}

func TestPodDeleteOnProdKeepsSkull(t *testing.T) {
	trueColor(t)
	m := actionModel(t, deleteCluster())
	m.cfg.Prod = []string{"*-dev"}
	m = press(t, selectRow(t, m, "web-1"), "ctrl+d")
	if m.dlg == nil || !strings.Contains(ansi.Strip(m.dialogBox(72)), skull) {
		t.Fatalf("non-kind confirm lost prod styling: %+v", m.dlg)
	}
	if m.dlg.where == "" {
		t.Fatal("non-kind confirm lost its context line")
	}
}
