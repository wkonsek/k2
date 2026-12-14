package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func runes(s string) tea.KeyMsg {
	return tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
}

func TestSplitMouseMotionIsNotTypedIntoShell(t *testing.T) {
	h := startSelectShell(t, nil)
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	for _, chunk := range []tea.KeyMsg{
		{Type: tea.KeyEscape},
		runes("[<32;62;7M"),
		runes("[<32;85;7M"),
		{Type: tea.KeyEscape},
		runes("["),
		runes("<32;51;35M"),
		runes("[<32;31"),
		runes(";33M"),
	} {
		h.send(chunk)
	}
	if !h.m.ed.drag {
		t.Fatal("drag was interrupted by split mouse reports")
	}
	if h.m.ed.bx == x {
		t.Logf("selection end x %d", h.m.ed.bx)
	}
	h.send(tea.MouseMsg{X: x + 4, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	if strings.Contains(h.m.ed.t.Plain(), "32;") {
		t.Fatalf("mouse report text reached the shell:\n%s", h.m.ed.t.Plain())
	}
}

func TestMouseTailAfterEscIsDropped(t *testing.T) {
	h := startSelectShell(t, nil)
	h.send(tea.KeyMsg{Type: tea.KeyEscape})
	h.send(runes("32;62;7M32;85;7M"))
	if h.m.mouseIn.pend != "" {
		t.Fatalf("pending %q", h.m.mouseIn.pend)
	}
}

func TestPlainBracketsStillTyped(t *testing.T) {
	m := model{}
	next, _, handled := m.filterMouseLeak(runes("[abc]"))
	if handled {
		t.Fatalf("plain text was swallowed: %#v", next)
	}
	_, _, handled = m.filterMouseLeak(runes("32;62;7M"))
	if handled {
		t.Fatal("typed digits without a mouse prefix were swallowed")
	}
}

func TestRebuiltMouseMotionParsing(t *testing.T) {
	mm := parseSGRMouse("32", "62", "7", "M")
	if mm.Action != tea.MouseActionMotion || mm.Button != tea.MouseButtonLeft || mm.X != 61 || mm.Y != 6 {
		t.Fatalf("%+v", mm)
	}
	mm = parseSGRMouse("0", "3", "4", "m")
	if mm.Action != tea.MouseActionRelease {
		t.Fatalf("release %+v", mm)
	}
}

func TestShellDragOutsidePaneKeepsSelecting(t *testing.T) {
	h := startSelectShell(t, nil)
	clip, _ := shellCopies(t)
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: 400, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	if !h.m.ed.drag {
		t.Fatal("drag stopped outside the pane")
	}
	h.send(tea.MouseMsg{X: 400, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	drainMsgs(h)
	if len(*clip) != 1 || !strings.HasPrefix((*clip)[0], "HELLO-SEL") {
		t.Fatalf("copied %q", *clip)
	}
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: -5, Y: -3, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	if !h.m.ed.drag {
		t.Fatal("drag stopped on negative coordinates")
	}
}
