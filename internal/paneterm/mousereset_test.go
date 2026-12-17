package paneterm

import (
	"os/exec"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func mouseScript(t *testing.T, script string) *Term {
	t.Helper()
	term, err := Start("p1", exec.Command("sh", "-c", script), 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(term.Kill)
	return term
}

func TestResetTurnsInnerMouseOff(t *testing.T) {
	term := mouseScript(t, `printf '\033[?1000h\033[?1002h\033[?1006h'; sleep 0.3; printf '\033c'; sleep 2`)
	waitMouse(t, term, true)
	waitMouse(t, term, false)
	if term.SendMouse(1, 1, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) {
		t.Fatal("mouse still forwarded after a terminal reset")
	}
}

func TestMouseEnabledAfterResetStaysOn(t *testing.T) {
	term := mouseScript(t, `printf '\033[?1000h\033c\033[?1002h\033[?1006h'; sleep 2`)
	waitMouse(t, term, true)
	if !term.SendMouse(1, 1, tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}) {
		t.Fatal("motion not forwarded after reset and re-enable")
	}
}

func TestAnyTrackingResetTurnsMouseOff(t *testing.T) {
	term := mouseScript(t, `printf '\033[?1000h\033[?1002h\033[?1006h'; sleep 0.3; printf '\033[?1000l'; sleep 2`)
	waitMouse(t, term, true)
	waitMouse(t, term, false)
}

func TestLaterTrackingModeReplacesEarlier(t *testing.T) {
	term := mouseScript(t, `printf '\033[?1002h\033[?1000h'; sleep 2`)
	waitMouse(t, term, true)
	if term.SendMouse(1, 1, tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}) {
		t.Fatal("motion forwarded after switching to 1000")
	}
}
