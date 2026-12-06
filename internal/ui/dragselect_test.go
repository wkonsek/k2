package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func sendMouse(t *testing.T, m model, x, y int, btn tea.MouseButton, act tea.MouseAction) model {
	t.Helper()
	next, cmd := m.Update(tea.MouseMsg{X: x, Y: y, Button: btn, Action: act})
	return settle(t, next.(model), cmd)
}

func dragCopyAt(t *testing.T, m model, x0, y0, x1, y1 int) (model, string) {
	t.Helper()
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	m.status = ""
	m = sendMouse(t, m, x0, y0, tea.MouseButtonLeft, tea.MouseActionPress)
	m = sendMouse(t, m, x1, y1, tea.MouseButtonLeft, tea.MouseActionMotion)
	m = sendMouse(t, m, x1, y1, tea.MouseButtonLeft, tea.MouseActionRelease)
	if !strings.HasPrefix(m.status, "copied") {
		t.Fatalf("status %q copied %q", m.status, got)
	}
	return m, got
}

func hasFrameGlyph(s string) bool {
	return strings.ContainsAny(s, "┌┐└┘│╭╮╰╯┏┓┗┛━┃╔╗╚╝═║")
}

func describeDragModel(t *testing.T) model {
	t.Helper()
	f := describeCluster()
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, c := m.openPods()
	m = settle(t, n.(model), c)
	m = press(t, m, "down")
	m = pressSettle(t, m, "d")
	if m.stage != "describe" {
		t.Fatalf("stage %s", m.stage)
	}
	return resize(t, m, 140, 40)
}

func TestDescribeDragCopiesInterior(t *testing.T) {
	m := describeDragModel(t)
	view := m.View()
	x, y := findViewCell(t, view, "FailedMount")
	ox, oy, _, _ := m.contentOrigin(m.logID)
	if x < ox || y < oy {
		t.Fatalf("FailedMount at %d,%d origin %d,%d", x, y, ox, oy)
	}
	_, got := dragCopyAt(t, m, x, y, x+len("FailedMount")-1, y)
	if got != "FailedMount" {
		t.Fatalf("copied %q", got)
	}
	if hasFrameGlyph(got) {
		t.Fatalf("frames in selection: %q", got)
	}
}

func TestTableDragCopiesInterior(t *testing.T) {
	f := describeCluster()
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, c := m.openPods()
	m = settle(t, n.(model), c)
	m = resize(t, m, 140, 40)
	view := m.View()
	x, y := findViewCell(t, view, "web-1")
	_, got := dragCopyAt(t, m, x, y, x+len("web-1")-1, y)
	if !strings.Contains(got, "web-1") {
		t.Fatalf("copied %q", got)
	}
	if hasFrameGlyph(got) {
		t.Fatalf("frames in selection: %q", got)
	}
}

func TestTableClickSelectsRow(t *testing.T) {
	f := describeCluster()
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, c := m.openPods()
	m = settle(t, n.(model), c)
	m = resize(t, m, 140, 40)
	start := m.content.Index()
	view := m.View()
	_, y := findViewCell(t, view, "web-1")
	ox, _, w, _ := m.contentOrigin(m.logID)
	x := ox + min(4, w-1)
	m = sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	if !m.sel.drag {
		t.Fatal("press should start a drag")
	}
	m = sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionRelease)
	if m.sel.drag {
		t.Fatal("release left a drag")
	}
	if m.content.Index() == start && start != 0 {
		// may already be on web-1; just require a valid item
	}
	it, ok := m.content.SelectedItem().(item)
	if !ok || !strings.Contains(it.id, "web-1") && !strings.Contains(it.title, "web-1") && !strings.Contains(itemID(it), "web-1") {
		// item.id format may be shop/web-1
		if !ok {
			t.Fatal("no selected item")
		}
		if !strings.Contains(it.id, "web-1") && !strings.Contains(it.title, "web-1") {
			t.Fatalf("selected %+v", it)
		}
	}
}

func itemID(it item) string { return it.id }

func TestClickOtherPaneDoesNotSelect(t *testing.T) {
	f := describeCluster()
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, c := m.openPods()
	m = settle(t, n.(model), c)
	m = resize(t, m, 140, 40)
	next, cmd := m.split(true)
	m = settle(t, next.(model), cmd)
	m = open(t, m, "pods")
	m = resize(t, m, 140, 40)
	if len(m.panes) < 2 && m.tabs[m.tab].root.Count() < 2 {
		t.Fatalf("no split: panes %d", len(m.panes))
	}
	focus := m.logID
	var other string
	for id, r := range m.paneHitRects() {
		if id != focus && r.W > 4 && r.H > 2 {
			other = id
			m = sendMouse(t, m, r.X+2, r.Y+1, tea.MouseButtonLeft, tea.MouseActionPress)
			break
		}
	}
	if other == "" {
		t.Fatal("no other pane")
	}
	if m.logID == focus {
		t.Fatalf("focus stayed on %s, want %s", focus, other)
	}
	if m.sel.drag {
		t.Fatal("focus click started a drag")
	}
}

func TestDragSelectShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := describeDragModel(t)
	x, y := findViewCell(t, m.View(), "FailedMount")
	m = sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	m = sendMouse(t, m, x+20, y+3, tea.MouseButtonLeft, tea.MouseActionMotion)
	if !m.sel.drag {
		t.Fatal("describe drag not armed")
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "FailedMount") {
		t.Fatalf("describe shot:\n%s", plain)
	}
	writeKindShot(t, "k2-drag-describe.ansi", m)

	f := describeCluster()
	tab := newTestModel(t, testEnv(t), f)
	tab.kubeconfig, tab.context, tab.namespace = "/kc", "kind-dev", "shop"
	n, c := tab.openPods()
	tab = settle(t, n.(model), c)
	tab = resize(t, tab, 140, 40)
	x, y = findViewCell(t, tab.View(), "web-1")
	tab = sendMouse(t, tab, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	tab = sendMouse(t, tab, x+24, y, tea.MouseButtonLeft, tea.MouseActionMotion)
	if !tab.sel.drag {
		t.Fatal("table drag not armed")
	}
	writeKindShot(t, "k2-drag-table.ansi", tab)
}
