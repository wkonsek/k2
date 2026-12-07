package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func wheel(t *testing.T, m model, up bool) model {
	t.Helper()
	btn := tea.MouseButtonWheelDown
	if up {
		btn = tea.MouseButtonWheelUp
	}
	return sendMouse(t, m, 4, 6, btn, tea.MouseActionPress)
}

func TestLogWheelPausesFollowLikePageUp(t *testing.T) {
	m := busyLogsModel(t, 100)
	if !m.logStick {
		t.Fatal("should start following")
	}
	before := bodyRows(ansi.Strip(m.logsBody(90)))
	m = wheel(t, m, true)
	if m.logStick {
		t.Fatal("wheel up did not pause follow")
	}
	moved := bodyRows(ansi.Strip(m.logsBody(90)))
	if moved == before {
		t.Fatal("wheel up did not scroll")
	}
	next := 100
	for i := 0; i < 10; i++ {
		pollLogs(&m, next, 80)
		next += 80
	}
	if got := bodyRows(ansi.Strip(m.logsBody(90))); got != moved {
		t.Fatalf("drifted after wheel up\nbefore:\n%s\nafter:\n%s", moved, got)
	}
	for i := 0; i < 40 && !m.logStick; i++ {
		m = wheel(t, m, false)
	}
	if !m.logStick {
		t.Fatal("wheel to the bottom did not resume follow")
	}
	last := "keep-00099"
	if body := ansi.Strip(m.logsBody(90)); !strings.Contains(body, last) && !strings.Contains(body, "keep-") {
		t.Fatalf("follow view:\n%s", body)
	}
}

func TestSternWheelPausesFollowLikePageUp(t *testing.T) {
	m, next := busyStern(t, 100)
	if !m.logStick {
		t.Fatal("should start following")
	}
	before := bodyRows(ansi.Strip(m.logsBody(110)))
	m = wheel(t, m, true)
	if m.logStick {
		t.Fatal("wheel up did not pause follow")
	}
	moved := bodyRows(ansi.Strip(m.logsBody(110)))
	if moved == before {
		t.Fatal("wheel up did not scroll")
	}
	for i := 0; i < 10; i++ {
		sternPoll(&m, next, 80)
	}
	if got := bodyRows(ansi.Strip(m.logsBody(110))); got != moved {
		t.Fatalf("drifted after wheel up\nbefore:\n%s\nafter:\n%s", moved, got)
	}
	for i := 0; i < 40 && !m.logStick; i++ {
		m = wheel(t, m, false)
	}
	if !m.logStick {
		t.Fatal("wheel to the bottom did not resume follow")
	}
}
