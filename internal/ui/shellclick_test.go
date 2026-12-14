package ui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func shellClickAt(h *edHarness, x, y int) {
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
}

func shellCopies(t *testing.T) (*[]string, *[]string) {
	t.Helper()
	var clip, prim []string
	oldC, oldP := clipboardRun, primaryRun
	t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
	clipboardRun = func(mode, text string) (string, error) { clip = append(clip, text); return "test", nil }
	primaryRun = func(mode, text string) (string, error) { prim = append(prim, text); return "test", nil }
	return &clip, &prim
}

func TestShellDoubleClickSelectsWord(t *testing.T) {
	h := startSelectShell(t, nil)
	clip, prim := shellCopies(t)
	x, y := findViewCell(t, h.m.View(), "MARK-ME-NOW")
	shellClickAt(h, x+2, y)
	shellClickAt(h, x+2, y)
	drainMsgs(h)
	if len(*clip) != 1 || (*clip)[0] != "MARK-ME-NOW" || len(*prim) != 1 || (*prim)[0] != "MARK-ME-NOW" {
		t.Fatalf("double click copied clipboard %q primary %q", *clip, *prim)
	}
	if !h.m.ed.mark {
		t.Fatal("double click selection is not highlighted")
	}
}

func TestShellTripleClickSelectsLine(t *testing.T) {
	h := startSelectShell(t, nil)
	clip, _ := shellCopies(t)
	x, y := findViewCell(t, h.m.View(), "MARK-ME-NOW")
	shellClickAt(h, x+2, y)
	shellClickAt(h, x+2, y)
	shellClickAt(h, x+2, y)
	drainMsgs(h)
	if len(*clip) != 2 || (*clip)[1] != "MARK-ME-NOW" {
		t.Fatalf("triple click copied %q", *clip)
	}
}

func TestShellSingleClickCopiesNothing(t *testing.T) {
	h := startSelectShell(t, nil)
	clip, _ := shellCopies(t)
	x, y := findViewCell(t, h.m.View(), "MARK-ME-NOW")
	shellClickAt(h, x+2, y)
	drainMsgs(h)
	if len(*clip) != 0 || h.m.ed.mark {
		t.Fatalf("single click copied %q mark %v", *clip, h.m.ed.mark)
	}
}

func TestWordSpanKeepsWordChars(t *testing.T) {
	row := []rune("run ./bin/app-server_v1.2:8080/path now")
	a, b, ok := wordSpan(row, 8)
	if !ok || string(row[a:b+1]) != "./bin/app-server_v1.2:8080/path" {
		t.Fatalf("span %q", string(row[a:b+1]))
	}
	if _, _, ok := wordSpan(row, 3); ok {
		t.Fatal("space should not select a word")
	}
}
