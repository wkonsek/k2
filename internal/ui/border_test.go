package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func normalizeBorders(s string) string {
	r := strings.NewReplacer("┏", "╭", "┓", "╮", "┗", "╰", "┛", "╯", "━", "─", "┃", "│",
		"╔", "╭", "╗", "╮", "╚", "╰", "╝", "╯", "═", "─", "║", "│")
	return r.Replace(s)
}

func borderScreen(t *testing.T, style string, w, h int, keys ...string) string {
	t.Helper()
	cfg := testEnv(t)
	cfg.UI.ActiveBorder = style
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context = "/kc", "kind-dev"
	next, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	m = next.(model)
	m = press(t, m, keys...)
	return ansi.Strip(m.View())
}

func TestActiveBorderKeepsLayout(t *testing.T) {
	layouts := [][]string{nil, {"ctrl+n"}, {"ctrl+v"}, {"ctrl+n", "ctrl+v"}, {"ctrl+v", "Z"}}
	for _, size := range [][2]int{{60, 20}, {100, 30}, {160, 48}} {
		for _, keys := range layouts {
			base := borderScreen(t, "normal", size[0], size[1], keys...)
			for _, style := range []string{"thick", "double"} {
				got := borderScreen(t, style, size[0], size[1], keys...)
				if normalizeBorders(got) != normalizeBorders(base) {
					t.Fatalf("%s %v %v changes the layout:\n%s\n---\n%s", style, size, keys, got, base)
				}
				if style == "thick" {
					if !strings.Contains(got, "┏") || !strings.Contains(got, "━") || !strings.Contains(got, "┃") {
						t.Fatalf("thick should be a full heavy frame:\n%s", got)
					}
				} else if n := strings.Count(got, "╔"); n != 1 {
					t.Fatalf("%s %v %v: %d focused corners\n%s", style, size, keys, n, got)
				}
				for i, line := range strings.Split(got, "\n") {
					if ansi.StringWidth(line) != ansi.StringWidth(strings.Split(base, "\n")[i]) {
						t.Fatalf("line %d width differs", i)
					}
				}
			}
			if strings.ContainsAny(base, "┏╔") {
				t.Fatal("normal must keep the rounded border")
			}
		}
	}
}

func TestActiveBorderProdStaysRed(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.UI.ActiveBorder = "thick"
	cfg.Prod = []string{"prod-eu"}
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context = "/kc", "prod-eu"
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	view := next.(model).View()
	if colorBefore(view, "┃") != sgr(th.Danger) || !strings.Contains(ansi.Strip(view), skull) {
		t.Fatalf("prod border not red: %q", colorBefore(view, "┃"))
	}
}

func TestActiveBorderGlows(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.UI.ActiveBorder = "thick"
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context = "/kc", "kind-dev"
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	view := next.(model).View()
	want := lipgloss.NewStyle().Foreground(glow(th.Accent)).Render("┃")
	if colorBefore(view, "┃") != want[:strings.Index(want, "┃")] {
		t.Fatalf("focused border %q", colorBefore(view, "┃"))
	}
}

func TestDimInactive(t *testing.T) {
	trueColor(t)
	for _, dim := range []bool{false, true} {
		cfg := testEnv(t)
		cfg.UI.DimInactive = dim
		m := newTestModel(t, cfg, nil)
		m.kubeconfig, m.context = "/kc", "kind-dev"
		next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
		m = press(t, next.(model), "ctrl+a", "v")
		ox, oy := m.mainOrigin()
		top := strings.Split(m.View(), "\n")[m.tabBarRows()+oy]
		if ox > 0 {
			top = ansi.Cut(top, ox, ansi.StringWidth(top))
		}
		unfocused := top[:strings.Index(top, "2 ")]
		c := m.contextStrips()["kind-dev"]
		if c == "" {
			t.Fatalf("dim=%v: missing streak color", dim)
		}
		if got := colorBefore(unfocused, "kind-dev"); !sameColor(got, sgr(c)) {
			t.Fatalf("dim=%v: unfocused context color %q want streak %q", dim, got, sgr(c))
		}
		focused := top[strings.Index(top, "2 "):]
		if !sameColor(colorBefore(focused, "kind-dev"), sgr(c)) {
			t.Fatalf("dim=%v: focused context %q want streak %q", dim, colorBefore(focused, "kind-dev"), sgr(c))
		}
		if colorBefore(unfocused, "╭") != sgr(th.Muted) {
			t.Fatal("unfocused border should be muted")
		}
	}

	cfg := testEnv(t)
	cfg.UI.DimInactive = true
	cfg.Prod = []string{"prod-eu"}
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context = "/kc", "prod-eu"
	next, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 30})
	m = press(t, next.(model), "ctrl+a", "v")
	ox, oy := m.mainOrigin()
	top := strings.Split(m.View(), "\n")[m.tabBarRows()+oy]
	if ox > 0 {
		top = ansi.Cut(top, ox, ansi.StringWidth(top))
	}
	unfocused := top[:strings.LastIndex(top, "2 ")]
	c := m.contextStrips()["prod-eu"]
	if colorBefore(unfocused, "╭") != sgr(th.Danger) {
		t.Fatal("prod pane must stay red")
	}
	if c == "" || !sameColor(colorBefore(unfocused, "prod-eu"), sgr(c)) {
		t.Fatalf("prod context name is not the streak color: %q want %q", colorBefore(unfocused, "prod-eu"), sgr(c))
	}
}

func sameColor(got, want string) bool {
	return got != "" && strings.HasSuffix(got, strings.TrimPrefix(want, "\x1b["))
}
