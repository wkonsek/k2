package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func zoomedTwoPanes(t *testing.T) model {
	t.Helper()
	m := actionModel(t, actionCluster())
	m.width, m.height = 120, 40
	m.refit()
	m = pressSettle(t, m, "ctrl+a", "v", "ctrl+a", ";", "ctrl+a", "Z")
	if !m.zoom || len(m.tabIDs()) != 2 {
		t.Fatalf("zoom %v panes %d", m.zoom, len(m.tabIDs()))
	}
	return m
}

func TestZoomedLogDragCopiesTheLineUnderTheMouse(t *testing.T) {
	for _, tabs := range []string{"auto", "always"} {
		m := zoomedTwoPanes(t)
		m.cfg.UI.Tabbar = tabs
		m.refit()
		m = showLog(m, "alpha one\nbravo two\ncharlie three\n")
		x, y := findViewCell(t, m.View(), "bravo two")
		ox, oy, _, _ := m.contentOrigin(m.logID)
		if gx, gy, ok := m.contentCell(m.logID, x, y); !ok || gy != y-oy || gx != x-ox {
			t.Fatalf("%s: cell %d,%d ok %v, origin %d,%d, mouse %d,%d", tabs, gx, gy, ok, ox, oy, x, y)
		}
		m = armDrag(t, m, x, y, x+4, y)
		if sel := strings.TrimSpace(m.selText()); !strings.Contains(sel, "bravo") || strings.Contains(sel, "alpha") || strings.Contains(sel, "charlie") {
			t.Fatalf("%s: mid-drag selection %q", tabs, sel)
		}
		_, got := dragCopyAt(t, m, x, y, x+4, y)
		if !strings.Contains(got, "bravo") || strings.Contains(got, "alpha") || strings.Contains(got, "charlie") {
			t.Fatalf("%s: zoomed log drag copied %q", tabs, got)
		}
	}
}

func TestZoomedTableDragCopiesUnderTheMouse(t *testing.T) {
	m := zoomedTwoPanes(t)
	x, y := findViewCell(t, m.View(), "cache-0")
	_, got := dragCopyAt(t, m, x, y, x+6, y)
	if strings.TrimSpace(got) != "cache-0" {
		t.Fatalf("zoomed table drag copied %q\n%s", got, ansi.Strip(m.View()))
	}
}

func TestZoomedSelectionHighlightSitsUnderTheMouse(t *testing.T) {
	trueColor(t)
	m := zoomedTwoPanes(t)
	m = showLog(m, "alpha one\nbravo two\ncharlie three\n")
	x, y := findViewCell(t, m.View(), "bravo two")
	m = armDrag(t, m, x, y, x+4, y)
	assertSelHighlight(t, m, "bravo")
}

func TestZoomedShellInASplitCopiesUnderTheMouse(t *testing.T) {
	for _, tabs := range []string{"auto", "always"} {
		h := startSelectShell(t, func(m *model) { m.cfg.UI.Tabbar = tabs })
		next, cmd := h.m.split(true)
		h.m = next.(model)
		h.run(cmd)
		h.m.lastPane()
		h.keys("ctrl+a", "Z")
		if !h.m.zoom || !h.m.ed.live() {
			t.Fatalf("%s: zoom %v live %v", tabs, h.m.zoom, h.m.ed.live())
		}
		h.pump(func() bool { return strings.Contains(ansi.Strip(h.m.View()), "MARK-ME-NOW") }, "zoomed shell")
		x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
		if ox, oy, _, _ := h.m.shellOrigin(); x != ox || y != oy {
			t.Fatalf("%s: HELLO-SEL at %d,%d, origin %d,%d", tabs, x, y, ox, oy)
		}
		if got := dragCopy(t, h, x, y, x+8, y); got != "HELLO-SEL" {
			t.Fatalf("%s: zoomed shell copied %q", tabs, got)
		}
		x, y = findViewCell(t, h.m.View(), "MARK-ME-NOW")
		if got := dragCopy(t, h, x+5, y, x+10, y); got != "ME-NOW" {
			t.Fatalf("%s: zoomed shell copied %q", tabs, got)
		}
	}
}
