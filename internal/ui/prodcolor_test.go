package ui

import (
	"strings"
	"testing"

	"k2/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func prodSplit(t *testing.T, prod []string, ctxs []string) model {
	t.Helper()
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = prod
	cfg.UI.LogoTitleColor = "context"
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, ctxs)
	m.syncTheme()
	return m
}

func logoColorOf(m model) string {
	return logoPixelColor(m.sideStrip(m.width, m.stripH()))
}

func redHueOK(c lipgloss.Color) bool {
	h, s, _ := rgbToHsl(rgb01(c))
	return (h >= 335 || h <= 15) && s >= 0.3
}

func TestProdPaneTitleStreakAndContextAreRed(t *testing.T) {
	m := prodSplit(t, []string{"prod-eu-1"}, []string{"kind-dev", "prod-eu-1"})
	if got := m.paneStrip(1); got != th.Danger {
		t.Fatalf("prod streak base %q want %q", got, th.Danger)
	}
	dev := m.paneStrip(0)
	if dev == "" || dev == th.Danger {
		t.Fatalf("normal pane streak %q", dev)
	}
	view := m.View()
	top := topOf(view, "prod-eu-1")
	if !strings.Contains(ansi.Strip(top), "■■■■ ■■ ■") {
		t.Fatalf("prod pane has no streak:\n%s", ansi.Strip(top))
	}
	if !strings.Contains(top, streakCell(th.Danger, 4)) {
		t.Fatalf("prod streak is not red:\n%q", top)
	}
	if !sameColor(colorBefore(top, "prod-eu-1"), sgr(th.Danger)) {
		t.Fatalf("prod title context %q want red %q", colorBefore(top, "prod-eu-1"), sgr(th.Danger))
	}
	if !sameColor(colorBefore(top, "╭"), sgr(th.Danger)) {
		t.Fatalf("prod frame not red: %q", colorBefore(top, "╭"))
	}
	m.focusPane(1)
	m.syncTheme()
	if !sameColor(logoColorOf(m), sgr(th.Danger)) {
		t.Fatalf("focused prod logo %q want red", logoColorOf(m))
	}
	_, style := m.ctxLabel()
	if style.GetForeground() != th.Danger {
		t.Fatalf("bottom context %v want red", style.GetForeground())
	}
	m.focusPane(0)
	m.syncTheme()
	if !sameColor(logoColorOf(m), sgr(dev)) {
		t.Fatalf("normal pane logo %q want %q", logoColorOf(m), sgr(dev))
	}
	if top := topOf(m.View(), "kind-dev"); !sameColor(colorBefore(top, "kind-dev"), sgr(dev)) {
		t.Fatalf("normal pane title lost its strip color")
	}
}

func TestTwoProdContextsGetDistinctRedShades(t *testing.T) {
	for _, name := range theme.Names() {
		p, _ := theme.Lookup(name)
		m := prodSplit(t, []string{"prod-eu-1", "prod-us-1"}, []string{"prod-eu-1", "prod-us-1"})
		useTheme(p)
		a, b := m.paneStrip(0), m.paneStrip(1)
		if a != p.Danger {
			t.Errorf("%s: first prod %q want danger %q", name, a, p.Danger)
		}
		if b == "" || a == b {
			t.Errorf("%s: prod shades not distinct: %q %q", name, a, b)
		}
		if colorDist(a, b) < 0.16 {
			t.Errorf("%s: prod shades too close: %q %q (%.3f)", name, a, b, colorDist(a, b))
		}
		if !redHueOK(b) {
			h, _, _ := rgbToHsl(rgb01(b))
			t.Errorf("%s: second prod shade %q is not red (hue %.0f)", name, b, h)
		}
		for focus, want := range map[int]lipgloss.Color{0: a, 1: b} {
			m.focusPane(focus)
			m.syncTheme()
			if m.paneStrip(m.focus) != want {
				t.Fatalf("%s: focus %d strip %q want %q", name, focus, m.paneStrip(m.focus), want)
			}
			_, style := m.ctxLabel()
			if style.GetForeground() != want {
				t.Errorf("%s: focus %d bottom context %v want %v", name, focus, style.GetForeground(), want)
			}
			if !sameColor(logoColorOf(m), sgr(want)) {
				t.Errorf("%s: focus %d logo %q want %q", name, focus, logoColorOf(m), sgr(want))
			}
			view := m.View()
			top := topOf(view, m.context)
			if !strings.Contains(top, streakCell(want, 4)) && !strings.Contains(top, streakCell(streakHighlight(want), 1)) {
				t.Errorf("%s: focus %d title streak not in its shade %q:\n%q", name, focus, want, top)
			}
			if !sameColor(colorBefore(top, m.context), sgr(want)) {
				t.Errorf("%s: focus %d title context %q want %q", name, focus, colorBefore(top, m.context), sgr(want))
			}
		}
	}
	useTheme(theme.Nord())
}

func TestProdShadesStayDistinctForThreeAndMore(t *testing.T) {
	for _, name := range theme.Names() {
		p, _ := theme.Lookup(name)
		useTheme(p)
		shades := prodRedShades(6)
		if len(shades) != 6 || shades[0] != p.Danger {
			t.Fatalf("%s: shades %v", name, shades)
		}
		for i, c := range shades {
			if !redHueOK(c) {
				h, _, _ := rgbToHsl(rgb01(c))
				t.Errorf("%s: shade %d %q leaves the red family (hue %.0f)", name, i, c, h)
			}
			for j := i + 1; j < len(shades); j++ {
				if c == shades[j] {
					t.Errorf("%s: shades %d and %d are identical %q", name, i, j, c)
				}
			}
		}
	}
	useTheme(theme.Nord())
}

func TestSameProdContextSharesItsRedShade(t *testing.T) {
	m := prodSplit(t, []string{"prod-eu-1", "prod-us-1"}, []string{"prod-eu-1", "prod-us-1", "prod-eu-1"})
	if m.paneStrip(0) != m.paneStrip(2) {
		t.Fatalf("same prod context got different shades: %q %q", m.paneStrip(0), m.paneStrip(2))
	}
	if m.paneStrip(0) == m.paneStrip(1) {
		t.Fatal("different prod contexts share a shade")
	}
	m = prodSplit(t, []string{"prod-eu-1"}, []string{"prod-eu-1", "prod-eu-1"})
	if m.paneStrip(0) != th.Danger || m.paneStrip(1) != th.Danger {
		t.Fatalf("two panes on one prod context: %q %q", m.paneStrip(0), m.paneStrip(1))
	}
}

func TestNonProdStripsSkipDangerAndStayStable(t *testing.T) {
	m := prodSplit(t, []string{"prod-eu-1"}, []string{"kind-dev", "prod-eu-1", "staging-eu-1"})
	plain := stripColors(2)
	if m.paneStrip(0) != plain[0] || m.paneStrip(2) != plain[1] {
		t.Fatalf("prod pane shifted the normal colors: %q %q want %v", m.paneStrip(0), m.paneStrip(2), plain)
	}
	for _, i := range []int{0, 2} {
		if m.paneStrip(i) == th.Danger {
			t.Fatal("normal pane got the danger red")
		}
	}
}

func TestSingleProdPaneLogoStaysAccent(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	cfg.UI.LogoTitleColor = "context"
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "prod-eu-1"
	m.syncTheme()
	if m.contextStrips() != nil || m.paneStrip(m.focus) != "" {
		t.Fatal("single pane should have no streak")
	}
	if hasStreak(m.View()) {
		t.Fatal("single pane shows a streak")
	}
	if !sameColor(logoColorOf(m), sgr(logoBase("accent"))) {
		t.Fatalf("single prod pane logo %q want accent", logoColorOf(m))
	}
	_, style := m.ctxLabel()
	if style.GetForeground() != errStyle.GetForeground() {
		t.Fatalf("single prod pane bottom context %v", style.GetForeground())
	}
}

func TestUnreachableProdKeepsDangerRed(t *testing.T) {
	m := prodSplit(t, []string{"prod-eu-1", "prod-us-1"}, []string{"prod-eu-1", "prod-us-1"})
	m.focusPane(1)
	m.syncTheme()
	if m.gone == nil {
		m.gone = map[string]string{}
	}
	m.gone[infoKey(m.kubeconfig, m.context)] = "unreachable"
	if m.goneReason() == "" {
		t.Fatal("expected unreachable")
	}
	if m.logoStreakColor() != th.Danger {
		t.Fatalf("unreachable logo %q want %q", m.logoStreakColor(), th.Danger)
	}
	_, style := m.ctxLabel()
	if style.GetForeground() != errStyle.GetForeground() {
		t.Fatalf("unreachable bottom context %v", style.GetForeground())
	}
}

func TestProdStripsOffKeepsDangerRed(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1", "prod-us-1"}
	cfg.UI.ContextStrips = false
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"prod-eu-1", "prod-us-1"})
	m.syncTheme()
	if m.contextStrips() != nil {
		t.Fatal("strips on")
	}
	view := m.View()
	if colorBefore(view, "┃") != sgr(th.Danger) {
		t.Fatalf("prod frame %q", colorBefore(view, "┃"))
	}
	_, style := m.ctxLabel()
	if style.GetForeground() != errStyle.GetForeground() {
		t.Fatalf("bottom context %v", style.GetForeground())
	}
}
