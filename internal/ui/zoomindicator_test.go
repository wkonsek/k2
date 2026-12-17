package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestZoomIndicatorInBorderedPaneTitle(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc/k2.yaml", "kind-k2", "shop"
	m = resize(t, m, 120, 30)
	if strings.Contains(ansi.Strip(m.View()), "· zoom") {
		t.Fatalf("zoom shown before zoom:\n%s", ansi.Strip(m.View()))
	}
	m = press(t, m, "ctrl+a", "Z")
	view := ansi.Strip(m.View())
	if !m.zoom || !strings.Contains(view, "1 k2:kind-k2 · home · zoom") {
		t.Fatalf("missing zoom in border title:\n%s", view)
	}
	m = press(t, m, "ctrl+a", "Z")
	if m.zoom || strings.Contains(ansi.Strip(m.View()), "· zoom") {
		t.Fatalf("zoom indicator left behind after leaving zoom:\n%s", ansi.Strip(m.View()))
	}
}

func TestZoomIndicatorBorderlessShellWithTabBar(t *testing.T) {
	h := startSelectShell(t, func(m *model) { m.cfg.UI.ShellBareZoom = true })
	h.m.tabs[0].name = "shelltab"
	h.keys("ctrl+a", "c")
	h.m.tabs[1].name = "other"
	h.keys("ctrl+a", "1")
	h.keys("Z")
	if !h.m.zoom || !h.m.showTabBar() {
		t.Fatalf("zoom %v tabbar %v", h.m.zoom, h.m.showTabBar())
	}
	view := ansi.Strip(h.m.View())
	top := strings.SplitN(view, "\n", 2)[0]
	if !strings.Contains(top, "1 shelltab [Z]") {
		t.Fatalf("tab bar missing [Z] marker: %q", top)
	}
	h.keys("Z")
	top = strings.SplitN(ansi.Strip(h.m.View()), "\n", 2)[0]
	if strings.Contains(top, "[Z]") {
		t.Fatalf("tab bar kept [Z] after leaving zoom: %q", top)
	}
}

func TestZoomIndicatorBorderlessShellSingleTabInStatusLine(t *testing.T) {
	h := startSelectShell(t, func(m *model) { m.cfg.UI.ShellBareZoom = true })
	if h.m.showTabBar() {
		t.Fatal("single tab should not show tab bar")
	}
	h.keys("Z")
	if !h.m.zoom {
		t.Fatal("shell did not zoom")
	}
	lines := strings.Split(ansi.Strip(h.m.View()), "\n")
	last := lines[len(lines)-1]
	if !strings.Contains(last, "· zoom") {
		t.Fatalf("status line missing zoom indicator: %q", last)
	}
	h.keys("Z")
	lines = strings.Split(ansi.Strip(h.m.View()), "\n")
	last = lines[len(lines)-1]
	if strings.Contains(last, "· zoom") {
		t.Fatalf("status line kept zoom after leaving zoom: %q", last)
	}
}
