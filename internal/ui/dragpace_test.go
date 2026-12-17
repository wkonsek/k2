package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/kube"
)

func busyMlogModel(t *testing.T) model {
	t.Helper()
	m := mlogTestModel(t)
	m.cfg.Logs.MultiMaxLines = 5000
	m.width, m.height = 160, 50
	var lines []kube.LogLine
	for i := 0; i < 5000; i++ {
		lines = append(lines, kube.LogLine{Pod: fmt.Sprintf("web-%d", i%3), Container: "app", Text: fmt.Sprintf("INFO request %05d handled path=/items/%d status=200 and the text keeps going past the pane width for a while", i, i)})
	}
	m.applyMlog(mlogMsg{pane: m.logID, key: mlogKey(m.namespace, m.vs.ml.q), lines: lines, stream: true})
	return m
}

func update(m model, msg tea.Msg) (model, tea.Cmd) {
	next, cmd := m.Update(msg)
	return next.(model), cmd
}

func motion(x, y int) tea.MouseMsg {
	return tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion}
}

func holdPace(m model) {
	m.pace.last = time.Now().Add(time.Hour)
}

func TestLogDragKeepsOnlyTheLatestMotion(t *testing.T) {
	trueColor(t)
	m := busyMlogModel(t)
	ox, oy, _, h := m.contentOrigin(m.logID)
	m, _ = update(m, tea.MouseMsg{X: ox + 12, Y: oy + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	_ = m.View()
	m, _ = update(m, motion(ox+20, oy+3))
	if m.sel.by != 3 {
		t.Fatalf("first motion not applied: by %d", m.sel.by)
	}
	before := m.View()
	holdPace(m)
	var ticks int
	for y := oy + 4; y < oy+h-3; y++ {
		var cmd tea.Cmd
		m, cmd = update(m, motion(ox+30, y))
		if cmd != nil {
			ticks++
		}
		if m.sel.by != 3 {
			t.Fatalf("queued motion did work: by %d", m.sel.by)
		}
		if m.View() != before {
			t.Fatal("queued motion rendered a new frame")
		}
	}
	if ticks != 1 {
		t.Fatalf("want one flush tick for the burst, got %d", ticks)
	}
	m, _ = update(m, dragFlushMsg{})
	if want := h - 4; m.sel.by != want || m.sel.bx != 30 {
		t.Fatalf("flush did not apply the latest motion: (%d,%d) want (30,%d)", m.sel.bx, m.sel.by, want)
	}
	after := m.View()
	if after == before {
		t.Fatal("flush did not redraw the selection")
	}
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	m, cmd := update(m, tea.MouseMsg{X: ox + 30, Y: oy + h - 4, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	runCmd(m, cmd)
	lines := strings.Split(got, "\n")
	if len(lines) != h-5 || !strings.HasPrefix(lines[0], "web-") || strings.Contains(got, "…") {
		t.Fatalf("copied %d lines: %q", len(lines), got)
	}
	m, _ = update(m, dragFlushMsg{})
	if m.sel.drag {
		t.Fatal("late flush restarted the drag")
	}
}

func TestShellDragKeepsOnlyTheLatestMotion(t *testing.T) {
	trueColor(t)
	h := startSelectShell(t, nil)
	view := h.m.View()
	x, y := findViewCell(t, view, "HELLO-SEL")
	x2, y2 := findViewCell(t, view, "MARK-ME-NOW")
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	_ = h.m.View()
	h.send(motion(x+2, y))
	bx := h.m.ed.bx
	frame := h.m.View()
	holdPace(h.m)
	for xx := x + 3; xx <= x2+10; xx++ {
		h.send(motion(xx, y2))
		if h.m.ed.bx != bx || h.m.View() != frame {
			t.Fatal("queued shell motion did work")
		}
	}
	h.send(dragFlushMsg{})
	if h.m.ed.by == h.m.ed.ay || h.m.View() == frame {
		t.Fatal("flush did not apply the latest shell motion")
	}
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	oldP := primaryRun
	t.Cleanup(func() { primaryRun = oldP })
	primaryRun = func(mode, text string) (string, error) { return "test", nil }
	h.send(tea.MouseMsg{X: x2 + 10, Y: y2, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if got != "HELLO-SEL\nMARK-ME-NOW" {
		t.Fatalf("copied %q", got)
	}
}

func TestLogDragFramesStayCheap(t *testing.T) {
	m := busyMlogModel(t)
	ox, oy, _, h := m.contentOrigin(m.logID)
	m, _ = update(m, tea.MouseMsg{X: ox + 12, Y: oy + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m, _ = update(m, motion(ox+20, oy+h-4))
	_ = m.View()
	full := testing.Benchmark(func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			_ = m.view()
		}
	})
	holdPace(m)
	queued := testing.Benchmark(func(b *testing.B) {
		mm := m
		for i := 0; i < b.N; i++ {
			mm, _ = update(mm, motion(ox+10+i%40, oy+3+i%(h-6)))
			_ = mm.View()
		}
	})
	t.Logf("full drag frame %v, queued motion %v", time.Duration(full.NsPerOp()), time.Duration(queued.NsPerOp()))
	if queued.NsPerOp()*5 > full.NsPerOp() {
		t.Fatalf("a queued motion costs %v, close to a full frame %v", time.Duration(queued.NsPerOp()), time.Duration(full.NsPerOp()))
	}
}
