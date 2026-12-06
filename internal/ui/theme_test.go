package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"k2/internal/theme"
)

func TestProdPaneKeepsThemeWithSkullOnEveryTheme(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	for _, name := range theme.Names() {
		t.Run(name, func(t *testing.T) {
			cfg := testEnv(t)
			cfg.Theme = name
			cfg.Prod = []string{"prod-eu-1", "kind-prod"}
			m := newTestModel(t, cfg, nil)
			if th.Name != name {
				t.Fatalf("active theme %q, want %q", th.Name, name)
			}
			prod := stylePrefix(paneBorderStyle(true, true))

			m.context = "kind-prod"
			m.commit()
			second := freshPane(m.cfg.Keys)
			second.context = "kind-dev"
			m.panes = append(m.panes, second)
			m.tabs[0].root = m.tabs[0].root.SplitDown(m.logID, second.logID)

			out := m.View()
			if got := colorBefore(out, "1 "+skull+" "); got != prod {
				t.Fatalf("prod pane border color %q, want %q", got, prod)
			}

			if got := colorBefore(out[strings.Index(out, "1 "+skull):], "kind-prod"); got != stylePrefix(lipgloss.NewStyle().Foreground(th.Accent).Bold(true)) {
				t.Fatalf("prod context color %q, want the theme accent", got)
			}
			if got := colorBefore(out, "2 \x1b[0m"); got != sgr(th.Muted) {
				t.Fatalf("dev pane border color %q, want muted %q", got, sgr(th.Muted))
			}
			if !strings.Contains(ansi.Strip(out), skull+" kind-prod") {
				t.Fatal("sidebar does not show the skull next to the context")
			}
			if m.accent() != th.Danger {
				t.Fatal("focused accent must be danger on prod")
			}

			m.context = "kind-dev"
			out = m.View()
			if strings.Contains(out, skull) {
				t.Fatal("skull shown for a non-prod context")
			}
			frame := lipgloss.NewStyle().Foreground(glow(th.Accent)).Render("x")
			if got := colorBefore(out, "1 \x1b[0m"); got != frame[:strings.Index(frame, "x")] {
				t.Fatalf("focused dev pane color %q, want glowing accent %q", got, frame[:strings.Index(frame, "x")])
			}
		})
	}
	useTheme(theme.Nord())
}

func TestUnknownThemeFallsBackToNord(t *testing.T) {
	cfg := testEnv(t)
	cfg.Theme = "nope"
	newTestModel(t, cfg, nil)
	if th != theme.Nord() {
		t.Fatalf("theme %q", th.Name)
	}
}
