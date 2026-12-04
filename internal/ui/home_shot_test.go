package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestHomeFixtureShowsPulseStyleCards(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 4, 10, 10, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	wide := homeShotModel(t, 140, 52)
	plain := ansi.Strip(wide.View())
	for _, want := range []string{"kind-k2", "shop", "pods 12/14", "nodes 3", "forwards 1/2", "errors", `namespaces "cluster1" not found`, kindEdge, "Explore"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("wide home lacks %q:\n%s", want, plain)
		}
	}
	if strings.Contains(plain, `"Failure"`) || strings.Contains(plain, `atus":`) {
		t.Fatalf("raw json in wide home:\n%s", plain)
	}
	writeKindShot(t, "k2-home.ansi", wide)

	split := homeShotSplit(t)
	splain := ansi.Strip(split.View())
	if !strings.Contains(splain, "kind-k2") || !strings.Contains(splain, "pods 12/14") {
		t.Fatalf("split home:\n%s", splain)
	}
	writeKindShot(t, "k2-home-split.ansi", split)

	narrow := homeShotModel(t, 70, 40)
	nplain := ansi.Strip(narrow.View())
	if !strings.Contains(nplain, "kind-k2") || !strings.Contains(nplain, "pods 12/14") {
		t.Fatalf("narrow home:\n%s", nplain)
	}
	writeKindShot(t, "k2-home-narrow.ansi", narrow)
}

func homeShotModel(t *testing.T, width, height int) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), nsCluster())
	seedHomeFixture(&m)
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	m = next.(model)
	seedHomeFixture(&m)
	return m
}

func homeShotSplit(t *testing.T) model {
	t.Helper()
	m := homeShotModel(t, 140, 52)
	m = pressSettle(t, m, "ctrl+a", "%")
	m = open(t, m, "pods")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 52})
	return next.(model)
}
