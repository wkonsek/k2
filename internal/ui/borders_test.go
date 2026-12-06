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
		m.cfg.UI.SidebarPosition = "left"
		m.kubeconfig, m.context = "/kc", "kind-dev"
		m = resize(t, m, 120, 30)
		m = press(t, m, "ctrl+a", "v")
		view := ansi.Strip(m.View())
		if strings.ContainsAny(view, "╭╮╰╯") {
			t.Fatalf("square %s used rounded corners:\n%s", style, view)
		}
		switch style {
		case "normal":
			if strings.ContainsAny(view, "┏┓┗┛━┃╔") {
				t.Fatalf("square normal should stay thin:\n%s", view)
			}
			if !strings.Contains(view, "┌") {
				t.Fatalf("square normal missing corners:\n%s", view)
			}
		case "thick":
			for _, g := range []string{"┏", "┓", "┗", "┛", "━", "┃"} {
				if !strings.Contains(view, g) {
					t.Fatalf("square thick missing %q:\n%s", g, view)
				}
			}
			if !strings.Contains(view, "┌") {
				t.Fatalf("square thick should keep thin chrome:\n%s", view)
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
		t.Fatalf("rounded chrome missing:\n%s", view)
	}
	if strings.Contains(view, "┌") {
		t.Fatalf("rounded style used thin square corners:\n%s", view)
	}
	for _, g := range []string{"┏", "┓", "┗", "┛", "━", "┃"} {
		if !strings.Contains(view, g) {
			t.Fatalf("rounded thick missing heavy frame %q:\n%s", g, view)
		}
	}
}

func TestActiveFrameHasUniformWeight(t *testing.T) {
	for _, borders := range []string{"square", "rounded"} {
		for _, style := range []string{"thick", "double"} {
			m := newTestModel(t, testEnv(t), nil)
			m.cfg.UI.Borders = borders
			m.cfg.UI.ActiveBorder = style
			m.kubeconfig, m.context = "/kc", "kind-dev"
			m = resize(t, m, 120, 30)
			m = press(t, m, "ctrl+a", "v")
			plain := ansi.Strip(m.View())
			set := "┏┓┗┛━┃"
			if style == "double" {
				set = "╔╗╚╝═║"
			}
			cells, box := activeFrameCells(plain, style)
			if len(cells) == 0 {
				t.Fatalf("%s %s: no active frame\n%s", borders, style, plain)
			}
			for _, r := range cells {
				if !strings.ContainsRune(set, r) {
					t.Fatalf("%s %s mixed weight %q in frame:\n%s\nbox:\n%s", borders, style, string(r), plain, box)
				}
			}
		}
	}
}

func TestBorderStyleShots(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	square := homeShotSplit(t)
	square.cfg.UI.Borders = "square"
	plain := ansi.Strip(square.View())
	if !strings.Contains(plain, "┏") || !strings.Contains(plain, "┌") || !strings.Contains(plain, "kind-k2") {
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

func activeFrameCells(plain, style string) (cells []rune, box string) {
	tl, tr, bl, br := '┏', '┓', '┗', '┛'
	if style == "double" {
		tl, tr, bl, br = '╔', '╗', '╚', '╝'
	}
	lines := strings.Split(strings.TrimRight(plain, "\n"), "\n")
	top, left, right := -1, -1, -1
	for i, line := range lines {
		runes := []rune(line)
		for j, r := range runes {
			if r != tl {
				continue
			}
			top, left = i, j
			for k := j + 1; k < len(runes); k++ {
				if runes[k] == tr {
					right = k
				}
			}
			break
		}
		if top >= 0 {
			break
		}
	}
	if top < 0 || right < 0 {
		return nil, ""
	}
	bot := -1
	for i := top + 1; i < len(lines); i++ {
		runes := []rune(lines[i])
		if left < len(runes) && runes[left] == bl {
			bot = i
			break
		}
	}
	if bot < 0 {
		return nil, ""
	}
	var out []rune
	var b strings.Builder
	for i := top; i <= bot; i++ {
		runes := []rune(lines[i])
		if right >= len(runes) {
			return nil, ""
		}
		if i == top || i == bot {
			for j := left; j <= right; j++ {
				r := runes[j]
				if i == top && j != left && j != right && !strings.ContainsRune("┌┐└┘─│╭╮╰╯┏┓┗┛━┃╔╗╚╝═║", r) {
					continue
				}
				out = append(out, r)
			}
		} else {
			out = append(out, runes[left], runes[right])
		}
		b.WriteString(string(runes[left : right+1]))
		b.WriteByte('\n')
	}
	_ = bl
	_ = br
	return out, b.String()
}
