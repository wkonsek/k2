package ui

import (
	"strings"
	"testing"
	"time"

	"k2/internal/config"
	"k2/internal/theme"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func splitPanes(t *testing.T, m model, ctxs []string) model {
	t.Helper()
	m.context = ctxs[0]
	m.commit()
	root := m.tabs[0].root
	prev := m.logID
	for i, ctx := range ctxs[1:] {
		p := m.snap()
		p.context = ctx
		p.logID = newPaneID()
		m.panes = append(m.panes, p)
		if i%2 == 0 {
			root = root.SplitRight(prev, p.logID)
		} else {
			root = root.SplitDown(prev, p.logID)
		}
		prev = p.logID
	}
	m.tabs[0].root = root
	m.width, m.height = 160, 40
	next, _ := m.Update(tea.WindowSizeMsg{Width: m.width, Height: m.height})
	return next.(model)
}

func topOf(view, ctx string) string {
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(ansi.Strip(line), ctx) && strings.Contains(line, "━") || strings.Contains(ansi.Strip(line), ctx) {
			if strings.Contains(ansi.Strip(line), ctx) {
				return line
			}
		}
	}
	return ""
}

func TestContextStripsThreePanes(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1", "rke2-lab"})
	m.syncTheme()
	colors := m.contextStrips()
	if len(colors) != 3 {
		t.Fatalf("want 3 strip colors, got %v", colors)
	}
	if colors["kind-dev"] == colors["staging-eu-1"] || colors["kind-dev"] == colors["rke2-lab"] || colors["staging-eu-1"] == colors["rke2-lab"] {
		t.Fatalf("colors are not unique: %v", colors)
	}
	view := m.View()
	for ctx, c := range colors {
		if top := topOf(view, ctx); !strings.Contains(top, streakCell(c, 4)) || !hasStreak(top) {
			t.Fatalf("pane %s missing its strip:\n%s", ctx, ansi.Strip(top))
		}
	}

	first := colors
	m.focusPane(2)
	m.syncTheme()
	again := m.contextStrips()
	for ctx, c := range first {
		if again[ctx] != c {
			t.Fatalf("color for %s jumped from %s to %s", ctx, c, again[ctx])
		}
	}
}

func TestContextStripsSharedContext(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1", "kind-dev", "rke2-lab"})
	m.syncTheme()
	colors := m.contextStrips()
	if len(colors) != 3 {
		t.Fatalf("want 3 colors for 3 contexts, got %v", colors)
	}
	view := m.View()
	n := strings.Count(view, streakCell(colors["kind-dev"], 4))
	if n != 2 {
		t.Fatalf("shared context should paint 2 strips, got %d", n)
	}
	if colors["kind-dev"] == colors["staging-eu-1"] || colors["kind-dev"] == colors["rke2-lab"] {
		t.Fatal("shared color leaked to another context")
	}
}

func TestContextStripsSinglePaneNone(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "kind-dev"
	m.syncTheme()
	if len(m.tabIDs()) != 1 || m.contextStrips() != nil {
		t.Fatalf("strips on a single pane: %v", m.contextStrips())
	}
	if strings.Contains(ansi.Strip(m.View()), "■■■■ ■■ ■") {
		t.Fatal("single-pane view painted a strip")
	}
}

func TestContextStripsSameContextTwoPanes(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "kind-dev"})
	m.syncTheme()
	colors := m.contextStrips()
	if len(colors) != 1 || colors["kind-dev"] == "" {
		t.Fatalf("two panes of one context: %v", colors)
	}
	view := m.View()
	if strings.Count(view, streakCell(colors["kind-dev"], 4)) != 2 {
		t.Fatalf("both panes should show the same strip, got %d", strings.Count(view, streakCell(colors["kind-dev"], 4)))
	}
	if !sameColor(colorBefore(topOf(view, "kind-dev"), "kind-dev"), sgr(colors["kind-dev"])) {
		t.Fatalf("context name should use the streak color\n%s", ansi.Strip(topOf(view, "kind-dev")))
	}
	m.shimmer = 1
	view = m.View()
	if !strings.Contains(topOf(view, m.paneCtx(m.focus)), formatStreak(colors["kind-dev"], 0, true)) {
		t.Fatal("focused same-context pane should shimmer")
	}
}

func TestContextStripsProdKeepsSkull(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "prod-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	view := m.View()
	if !strings.Contains(ansi.Strip(view), skull) {
		t.Fatal("prod pane lost its skull")
	}
	if colorBefore(view, "┃") != sgr(th.Danger) {
		t.Fatalf("prod frame is not red: %q", colorBefore(view, "┃"))
	}
	c := m.contextStrips()["prod-eu-1"]
	if c == "" || c == th.Danger || c == th.Accent {
		t.Fatalf("prod strip color %q clashes or is missing", c)
	}
	if !strings.Contains(view, streakCell(c, 4)) || !hasStreak(view) {
		t.Fatal("prod pane has no context strip")
	}
}

func TestContextStripsUseActiveTheme(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Theme = "nord"
	cfg.ContextThemes = []config.ContextTheme{
		{Context: "kind-dev", Theme: "nord"},
		{Context: "staging-eu-1", Theme: "hacker"},
	}
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	if th.Name != "hacker" {
		t.Fatalf("active theme %s", th.Name)
	}
	colors := m.contextStrips()
	hacker, _ := theme.Lookup("hacker")
	useTheme(hacker)
	want := stripColors(2)
	useTheme(hacker)
	m.syncTheme()
	if colors["kind-dev"] != want[0] || colors["staging-eu-1"] != want[1] {
		t.Fatalf("strips not from the active theme: got %v want %v", colors, want)
	}
}

func TestContextStripsDimInactive(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.UI.DimInactive = true
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.focusPane(0)
	m.syncTheme()
	c := m.contextStrips()["staging-eu-1"]
	top := topOf(m.View(), "staging-eu-1")
	if !strings.Contains(top, contextStreak(c, -1)) {
		t.Fatal("dimmed pane lost its strip color")
	}
}

func TestContextStripsCanBeDisabled(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.ContextStrips = false
	m := newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	if m.contextStrips() != nil {
		t.Fatal("strips still on when disabled")
	}
}

func TestContextStripsDefaultOn(t *testing.T) {
	c, w := config.Parse(nil)
	if len(w) != 0 || !c.UI.ContextStrips || !c.UI.ContextStripShimmer {
		t.Fatalf("default strips %v shimmer %v warnings %v", c.UI.ContextStrips, c.UI.ContextStripShimmer, w)
	}
	c, w = config.Parse([]byte("ui:\n  context_strips: false\n  context_strip_shimmer: false\n"))
	if len(w) != 0 || c.UI.ContextStrips || c.UI.ContextStripShimmer {
		t.Fatalf("explicit off: %v %v %v", c.UI.ContextStrips, c.UI.ContextStripShimmer, w)
	}
}

func TestBoxTopStripWidth(t *testing.T) {
	trueColor(t)
	c := lipgloss.Color("#39ff14")
	got := boxTopStrip(roundGlyphs, dimStyle, 40, "1 kind-dev · shop", "", c, -1)
	if ansi.StringWidth(got) != 42 {
		t.Fatalf("width %d for %q", ansi.StringWidth(got), ansi.Strip(got))
	}
	plain := ansi.Strip(got)
	if !strings.Contains(plain, "1 kind-dev · shop · ■■■■ ■■ ■ ─") || !strings.HasPrefix(plain, "╭ ") || !strings.HasSuffix(plain, "╮") {
		t.Fatalf("layout: %q", plain)
	}
	bright, mid, dark := streakShades(c)
	if !strings.Contains(got, streakCell(bright, 4)) || !strings.Contains(got, streakCell(mid, 2)) || !strings.Contains(got, streakCell(dark, 1)) {
		t.Fatal("streak shades missing")
	}
	if colorDist(mid, th.Bg) >= colorDist(bright, th.Bg) || colorDist(dark, th.Bg) >= colorDist(mid, th.Bg) {
		t.Fatalf("fade is not bright to dark: %s %s %s", bright, mid, dark)
	}
}

func hasStreak(s string) bool {
	return strings.Contains(ansi.Strip(s), "■■■■ ■■ ■")
}

func TestContextStripShimmerSweeps(t *testing.T) {
	trueColor(t)
	c := lipgloss.Color("#39ff14")
	rest := streakPalette(c, -1)
	for i := 0; i < streakCells; i++ {
		got := streakPalette(c, i)
		if got[i] == rest[i] {
			t.Fatalf("highlight %d did not brighten the cell", i)
		}
		if got[i] != streakHighlight(rest[i]) {
			t.Fatalf("highlight %d is not the brighter shade", i)
		}
		for j, col := range got {
			if j == i {
				continue
			}
			if col != rest[j] {
				t.Fatalf("cell %d changed while highlight was on %d", j, i)
			}
		}
	}
}

func streakPalette(base lipgloss.Color, hi int) []lipgloss.Color {
	bright, mid, dark := streakShades(base)
	cells := []lipgloss.Color{bright, bright, bright, bright, mid, mid, dark}
	if hi >= 0 && hi < len(cells) {
		cells[hi] = streakHighlight(cells[hi])
	}
	return cells
}

func TestContextStripShimmerUsesAnimTick(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	if m.streakHighlightAt() != -1 {
		t.Fatal("no highlight before the first tick")
	}
	for i := 1; i <= streakCells; i++ {
		m.shimmer = i
		if got := m.streakHighlightAt(); got != i-1 {
			t.Fatalf("tick %d: highlight at %d, want %d", i, got, i-1)
		}
	}
	m.shimmer = streakCells + 1
	if m.streakHighlightAt() != 0 {
		t.Fatal("did not loop back to the first cell")
	}
	if shimmerStep < 650*time.Millisecond || shimmerStep > 750*time.Millisecond {
		t.Fatalf("shimmer step %s, want about 700ms", shimmerStep)
	}
	m.cfg.UI.ContextStripShimmer = false
	if m.streakHighlightAt() != -1 {
		t.Fatal("shimmer off still highlights")
	}
	m.cfg.UI.ContextStripShimmer = true
	m.cfg.UI.Animations = false
	if m.streakHighlightAt() != -1 || m.animTickOn() {
		t.Fatal("animations off should stop the tick and the shimmer")
	}
}

func TestShimmerOnlyOnFocusedPane(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	m.shimmer = 1
	view := m.View()
	colors := m.contextStrips()
	focusCtx := m.paneCtx(m.focus)
	var other string
	for ctx := range colors {
		if ctx != focusCtx {
			other = ctx
			break
		}
	}
	if !strings.Contains(topOf(view, focusCtx), formatStreak(colors[focusCtx], 0, true)) {
		t.Fatalf("focused pane %s should shimmer:\n%s", focusCtx, ansi.Strip(topOf(view, focusCtx)))
	}
	if !strings.Contains(topOf(view, other), formatStreak(colors[other], -1, true)) || strings.Contains(topOf(view, other), formatStreak(colors[other], 0, true)) {
		t.Fatalf("unfocused pane %s should stay static:\n%s", other, ansi.Strip(topOf(view, other)))
	}
}

func TestContextNameUsesStripColor(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	view := m.View()
	for ctx, c := range m.contextStrips() {
		top := topOf(view, ctx)
		if !sameColor(colorBefore(top, ctx), sgr(c)) {
			t.Fatalf("context %s is not the streak color: got %q want %q\n%s", ctx, colorBefore(top, ctx), sgr(c), ansi.Strip(top))
		}
		if sameColor(colorBefore(top, " · "), sgr(c)) {
			t.Fatalf("separator on %s picked up the streak color\n%s", ctx, ansi.Strip(top))
		}
	}
}

func TestContextNameUnchangedWithoutStrips(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "kind-dev"
	m.syncTheme()
	top := topOf(m.View(), "kind-dev")
	if m.contextStrips() != nil {
		t.Fatal("strips on a single pane")
	}
	if !sameColor(colorBefore(top, "kind-dev"), sgr(th.Accent)) {
		t.Fatalf("single-pane title color %q", colorBefore(top, "kind-dev"))
	}

	cfg = testEnv(t)
	cfg.UI.ContextStrips = false
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	for _, ctx := range []string{"kind-dev", "staging-eu-1"} {
		top = topOf(m.View(), ctx)
		if !sameColor(colorBefore(top, ctx), sgr(th.Accent)) && !sameColor(colorBefore(top, ctx), sgr(th.Muted)) {
			t.Fatalf("%s color changed with strips off: %q", ctx, colorBefore(top, ctx))
		}
	}
}

func TestContextNameKeepsStripWhenDimmed(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.UI.DimInactive = true
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.focusPane(0)
	m.syncTheme()
	c := m.contextStrips()["staging-eu-1"]
	top := topOf(m.View(), "staging-eu-1")
	if !sameColor(colorBefore(top, "staging-eu-1"), sgr(c)) {
		t.Fatalf("dimmed context name lost its streak color: %q want %q\n%s", colorBefore(top, "staging-eu-1"), sgr(c), ansi.Strip(top))
	}
}

func TestContextNameProdKeepsSkullAndRedFrame(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "prod-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	view := m.View()
	if !strings.Contains(ansi.Strip(view), skull) {
		t.Fatal("prod pane lost its skull")
	}
	if colorBefore(view, "┃") != sgr(th.Danger) {
		t.Fatalf("prod frame is not red: %q", colorBefore(view, "┃"))
	}
	c := m.contextStrips()["prod-eu-1"]
	top := topOf(view, "prod-eu-1")
	if c == "" || !sameColor(colorBefore(top, "prod-eu-1"), sgr(c)) {
		t.Fatalf("prod context name is not the streak color: %q want %q\n%s", colorBefore(top, "prod-eu-1"), sgr(c), ansi.Strip(top))
	}
	if sameColor(colorBefore(top, "prod-eu-1"), sgr(th.Danger)) {
		t.Fatal("prod context name stayed red instead of the streak")
	}
}

func TestPaneTitleStripColorsOnlyContext(t *testing.T) {
	trueColor(t)
	c := lipgloss.Color("#39ff14")
	frame := dimStyle
	got := paneTitle{num: 3, config: "k2", ctx: "kind-k2", view: "all/pods", strip: c}.render(80, frame)
	if ansi.Strip(got) != "3 k2:kind-k2 · all/pods" {
		t.Fatalf("plain title: %q", ansi.Strip(got))
	}
	if !strings.Contains(got, lipgloss.NewStyle().Foreground(c).Bold(true).Render("kind-k2")) {
		t.Fatalf("context not in streak color:\n%q", got)
	}
	if strings.Contains(got, lipgloss.NewStyle().Foreground(c).Bold(true).Render("k2:")) || strings.Contains(got, lipgloss.NewStyle().Foreground(c).Render("k2:")) {
		t.Fatal("kubeconfig prefix used the streak color")
	}
	if strings.Contains(got, lipgloss.NewStyle().Foreground(c).Bold(true).Render("3 ")) || strings.Contains(got, lipgloss.NewStyle().Foreground(c).Bold(true).Render("all/pods")) {
		t.Fatal("number or view used the streak color")
	}
	plain := paneTitle{num: 3, ctx: "kind-k2", view: "home", hot: true}.render(80, errStyle)
	if !strings.Contains(plain, lipgloss.NewStyle().Foreground(th.Danger).Bold(true).Render("kind-k2")) {
		t.Fatal("prod title without streaks should stay red")
	}
}

func TestStripPaletteOnEveryTheme(t *testing.T) {
	trueColor(t)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	white, black := lipgloss.Color("#ffffff"), lipgloss.Color("#000000")
	for _, name := range theme.Names() {
		p, ok := theme.Lookup(name)
		if !ok {
			t.Fatalf("missing theme %s", name)
		}
		useTheme(p)
		pal := stripColors(6)
		if len(pal) != 6 {
			t.Fatalf("%s: got %d colors", name, len(pal))
		}
		for i, c := range pal {
			if colorDist(c, white) < 0.28 {
				t.Errorf("%s[%d] %s is too close to white", name, i, c)
			}
			if colorDist(c, black) < 0.25 {
				t.Errorf("%s[%d] %s is too close to black", name, i, c)
			}
			if colorDist(c, p.Text) < 0.20 {
				t.Errorf("%s[%d] %s is too close to fg %s", name, i, c, p.Text)
			}
			if colorDist(c, p.Bg) < 0.25 {
				t.Errorf("%s[%d] %s is too close to bg %s", name, i, c, p.Bg)
			}
			if !stripReadable(c, p.Bg) {
				t.Errorf("%s[%d] %s has poor contrast on %s", name, i, c, p.Bg)
			}
			hi := streakHighlight(c)
			if colorDist(c, hi) < 0.16 {
				t.Errorf("%s[%d] %s shimmer %s is not distinct", name, i, c, hi)
			}
			for j := 0; j < i; j++ {
				if pal[j] == c || colorDist(c, pal[j]) < 0.16 {
					t.Errorf("%s[%d] %s collides with %s[%d] %s", name, i, c, name, j, pal[j])
				}
			}
		}
	}
}

func headerContextLine(strip, ctx string) string {
	for _, line := range strings.Split(strip, "\n") {
		plain := ansi.Strip(line)
		if strings.Contains(plain, healthMark) && strings.Contains(plain, ctx) {
			return line
		}
	}
	return ""
}

func TestHeaderContextUsesFocusedStreak(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1", "rke2-lab"})
	m.syncTheme()
	colors := m.contextStrips()
	if len(colors) < 3 {
		t.Fatalf("want streak colors, got %v", colors)
	}
	for _, i := range []int{0, 1, 2} {
		m.focusPane(i)
		m.syncTheme()
		ctx := m.context
		want := colors[ctx]
		if want == "" {
			t.Fatalf("no streak for %s", ctx)
		}
		strip := m.sideStrip(m.width, m.stripH())
		line := headerContextLine(strip, ctx)
		if line == "" {
			t.Fatalf("bottom header missing %s:\n%s", ctx, ansi.Strip(strip))
		}
		if !sameColor(colorBefore(line, ctx), sgr(want)) {
			t.Fatalf("header %s color %q want streak %q\n%s", ctx, colorBefore(line, ctx), sgr(want), line)
		}
		title := m.title(m.focus).render(80, lipgloss.NewStyle())
		if !sameColor(colorBefore(title, ctx), sgr(want)) {
			t.Fatalf("pane title %s color %q want streak %q", ctx, colorBefore(title, ctx), sgr(want))
		}
		dot := m.contextHealthDot()
		if !strings.Contains(line, dot) {
			t.Fatalf("health mark lost its own color:\n%s", line)
		}
	}
}

func TestHeaderContextUnchangedWithoutStrips(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "kind-dev"
	m.syncTheme()
	if m.contextStrips() != nil {
		t.Fatal("single pane should not have strips")
	}
	_, style := m.ctxLabel()
	if style.GetForeground() != titleStyle.GetForeground() {
		t.Fatalf("single-pane header context %v want %v", style.GetForeground(), titleStyle.GetForeground())
	}

	cfg = testEnv(t)
	cfg.UI.ContextStrips = false
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	if m.contextStrips() != nil {
		t.Fatal("strips still on when disabled")
	}
	_, style = m.ctxLabel()
	if style.GetForeground() != titleStyle.GetForeground() {
		t.Fatalf("disabled strips changed header context %v want %v", style.GetForeground(), titleStyle.GetForeground())
	}
}

func TestHeaderContextProdKeepsWarning(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "prod-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	if m.contextStrips()["prod-eu-1"] == "" {
		t.Fatal("expected a streak on the prod split")
	}
	ctx, style := m.ctxLabel()
	if !strings.Contains(ctx, skull) || !strings.Contains(ctx, "prod-eu-1") {
		t.Fatalf("prod header label %q", ctx)
	}
	if style.GetForeground() != errStyle.GetForeground() {
		t.Fatalf("prod header context %v want warning %v", style.GetForeground(), errStyle.GetForeground())
	}
}

func TestHeaderContextReadableOnLightThemes(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1", "kind-k2"})
	for _, name := range theme.Names() {
		pal, ok := theme.Lookup(name)
		if !ok {
			t.Fatalf("theme %s", name)
		}
		useTheme(pal)
		m.syncTheme()
		c := m.paneStrip(m.focus)
		if c == "" {
			t.Fatalf("%s: no streak for focused context", name)
		}
		_, style := m.ctxLabel()
		if style.GetForeground() != c {
			t.Fatalf("%s: header context %v want streak %v", name, style.GetForeground(), c)
		}
		if pal.Light && theme.Contrast(c, pal.Bg) < 2.2 {
			t.Fatalf("%s: header streak %s contrast %.2f on %s", name, c, theme.Contrast(c, pal.Bg), pal.Bg)
		}
	}
}
