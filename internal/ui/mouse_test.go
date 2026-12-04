package ui

import (
	"testing"

	"k2/internal/layout"

	tea "github.com/charmbracelet/bubbletea"
)

func clickAt(t *testing.T, m model, x, y int) model {
	t.Helper()
	next, cmd := m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	return runCmd(next.(model), cmd)
}

func splitModel(t *testing.T, right bool) (model, string, string) {
	t.Helper()
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 120, 30)
	left := m.logID
	if right {
		m = press(t, m, "ctrl+a", "v")
	} else {
		m = press(t, m, "ctrl+a", "h")
	}
	if len(m.panes) != 2 || m.logID == left {
		t.Fatalf("split failed: panes %d focus %s left %s", len(m.panes), m.logID, left)
	}
	return m, left, m.logID
}

func TestPaneHitRectsCoverSplitAndBorders(t *testing.T) {
	m, left, right := splitModel(t, true)
	rects := m.paneHitRects()
	lr, lok := rects[left]
	rr, rok := rects[right]
	if !lok || !rok || lr.W < 2 || rr.W < 2 {
		t.Fatalf("rects %+v", rects)
	}
	if lr.Contains(rr.X+1, rr.Y+rr.H/2) || rr.Contains(lr.X+lr.W-2, lr.Y+lr.H/2) {
		t.Fatalf("side-by-side rects overlap: left %+v right %+v", lr, rr)
	}
	if _, ok := m.paneAt(lr.X, lr.Y+lr.H/2); !ok {
		t.Fatalf("left panelBox border missed: %+v", lr)
	}
	id, ok := m.paneAt(lr.X, lr.Y+lr.H/2)
	if !ok || id != left {
		t.Fatalf("left border got %q", id)
	}
	id, ok = m.paneAt(rr.X+rr.W-1, rr.Y+rr.H/2)
	if !ok || id != right {
		t.Fatalf("right border got %q", id)
	}
	id, ok = m.paneAt((lr.X+lr.X+lr.W)/2, lr.Y+lr.H/2)
	if !ok || id != left {
		t.Fatalf("left center got %q", id)
	}

	m, top, bot := splitModel(t, false)
	rects = m.paneHitRects()
	tr, tok := rects[top]
	br, bok := rects[bot]
	if !tok || !bok || tr.H < 2 || br.H < 2 {
		t.Fatalf("stacked rects %+v", rects)
	}
	id, ok = m.paneAt(tr.X+tr.W/2, tr.Y)
	if !ok || id != top {
		t.Fatalf("top border got %q", id)
	}
	id, ok = m.paneAt(br.X+br.W/2, br.Y+br.H-1)
	if !ok || id != bot {
		t.Fatalf("bottom border got %q", id)
	}
}

func TestClickFocusesSplitPane(t *testing.T) {
	m, left, right := splitModel(t, true)
	if m.logID != right {
		t.Fatalf("new pane should be focused")
	}
	stage := m.stage
	lr := m.paneHitRects()[left]
	m = clickAt(t, m, lr.X+lr.W/2, lr.Y+lr.H/2)
	if m.logID != left {
		t.Fatalf("click should focus left, got %s", m.logID)
	}
	if m.stage != stage || m.dlg != nil {
		t.Fatalf("focus click ran an action: stage %q dlg %+v", m.stage, m.dlg)
	}
	rr := m.paneHitRects()[right]
	m = clickAt(t, m, rr.X+rr.W-1, rr.Y+1)
	if m.logID != right {
		t.Fatalf("click on right border should focus right, got %s", m.logID)
	}
}

func TestClickFocusOffDoesNotMove(t *testing.T) {
	m, left, right := splitModel(t, true)
	m.cfg.Mouse.FocusOnClick = false
	lr := m.paneHitRects()[left]
	m = clickAt(t, m, lr.X+lr.W/2, lr.Y+lr.H/2)
	if m.logID != right {
		t.Fatalf("disabled click-to-focus moved to %s", m.logID)
	}
}

func TestClickAlreadyFocusedDoesNotSwitch(t *testing.T) {
	m, _, right := splitModel(t, true)
	rr := m.paneHitRects()[right]
	m = clickAt(t, m, rr.X+rr.W/2, rr.Y+rr.H/2)
	if m.logID != right {
		t.Fatalf("click in the focused pane moved to %s", m.logID)
	}
}

func TestRectContains(t *testing.T) {
	r := layout.Rect{X: 2, Y: 3, W: 4, H: 5}
	if !r.Contains(2, 3) || !r.Contains(5, 7) || r.Contains(6, 5) || r.Contains(4, 8) || r.Contains(1, 4) {
		t.Fatalf("contains %+v", r)
	}
}
