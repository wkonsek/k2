package ui

import (
	"strings"
	"testing"

	"k2/internal/config"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestDefaultBordersIsSquare(t *testing.T) {
	if config.Default().UI.Borders != "square" {
		t.Fatalf("default %q", config.Default().UI.Borders)
	}
}

func TestSquareActivePaneHasHeavyCorners(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.UI.Borders = "square"
	m.kubeconfig, m.context = "/kc", "kind-dev"
	m = resize(t, m, 120, 30)
	m = press(t, m, "ctrl+a", "v")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "┏") || !strings.Contains(view, "┓") || !strings.Contains(view, "┗") || !strings.Contains(view, "┛") {
		t.Fatalf("active square corners missing:\n%s", view)
	}
	if !strings.Contains(view, "┌") || !strings.Contains(view, "┐") {
		t.Fatalf("inactive square corners missing:\n%s", view)
	}
	// thin sides, not heavy
	active := lineWith(view, "┏")
	if active == "" || !strings.Contains(active, "─") {
		t.Fatalf("active top should join heavy corners to thin sides:\n%s", view)
	}
	if strings.Contains(active, "━") || strings.Contains(view, "╭") {
		t.Fatalf("square style should not use thick or rounded edges:\n%s", active)
	}
}

func TestRoundedBordersKeepOldLook(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.UI.Borders = "rounded"
	m.kubeconfig, m.context = "/kc", "kind-dev"
	m = resize(t, m, 120, 30)
	m = press(t, m, "ctrl+a", "v")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "╭") || !strings.Contains(view, "╮") {
		t.Fatalf("rounded look missing:\n%s", view)
	}
	if strings.Contains(view, "┏") || strings.Contains(view, "┌") {
		t.Fatalf("rounded style used square corners:\n%s", view)
	}
}

func TestBorderStyleShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	square := homeShotSplit(t)
	square.cfg.UI.Borders = "square"
	plain := ansi.Strip(square.View())
	if !strings.Contains(plain, "┏") || !strings.Contains(plain, "kind-k2") {
		t.Fatalf("square split shot:\n%s", plain)
	}
	writeKindShot(t, "k2-borders-square.ansi", square)

	rounded := homeShotSplit(t)
	rounded.cfg.UI.Borders = "rounded"
	plain = ansi.Strip(rounded.View())
	if !strings.Contains(plain, "╭") || !strings.Contains(plain, "kind-k2") {
		t.Fatalf("rounded split shot:\n%s", plain)
	}
	writeKindShot(t, "k2-borders-rounded.ansi", rounded)
}
