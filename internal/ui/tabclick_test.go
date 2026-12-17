package ui

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestClickTabBarSwitchesTabs(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 120, 30)
	m.tabs[0].name = "alpha"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "bravo"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[2].name = "charlie"
	if m.tab != 2 {
		t.Fatalf("tab %d", m.tab)
	}
	firstLine := func(v string) string {
		s := ansi.Strip(v)
		if i := strings.IndexByte(s, '\n'); i >= 0 {
			return s[:i]
		}
		return s
	}
	for _, want := range []struct {
		idx   int
		label string
	}{{0, "alpha"}, {2, "charlie"}, {1, "bravo"}} {
		row := firstLine(m.View())
		x := strings.Index(row, want.label)
		if x < 0 {
			t.Fatalf("%q not in tab bar %q", want.label, row)
		}
		m = clickAt(t, m, x+1, 0)
		if m.tab != want.idx {
			t.Fatalf("clicked %q at x=%d: tab %d, want %d", want.label, x+1, m.tab, want.idx)
		}
	}
	m = clickAt(t, m, 0, 0)
	if m.tab != 1 {
		t.Fatalf("leading space switched tab to %d", m.tab)
	}
	m = clickAt(t, m, 110, 0)
	if m.tab != 1 {
		t.Fatalf("empty bar area switched tab to %d", m.tab)
	}
	m.dlg = &dialog{title: "test", ask: "ok?"}
	row := firstLine(m.View())
	x := strings.Index(row, "alpha")
	if x < 0 {
		x = 3
	}
	m = clickAt(t, m, x, 0)
	if m.tab != 1 {
		t.Fatalf("tab switched while dialog open: %d", m.tab)
	}
}

func TestClickTabBarWorksInZoomMode(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 120, 30)
	m.tabs[0].name = "first"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "second"
	m = press(t, m, "ctrl+a", "Z")
	if !m.zoom || m.tab != 1 {
		t.Fatalf("zoom %v tab %d", m.zoom, m.tab)
	}
	x, y := findViewCell(t, m.View(), "first")
	if y != 0 {
		t.Fatalf("tab bar row %d", y)
	}
	m = clickAt(t, m, x, 0)
	if m.tab != 0 {
		t.Fatalf("zoomed click did not switch to tab 0: %d", m.tab)
	}
}

func TestClickTabBarWorksWhenShellForwardsMouse(t *testing.T) {
	dir := t.TempDir()
	on := filepath.Join(dir, "on")
	script := `stty -echo; printf '\033[?1000h\033[?1002h\033[?1006h'; echo > ` + on + `; sleep 30`
	h := startScriptShell(t, func(m *model) { m.width, m.height = 120, 30 }, script)
	waitFile(t, on)
	deadline := time.Now().Add(3 * time.Second)
	for !h.m.ed.t.MouseOn() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !h.m.ed.t.MouseOn() {
		t.Fatal("shell mouse reporting did not turn on")
	}
	h.m.tabs[0].name = "shelltab"
	h.keys("ctrl+a", "c")
	h.m.tabs[1].name = "other"
	h.keys("ctrl+a", "1")
	if h.m.tab != 0 || !h.m.ed.live() || !h.m.ed.t.MouseOn() {
		t.Fatalf("back on shell tab: tab %d live %v", h.m.tab, h.m.ed.live())
	}
	x, y := findViewCell(t, h.m.View(), "other")
	if y != 0 {
		t.Fatalf("tab bar row %d", y)
	}
	h.send(tea.MouseMsg{X: x, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if h.m.tab != 1 {
		t.Fatalf("tab click did not switch away from mouse-forwarding shell: tab %d", h.m.tab)
	}
}

func TestClickTabBarIgnoredDuringDrag(t *testing.T) {
	m := actionModel(t, actionCluster())
	m = resize(t, m, 120, 30)
	m.tabs[0].name = "one"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "two"
	m = showLog(m, "alpha\nbravo\ncharlie\n")
	x, y := findViewCell(t, m.View(), "bravo")
	m = sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	tx, _ := findViewCell(t, m.View(), "one")
	next, _ := m.Update(tea.MouseMsg{X: tx, Y: 0, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	m = next.(model)
	if m.tab != 1 || !m.sel.drag {
		t.Fatalf("drag into tab bar switched tab %d drag %v", m.tab, m.sel.drag)
	}
}

func TestClickTabBarTruncatedLine(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m = resize(t, m, 24, 20)
	m.tabs[0].name = "longnameone"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "longnametwo"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[2].name = "longnamethree"
	if _, ok := m.tabAt(23, 0); ok {
		t.Fatal("ellipsis column should not match a tab")
	}
	if got, ok := m.tabAt(2, 0); !ok || got != 0 {
		t.Fatalf("tab 0 hit: %d %v", got, ok)
	}
}

func TestDoubleClickTabBarRenamesTab(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 120, 30)
	m.tabs[0].name = "alpha"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "bravo"

	x, y := findViewCell(t, m.View(), "alpha")
	if y != 0 {
		t.Fatalf("tab bar row %d", y)
	}
	m = clickAt(t, m, x, 0)
	if m.tab != 0 || m.dlg != nil {
		t.Fatalf("single click: tab %d dlg %+v", m.tab, m.dlg)
	}
	m = clickAt(t, m, x, 0)
	if m.dlg == nil || m.dlg.act != "rename_tab" {
		t.Fatalf("double click did not open rename dialog: %+v", m.dlg)
	}
	m.dlg.input.SetValue("ops")
	m = press(t, m, "enter")
	if m.dlg != nil || m.tabs[0].name != "ops" {
		t.Fatalf("rename enter: dlg %+v name %q", m.dlg, m.tabs[0].name)
	}

	x, _ = findViewCell(t, m.View(), "ops")
	m = clickAt(t, m, x, 0)
	m = clickAt(t, m, x, 0)
	if m.dlg == nil || m.dlg.act != "rename_tab" {
		t.Fatalf("second double click did not open rename: %+v", m.dlg)
	}
	m.dlg.input.SetValue("")
	m = press(t, m, "enter")
	if m.dlg != nil || m.tabs[0].name != "" {
		t.Fatalf("empty rename did not reset: %q", m.tabs[0].name)
	}

	x, _ = findViewCell(t, m.View(), "bravo")
	m = clickAt(t, m, x, 0)
	m = clickAt(t, m, x, 0)
	if m.dlg == nil || m.dlg.act != "rename_tab" {
		t.Fatalf("double click on bravo did not open rename: %+v", m.dlg)
	}
	m.dlg.input.SetValue("nope")
	m = press(t, m, "esc")
	if m.dlg != nil || m.tabs[1].name != "bravo" {
		t.Fatalf("esc did not cancel rename: dlg %+v name %q", m.dlg, m.tabs[1].name)
	}
}

func TestSlowClicksOnTabBarDoNotRename(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 120, 30)
	m.tabs[0].name = "alpha"
	m = press(t, m, "ctrl+a", "c")
	m.tabs[1].name = "bravo"
	x, _ := findViewCell(t, m.View(), "alpha")
	m = clickAt(t, m, x, 0)
	m.tabClicks.at = time.Now().Add(-time.Second)
	m = clickAt(t, m, x, 0)
	if m.dlg != nil {
		t.Fatalf("slow clicks opened dialog: %+v", m.dlg)
	}
}
