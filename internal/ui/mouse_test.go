package ui

import (
	"fmt"
	"io"
	"testing"
	"time"

	"k2/internal/layout"

	tea "github.com/charmbracelet/bubbletea"
)

func sameMouseCmd(cmd, want tea.Cmd) bool {
	if cmd == nil || want == nil {
		return cmd == nil && want == nil
	}
	return fmt.Sprintf("%T", cmd()) == fmt.Sprintf("%T", want())
}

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

func TestRestoreMouseEnablesForClickFocus(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	if !m.cfg.Mouse.FocusOnClick {
		t.Fatal("focus_on_click should default on")
	}
	if m.shellLive() {
		t.Fatal("no shell in this test")
	}
	cmd := m.restoreMouse()
	if cmd == nil {
		t.Fatal("restoreMouse returned nil")
	}
	if !sameMouseCmd(cmd, tea.EnableMouseCellMotion) {
		t.Fatalf("want EnableMouseCellMotion, got %T %#v", cmd(), cmd())
	}
	m.cfg.Mouse.FocusOnClick = false
	cmd = m.restoreMouse()
	if !sameMouseCmd(cmd, tea.EnableMouseCellMotion) {
		t.Fatalf("mouse stays on for in-pane drag select, got %T %#v", cmd(), cmd())
	}
	m.copy = &copyState{}
	cmd = m.restoreMouse()
	if !sameMouseCmd(cmd, tea.DisableMouse) {
		t.Fatalf("copy mode should disable mouse, got %T %#v", cmd(), cmd())
	}
}

func TestExecResumeReenablesMouse(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	next, cmd := m.Update(execResumeMsg{next: nil})
	if _, ok := next.(model); !ok {
		t.Fatalf("next %T", next)
	}
	if cmd == nil {
		t.Fatal("no restore cmd")
	}
	if !sameMouseCmd(cmd, tea.EnableMouseCellMotion) {
		t.Fatalf("want EnableMouseCellMotion, got %T %#v", cmd(), cmd())
	}
}

func clickSplitBottom(t *testing.T, m model, top, bot string, sgr bool) model {
	t.Helper()
	rects := m.paneHitRects()
	br, ok := rects[bot]
	if !ok || br.W < 2 || br.H < 2 {
		t.Fatalf("bottom rect %+v", rects)
	}
	x, y := br.X+br.W/2, br.Y+br.H/2
	if id, ok := m.paneAt(x, y); !ok || id != bot {
		t.Fatalf("expected bottom pane at %d,%d, got %q ok=%v rects=%+v", x, y, id, ok, rects)
	}
	if m.logID == bot {
		t.Fatal("bottom already focused")
	}
	if sgr {
		return sgrClick(t, m, x, y)
	}
	return clickAt(t, m, x, y)
}

func sgrClick(t *testing.T, m model, x, y int) model {
	t.Helper()
	inR, inW := io.Pipe()
	p := tea.NewProgram(m,
		tea.WithInput(inR),
		tea.WithOutput(io.Discard),
		tea.WithMouseCellMotion(),
		tea.WithoutSignals(),
		tea.WithoutRenderer(),
	)
	done := make(chan tea.Model, 1)
	errc := make(chan error, 1)
	go func() {
		final, err := p.Run()
		errc <- err
		if final != nil {
			done <- final
			return
		}
		close(done)
	}()
	p.Send(tea.WindowSizeMsg{Width: max(m.width, 1), Height: max(m.height, 1)})
	deadline := time.After(3 * time.Second)
	ready := time.After(50 * time.Millisecond)
	select {
	case <-deadline:
		p.Kill()
		inW.Close()
		t.Fatal("program hung before click")
	case <-ready:
	}
	if _, err := fmt.Fprintf(inW, "\x1b[<0;%d;%dM", x+1, y+1); err != nil {
		p.Kill()
		t.Fatalf("write SGR: %v", err)
	}
	time.Sleep(80 * time.Millisecond)
	p.Quit()
	_ = inW.Close()
	select {
	case final := <-done:
		if err := <-errc; err != nil {
			t.Fatalf("program: %v", err)
		}
		return final.(model)
	case <-time.After(3 * time.Second):
		p.Kill()
		t.Fatal("timeout waiting for program after SGR click")
	}
	return m
}

func splitListList(t *testing.T) (m model, top, bot string) {
	t.Helper()
	m, top, bot = splitModel(t, false)
	m.stage, m.kind = "workpods", "pods"
	m.focusID(top)
	m.stage, m.kind = "res", "secrets"
	if m.logID != top {
		t.Fatalf("top should be focused, got %s", m.logID)
	}
	return m, top, bot
}

func TestClickFocusesListListSplit(t *testing.T) {
	m, top, bot := splitListList(t)
	got := clickSplitBottom(t, m, top, bot, false)
	if got.logID != bot {
		t.Fatalf("synthetic click did not focus bottom, got %s", got.logID)
	}
}

func TestSGRClickFocusesBottomListPane(t *testing.T) {
	m, top, bot := splitListList(t)
	got := clickSplitBottom(t, m, top, bot, true)
	if got.logID != bot {
		t.Fatalf("SGR click did not focus bottom list pane, got %s (want %s)", got.logID, bot)
	}
}

func TestClickFocusesHomeUnderPulse(t *testing.T) {
	m, top, bot := splitModel(t, false)
	m.focusID(top)
	m.stage = "pulse"
	if m.logID != top || m.stage != "pulse" {
		t.Fatalf("top pulse: focus %s stage %q", m.logID, m.stage)
	}
	got := clickSplitBottom(t, m, top, bot, true)
	if got.logID != bot {
		t.Fatalf("SGR click did not focus home under pulse, got %s", got.logID)
	}
}

func TestClickFocusesLogsUnderKind(t *testing.T) {
	m, top, bot := splitModel(t, false)
	m.stage = "logs"
	m.logText = "hello from logs"
	m.focusID(top)
	m.stage = "kind"
	if m.logID != top {
		t.Fatalf("top should be focused")
	}
	got := clickSplitBottom(t, m, top, bot, false)
	if got.logID != bot {
		t.Fatalf("click did not focus logs under kind, got %s", got.logID)
	}
}

func TestClickFocusesSplitWithTopHeader(t *testing.T) {
	m, top, bot := splitModel(t, false)
	m.cfg.UI.SidebarPosition = "top"
	m = resize(t, m, m.width, m.height)
	if m.stripH() < 2 {
		t.Fatalf("header strip too small: %d", m.stripH())
	}
	m.focusID(top)
	got := clickSplitBottom(t, m, top, bot, true)
	if got.logID != bot {
		t.Fatalf("SGR click with top header missed bottom pane, got %s strip=%d rects=%+v", got.logID, got.stripH(), got.paneHitRects())
	}
}

func TestClickFocusesSplitWithBottomHeader(t *testing.T) {
	m, top, bot := splitModel(t, false)
	m.cfg.UI.SidebarPosition = "bottom"
	m = resize(t, m, m.width, m.height)
	if m.stripH() < 2 {
		t.Fatalf("header strip too small: %d", m.stripH())
	}
	m.focusID(top)
	got := clickSplitBottom(t, m, top, bot, true)
	if got.logID != bot {
		t.Fatalf("SGR click with bottom header missed bottom pane, got %s strip=%d rects=%+v", got.logID, got.stripH(), got.paneHitRects())
	}
	for _, r := range got.paneHitRects() {
		if r.Y+r.H > m.height-1-m.stripH() {
			t.Fatalf("pane rect overlaps the bottom strip: %+v height=%d strip=%d", r, m.height, m.stripH())
		}
	}
}
