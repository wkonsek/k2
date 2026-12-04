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

func TestSquareActivePaneUsesActiveBorder(t *testing.T) {
	for _, style := range []string{"normal", "thick", "double"} {
		m := newTestModel(t, testEnv(t), nil)
		m.cfg.UI.Borders = "square"
		m.cfg.UI.ActiveBorder = style
		m.kubeconfig, m.context = "/kc", "kind-dev"
		m = resize(t, m, 120, 30)
		m = press(t, m, "ctrl+a", "v")
		view := ansi.Strip(m.View())
		if strings.ContainsAny(view, "┏┓┗┛╭╮╰╯") {
			t.Fatalf("square %s used heavy or rounded corners:\n%s", style, view)
		}
		if !strings.Contains(view, "┌") || !strings.Contains(view, "┐") {
			if style != "double" {
				t.Fatalf("square %s missing square corners:\n%s", style, view)
			}
		}
		switch style {
		case "normal":
			if strings.ContainsAny(view, "━┃╔") {
				t.Fatalf("square normal should stay thin:\n%s", view)
			}
		case "thick":
			if !strings.Contains(view, "━") || !strings.Contains(view, "┃") || !strings.Contains(view, "┌") {
				t.Fatalf("square thick should keep square corners and thicken the sides:\n%s", view)
			}
		case "double":
			if strings.Count(view, "╔") != 1 || !strings.Contains(view, "┌") {
				t.Fatalf("square double should mark only the active pane:\n%s", view)
			}
		}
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
	if !strings.Contains(view, "━") || !strings.Contains(view, "┃") {
		t.Fatalf("rounded thick active border missing:\n%s", view)
	}
}

func TestBorderStyleShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	square := homeShotSplit(t)
	square.cfg.UI.Borders = "square"
	plain := ansi.Strip(square.View())
	if strings.ContainsAny(plain, "┏┓┗┛") || !strings.Contains(plain, "┌") || !strings.Contains(plain, "kind-k2") {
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
