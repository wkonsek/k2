package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestShellSelectionWorksAfterProgramTurnsMouseOff(t *testing.T) {
	dir := t.TempDir()
	on, off := filepath.Join(dir, "on"), filepath.Join(dir, "off")
	script := `stty -echo; printf '\033[?1000h\033[?1002h\033[?1006h'; echo > ` + on + `; while [ ! -f ` + off + ` ]; do sleep 0.05; done; printf '\033[?1000l\033[?1006l'; printf 'HELLO-SEL\nMARK-ME-NOW\n'; sleep 30`
	h := startScriptShell(t, func(m *model) { m.width, m.height = 120, 40 }, script)
	waitFile(t, on)
	deadline := time.Now().Add(3 * time.Second)
	for !h.m.ed.t.MouseOn() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !h.m.ed.t.MouseOn() {
		t.Fatal("inner mouse never turned on")
	}
	if !h.m.forwardTermMouse(tea.MouseMsg{X: 3, Y: 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress}) {
		t.Fatal("mouse not forwarded while the program wants it")
	}
	if err := os.WriteFile(off, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h.pump(func() bool { return strings.Contains(h.screen(), "MARK-ME-NOW") && !h.m.ed.t.MouseOn() }, "mouse off")
	for i := 0; i < 3; i++ {
		x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
		if got := dragCopy(t, h, x, y, x+8, y); got != "HELLO-SEL" {
			t.Fatalf("copy %d after mouse off: %q", i+1, got)
		}
	}
}
