package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestSelectFixtureShowsRightEdgeMarks(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := selectShotModel(t)
	m = press(t, m, " ", " ", " ")
	if len(m.vs.marks) != 3 {
		t.Fatalf("marks %d", len(m.vs.marks))
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "3 selected") || !strings.Contains(plain, markSquare) {
		t.Fatalf("unselected cursor shot:\n%s", plain)
	}
	writeKindShot(t, "k2-select-unselected-cursor.ansi", m)

	m = press(t, m, "up")
	plain = ansi.Strip(m.View())
	if !strings.Contains(plain, "3 selected") {
		t.Fatalf("selected cursor shot:\n%s", plain)
	}
	writeKindShot(t, "k2-select-selected-cursor.ansi", m)
}

func selectShotModel(t *testing.T) model {
	t.Helper()
	m := openAllPods(t)
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	return next.(model)
}
