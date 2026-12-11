package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"

	"k2/internal/config"
	"k2/internal/theme"
)

func sidebarPlain(m model, w, h int) []string {
	return strings.Split(ansi.Strip(m.sidebarBody(w, h)), "\n")
}

func TestSidebarDefaultLogoAndTagline(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	lines := sidebarPlain(m, 26, 60)
	if lines[0] != wordmark[0] || lines[1] != wordmark[1] || lines[2] != "kubectl, elevated" || lines[3] != "" || strings.HasPrefix(lines[0], " ") {
		t.Fatalf("head:\n%s", strings.Join(lines[:4], "\n"))
	}
}

func TestSidebarPicksWordmark(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.Logo = "wordmark"
	lines := sidebarPlain(newTestModel(t, cfg, nil), 26, 60)
	if lines[0] != wordmark[0] || lines[1] != wordmark[1] || lines[2] != tagline {
		t.Fatalf("wordmark:\n%s", strings.Join(lines[:4], "\n"))
	}
}

func TestTaglineWraps(t *testing.T) {
	got := taglineRows(tagline, 12)
	if len(got) != 2 || strings.Join(got, " ") != tagline {
		t.Fatalf("%q", got)
	}
	for _, r := range got {
		if ansi.StringWidth(r) > 12 {
			t.Fatalf("too wide: %q", r)
		}
	}
	cfg := testEnv(t)
	cfg.UI.Logo = "wordmark"
	lines := sidebarPlain(newTestModel(t, cfg, nil), 12, 60)
	if !strings.HasPrefix(lines[0], wordmark[0]) || !strings.Contains(strings.Join(lines[:4], "\n"), "kubectl,") {
		t.Fatalf("narrow tagline:\n%s", strings.Join(lines[:5], "\n"))
	}
}

func TestSidebarDegrades(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.Logo = "wordmark"
	m := newTestModel(t, cfg, nil)
	h := 8
	for !strings.Contains(ansi.Strip(m.sidebarBody(26, h)), "Kustomize") {
		h++
	}
	short := ansi.Strip(m.sidebarBody(26, h))
	if strings.Contains(short, "▟") || !strings.Contains(short, "Kustomize") {
		t.Fatalf("short:\n%s", short)
	}
	if tall := ansi.Strip(m.sidebarBody(26, 40)); !strings.HasPrefix(tall, wordmark[0]+"\n") || strings.Contains(tall, "▟") {
		t.Fatalf("tall lost the wordmark:\n%s", tall)
	}
}

func TestBrandIsLeftAligned(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer useTheme(theme.Nord())
	for _, name := range []string{"nord", "matrix", "solarized-light"} {
		pal, _ := theme.Lookup(name)
		useTheme(pal)
		if want := lipgloss.NewStyle().Foreground(pal.OK).Bold(true).Render("k2"); logoTitle("green").Render("k2") != want {
			t.Fatalf("%s: k2 is not the OK green", name)
		}
		for _, inner := range []int{12, 22, 23} {
			cfg := config.Default().UI
			cfg.Logo = "wordmark"
			rows := brandRows(cfg, inner, true)
			plain := make([]string, len(rows))
			for i, r := range rows {
				plain[i] = ansi.Strip(r)
				if w := ansi.StringWidth(plain[i]); w > inner || strings.HasPrefix(plain[i], " ") {
					t.Fatalf("%s %d: %q", name, inner, plain[i])
				}
			}
			if plain[0] != wordmark[0] || plain[1] != wordmark[1] || strings.HasPrefix(plain[0], " ") {
				t.Fatalf("%s: %q %q", name, plain[0], plain[1])
			}
			if strings.Join(plain[2:], " ") != tagline {
				t.Fatalf("%s: tagline %q", name, plain[2:])
			}
		}
	}
}

func TestLogoTitleAccent(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	cfg := config.Default().UI
	cfg.Logo = "wordmark"
	cfg.LogoTitleColor = "accent"
	rows := brandRows(cfg, 26, true)
	want := lipgloss.NewStyle().Foreground(th.Accent).Bold(true).Render(wordmark[0])
	if rows[0] != want {
		t.Fatalf("wordmark not in the accent: %q", rows[0])
	}
}

func TestSmallBrandWhenShort(t *testing.T) {
	rows := brandRows(config.Default().UI, 22, false)
	if ansi.Strip(rows[0]) != "k2" || strings.HasPrefix(ansi.Strip(rows[0]), " ") || ansi.Strip(rows[1]) != tagline {
		t.Fatalf("%q", rows)
	}
}

func TestLogoFallbackCountsBlankRow(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.Logo = "wordmark"
	m := newTestModel(t, cfg, nil)
	h := 8
	for !strings.Contains(ansi.Strip(m.sidebarBody(26, h)), wordmark[0]) {
		h++
		if h > 40 {
			t.Fatal("wordmark never fit")
		}
	}
	tall := ansi.Strip(m.sidebarBody(26, h))
	short := ansi.Strip(m.sidebarBody(26, h-1))
	for _, out := range []string{tall, short} {
		for _, want := range []string{"Kubeconfig", "Kustomize", "Forwards"} {
			if !strings.Contains(out, want) {
				t.Fatalf("lost %q:\n%s", want, out)
			}
		}
	}
	if strings.Contains(short, wordmark[0]) || !strings.Contains(short, "k2") {
		t.Fatalf("short should fall back to k2:\n%s", short)
	}
}

func mountainModel(t *testing.T, pos string) model {
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.UI.Logo = "mountain"
	m.cfg.UI.SidebarPosition = pos
	return m
}

func TestMountainShape(t *testing.T) {
	if len(mountain) != 5 || len(mountainMask) != len(mountain) {
		t.Fatalf("%d rows, %d masks", len(mountain), len(mountainMask))
	}
	w := mountainWidth()
	if w != 13 {
		t.Fatalf("width %d", w)
	}
	for i, row := range mountain {
		r, mk := []rune(row), []rune(mountainMask[i])
		if ansi.StringWidth(row) != w || len(r) != w || len(mk) != w {
			t.Fatalf("row %d: %q / %q", i, row, mountainMask[i])
		}
		for j, g := range r {
			if (g == ' ') != (mk[j] == ' ') {
				t.Fatalf("row %d col %d: glyph %q mask %q", i, j, g, mk[j])
			}
		}
	}
	dots := mountainDots()
	if len(dots) < 20 {
		t.Fatalf("too few pixels: %d", len(dots))
	}
	for i := 1; i < len(dots); i++ {
		a, b := dots[i-1], dots[i]
		ay, by := a.row*2+a.dy, b.row*2+b.dy
		if ay < by || (ay == by && (a.col*2+a.dx) > (b.col*2+b.dx)) {
			t.Fatalf("sweep order %v then %v", a, b)
		}
	}
}

func TestMountainColors(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer useTheme(theme.Nord())
	for _, name := range []string{"nord", "monokai", "solarized-light"} {
		pal, _ := theme.Lookup(name)
		useTheme(pal)
		open := func(st lipgloss.Style) string {
			s := st.Render("x")
			return s[:strings.Index(s, "x")]
		}
		snow, body, base := open(lipgloss.NewStyle().Foreground(th.Bright)), open(lipgloss.NewStyle().Foreground(th.Accent)), open(dimStyle)
		for i := range mountain {
			line := paintMountain(i, 0)
			for c, o := range map[rune]string{'S': snow, 'A': body, 'B': base} {
				if strings.ContainsRune(mountainMask[i], c) != strings.Contains(line, o) {
					t.Fatalf("%s row %d: color %c in %q", name, i, c, line)
				}
			}
		}
	}
}

func TestMountainSidebarIsLeftAligned(t *testing.T) {
	for _, w := range []int{26, 20, 16, 13} {
		lines := sidebarPlain(mountainModel(t, "left"), w, 60)
		for i, row := range mountain {
			if lines[i] != strings.TrimRight(row, " ") {
				t.Fatalf("%d row %d: %q", w, i, lines[i])
			}
		}
		n := len(mountain)
		if lines[n] != "k2" || !strings.HasPrefix(lines[n+1], "kubectl,") {
			t.Fatalf("%d head:\n%s", w, strings.Join(lines[:n+3], "\n"))
		}
	}
}

func TestMountainFallsBack(t *testing.T) {
	m := mountainModel(t, "left")
	h := 8
	for !strings.Contains(ansi.Strip(m.sidebarBody(26, h)), strings.TrimRight(mountain[len(mountain)-1], " ")) {
		h++
		if h > 60 {
			t.Fatal("mountain never fit")
		}
	}
	short := ansi.Strip(m.sidebarBody(26, h-1))
	if strings.Contains(short, strings.TrimRight(mountain[len(mountain)-1], " ")) || !strings.Contains(short, wordmark[0]) {
		t.Fatalf("short should show the wordmark:\n%s", short)
	}
}

func TestMountainRightIsFlush(t *testing.T) {
	for _, w := range []int{26, 20, 16} {
		lines := sidebarPlain(mountainModel(t, "right"), w, 60)
		for i, row := range mountain {
			if want := strings.Repeat(" ", w-len([]rune(row))) + row; lines[i] != want {
				t.Fatalf("%d row %d: %q want %q", w, i, lines[i], want)
			}
		}
		n := len(mountain)
		if !strings.HasSuffix(lines[n], " k2") || ansi.StringWidth(lines[n]) != w || ansi.StringWidth(lines[n+1]) != w {
			t.Fatalf("%d: %q %q", w, lines[n], lines[n+1])
		}
	}
}

func TestMountainStrip(t *testing.T) {
	room := len(mountain) + 2
	for _, pos := range []string{"top", "bottom"} {
		m := mountainModel(t, pos)
		lines := strings.Split(ansi.Strip(m.stripBody(130, room)), "\n")
		for i, row := range mountain {
			if !strings.HasPrefix(lines[i], strings.TrimRight(row, " ")) {
				t.Fatalf("%s:\n%s", pos, strings.Join(lines, "\n"))
			}
		}
		if !strings.HasPrefix(lines[len(mountain)], "k2") || !strings.HasPrefix(lines[len(mountain)+1], tagline) {
			t.Fatalf("%s:\n%s", pos, strings.Join(lines, "\n"))
		}
		short := strings.Split(ansi.Strip(m.stripBody(130, 4)), "\n")
		if !strings.HasPrefix(short[0], wordmark[0]) || !strings.HasPrefix(short[2], tagline) {
			t.Fatalf("%s four rows:\n%s", pos, strings.Join(short, "\n"))
		}
		artOnly := strings.Split(ansi.Strip(m.stripBody(130, len(mountain))), "\n")
		if !strings.HasPrefix(artOnly[0], strings.TrimRight(mountain[0], " ")) || strings.HasPrefix(artOnly[0], wordmark[0]) {
			t.Fatalf("%s mountain-only:\n%s", pos, strings.Join(artOnly, "\n"))
		}
	}
}

func TestDefaultIsWordmark(t *testing.T) {
	if config.Default().UI.Logo != "wordmark" {
		t.Fatalf("default %q", config.Default().UI.Logo)
	}
	if out := ansi.Strip(newTestModel(t, testEnv(t), nil).sidebarBody(26, 60)); strings.Contains(out, "▟") {
		t.Fatalf("default should draw the wordmark:\n%s", out)
	}
}

func TestSweepLightsInOrder(t *testing.T) {
	n := len(mountainDots())
	if sweepLit(0, 0, n) || sweepLit(-1, 3, n) {
		t.Fatal("frame 0 should be still")
	}
	if !sweepLit(1, 0, n) || sweepLit(1, 1, n) {
		t.Fatal("frame 1 should light only the first pixel")
	}
	for i := 0; i < n; i++ {
		if !sweepLit(n, i, n) {
			t.Fatalf("end of climb missed %d", i)
		}
	}
	if !sweepLit(n+1, 0, n) || !sweepLit(n+sweepHold, n-1, n) {
		t.Fatal("hold should keep every pixel lit")
	}
	if sweepLit(n+sweepHold+1, 1, n) {
		t.Fatal("after the pause the sweep should restart")
	}
}

func TestTwinkleLevelIsDeterministic(t *testing.T) {
	if twinkleLevel(0, 0) != 0 || twinkleLevel(-3, 4) != 0 {
		t.Fatal("frame 0 should be still")
	}
	var seen [3]int
	maxOn := 0
	for frame := 1; frame <= twinklePeriod*2; frame++ {
		on := 0
		for i := 0; i < wordmarkPixels(); i++ {
			lv := twinkleLevel(frame, i)
			if lv != twinkleLevel(frame, i) || lv < 0 || lv > 2 {
				t.Fatalf("frame %d idx %d: %d", frame, i, lv)
			}
			seen[lv]++
			if lv > 0 {
				on++
			}
		}
		if on < 2 || on > 4 {
			t.Fatalf("frame %d lights %d pixels", frame, on)
		}
		if on > maxOn {
			maxOn = on
		}
	}
	if seen[0] == 0 || seen[1] == 0 || seen[2] == 0 {
		t.Fatalf("levels %v", seen)
	}
	if maxOn < 2 {
		t.Fatalf("never more than one pixel at a time")
	}
}

func TestTwinkleFrameZeroMatchesStatic(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	style := logoTitle("green")
	base, bright := logoBase("green"), th.Bright
	still := paintWordmark(style, base, bright, 0)
	want := []string{style.Render(wordmark[0]), style.Render(wordmark[1])}
	if still[0] != want[0] || still[1] != want[1] {
		t.Fatalf("frame 0:\n%q\n%q", still, want)
	}
}

func TestTwinkleUsesBright(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer useTheme(theme.MatrixReloaded())
	useTheme(theme.MatrixReloaded())
	style := logoTitle("green")
	base, bright := logoBase("green"), th.Bright
	open := func(c lipgloss.Color) string {
		s := lipgloss.NewStyle().Foreground(c).Bold(true).Render("x")
		return s[:strings.Index(s, "x")]
	}
	baseOpen, brightOpen := open(base), open(bright)
	midOpen := open(mixHex(base, bright, 1, 2))
	if baseOpen == brightOpen {
		t.Fatal("base and bright are the same")
	}
	foundBright, foundMid := false, false
	for frame := 1; frame <= twinklePeriod; frame++ {
		rows := paintWordmark(style, base, bright, frame)
		joined := strings.Join(rows, "\n")
		plain := []string{ansi.Strip(rows[0]), ansi.Strip(rows[1])}
		if ansi.StringWidth(plain[0]) != ansi.StringWidth(wordmark[0]) || ansi.StringWidth(plain[1]) != ansi.StringWidth(wordmark[1]) {
			t.Fatalf("frame %d width:\n%q", frame, plain)
		}
		if strings.Contains(joined, brightOpen) {
			foundBright = true
		}
		if strings.Contains(joined, midOpen) {
			foundMid = true
		}
	}
	if !foundBright || !foundMid {
		t.Fatalf("bright %v mid %v", foundBright, foundMid)
	}
}

func TestDefaultWordmarkTwinkles(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	m := newTestModel(t, testEnv(t), nil)
	if m.cfg.UI.Logo != "wordmark" || !m.twinkleOn() {
		t.Fatalf("defaults logo %q twinkle %v", m.cfg.UI.Logo, m.twinkleOn())
	}
	still := m.sidebarBody(26, 60)
	m.twinkle = 7
	lit := m.sidebarBody(26, 60)
	if still == lit {
		t.Fatal("default wordmark stayed static")
	}
	s0, l0 := strings.Split(ansi.Strip(still), "\n")[0], strings.Split(ansi.Strip(lit), "\n")[0]
	if ansi.StringWidth(s0) != ansi.StringWidth(l0) {
		t.Fatalf("width %q vs %q", s0, l0)
	}
}
func TestTwinkleOffKeepsWordmark(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	cfg := testEnv(t)
	cfg.UI.Logo = "wordmark"
	m := newTestModel(t, cfg, nil)
	m.twinkle = 7
	m.cfg.UI.LogoTwinkle = false
	if m.logoFrame() != 0 {
		t.Fatalf("disabled frame %d", m.logoFrame())
	}
	off := sidebarPlain(m, 26, 60)
	if off[0] != wordmark[0] || off[1] != wordmark[1] {
		t.Fatalf("disabled:\n%s", strings.Join(off[:3], "\n"))
	}
	m.cfg.UI.LogoTwinkle = true
	m.cfg.UI.Animations = false
	if m.logoFrame() != 0 {
		t.Fatal("animations off still twinkles")
	}
}

func TestMountainSweepBrightens(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	defer lipgloss.SetColorProfile(termenv.Ascii)
	defer useTheme(theme.Nord())
	useTheme(theme.Nord())
	plain := paintMountain(len(mountain)-1, 0)
	mid := sweepColor(th.Accent, th.Bright)
	midOpen := lipgloss.NewStyle().Foreground(mid).Render("x")
	midOpen = midOpen[:strings.Index(midOpen, "x")]
	found := false
	n := len(mountainDots())
	for frame := 1; frame <= n+sweepHold; frame++ {
		line := paintMountain(len(mountain)-1, frame)
		if ansi.StringWidth(ansi.Strip(line)) != mountainWidth() {
			t.Fatalf("frame %d width %q", frame, ansi.Strip(line))
		}
		if line != plain && strings.Contains(line, midOpen) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("mountain sweep never brightened the body")
	}
}

func TestMountainTwinkleOffIsStatic(t *testing.T) {
	m := mountainModel(t, "left")
	m.twinkle = 40
	m.cfg.UI.LogoTwinkle = false
	if m.logoFrame() != 0 {
		t.Fatalf("disabled frame %d", m.logoFrame())
	}
	got := sidebarPlain(m, 26, 60)
	for i, row := range mountain {
		if got[i] != strings.TrimRight(row, " ") {
			t.Fatalf("static row %d: %q", i, got[i])
		}
	}
}

func TestTwinkleKeepsReadOnlyBadge(t *testing.T) {
	cfg := config.Default().UI
	rows := brandRowsLocked(cfg, 40, true, true, 9)
	plain := strings.Join(mapStrip(rows), "\n")
	if !strings.Contains(plain, lockIcon) || !strings.Contains(plain, "READ-ONLY") {
		t.Fatalf("twinkle lost the badge:\n%s", plain)
	}
}

func TestTwinkleTickAdvances(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	if !m.twinkleOn() {
		t.Fatal("twinkle should be on by default")
	}
	if cmd := m.twinkleStart(); cmd == nil {
		t.Fatal("start")
	}
	seq := m.twinkleSeq
	if m.twinkleStep(twinkleMsg{seq - 1}) != nil {
		t.Fatal("stale seq")
	}
	if m.twinkle != 0 {
		t.Fatalf("stale advanced to %d", m.twinkle)
	}
	if m.twinkleStep(twinkleMsg{seq}) == nil || m.twinkle != 1 {
		t.Fatalf("step %d", m.twinkle)
	}
	m.zoom = true
	if m.twinkleStep(twinkleMsg{seq}) != nil || m.logoFrame() != 0 {
		t.Fatal("zoom should stop the tick")
	}
	m.zoom = false
	m.cfg.UI.LogoTwinkle = false
	if m.logoFrame() != 0 {
		t.Fatal("logo_twinkle false should not twinkle the logo")
	}
	if m.twinkleStart() == nil {
		t.Fatal("strip shimmer should still run the animation tick")
	}
	m.cfg.UI.ContextStripShimmer = false
	m.twinkleAt = time.Time{}
	if m.twinkleStart() != nil {
		t.Fatal("no tick when logo twinkle and strip shimmer are off")
	}
}

func TestDefaultLogoShot(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	m := homeShotModel(t, 140, 52)
	if m.cfg.UI.Logo != "wordmark" || !m.twinkleOn() {
		t.Fatalf("defaults logo %q twinkle %v", m.cfg.UI.Logo, m.twinkleOn())
	}
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, wordmark[0]) || !strings.Contains(plain, wordmark[1]) {
		t.Fatalf("default logo missing:\n%s", plain)
	}
	m.twinkle = 7
	writeKindShot(t, "k2-logo-default.ansi", m)
	for _, step := range []struct {
		frame int
		name  string
	}{
		{0, "k2-logo-twinkle-0.ansi"},
		{1, "k2-logo-twinkle-1.ansi"},
		{4, "k2-logo-twinkle-4.ansi"},
		{7, "k2-logo-twinkle-7.ansi"},
		{10, "k2-logo-twinkle-10.ansi"},
		{13, "k2-logo-twinkle-13.ansi"},
	} {
		m.twinkle = step.frame
		writeKindShot(t, step.name, m)
	}
}

func logoPixelColor(strip string) string {
	for _, line := range strings.Split(strip, "\n") {
		plain := ansi.Strip(line)
		if strings.Contains(plain, "█") {
			return colorBefore(line, "█")
		}
	}
	return ""
}

func TestLogoContextUsesFocusedStreak(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	cfg.UI.SidebarPosition = "bottom"
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1", "kind-k2"})
	m.syncTheme()
	colors := m.contextStrips()
	if len(colors) < 3 {
		t.Fatalf("want streak colors, got %v", colors)
	}
	for _, i := range []int{0, 1, 2} {
		m.focusPane(i)
		m.syncTheme()
		want := m.paneStrip(m.focus)
		if want == "" {
			t.Fatalf("no streak for %s", m.context)
		}
		if colors[m.context] != want {
			t.Fatalf("focused streak %s differs from map %s", want, colors[m.context])
		}
		strip := m.sideStrip(m.width, m.stripH())
		got := logoPixelColor(strip)
		if !sameColor(got, sgr(want)) {
			t.Fatalf("logo for %s is %q want streak %q\n%s", m.context, got, sgr(want), ansi.Strip(strip))
		}
	}
}

func TestLogoContextFallsBackToAccent(t *testing.T) {
	trueColor(t)

	cfg := testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "kind-dev"
	m.syncTheme()
	accent := sgr(logoBase("accent"))
	if m.contextStrips() != nil {
		t.Fatal("single pane should not have strips")
	}
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), accent) {
		t.Fatalf("single pane logo %q want accent %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), accent)
	}

	cfg = testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	cfg.UI.ContextStrips = false
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	if m.contextStrips() != nil {
		t.Fatal("strips still on when disabled")
	}
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), accent) {
		t.Fatalf("disabled strips logo %q want accent %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), accent)
	}

	cfg = testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	cfg.Prod = []string{"prod-eu-1"}
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "prod-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	if m.paneStrip(m.focus) == "" {
		t.Fatal("prod split should still have a streak")
	}
	red := sgr(th.Danger)
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), red) {
		t.Fatalf("prod logo with streaks %q want red %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), red)
	}
	m.focusPane(0)
	m.syncTheme()
	if want := m.paneStrip(m.focus); want == "" || !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), sgr(want)) {
		t.Fatalf("normal pane logo %q want streak %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), sgr(want))
	}

	cfg = testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	cfg.Prod = []string{"prod-eu-1"}
	m = newTestModel(t, cfg, nil)
	m.context = "prod-eu-1"
	m.syncTheme()
	if !m.dangerous() {
		t.Fatal("prod context not detected")
	}
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), accent) {
		t.Fatalf("single pane prod logo %q want accent %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), accent)
	}

	cfg = testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	cfg.UI.ContextStrips = false
	cfg.Prod = []string{"prod-eu-1"}
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "prod-eu-1"})
	m.focusPane(1)
	m.syncTheme()
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), accent) {
		t.Fatalf("prod logo without strips %q want accent %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), accent)
	}

	cfg = testEnv(t)
	cfg.UI.LogoTitleColor = "context"
	m = newTestModel(t, cfg, nil)
	m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
	m.syncTheme()
	if m.gone == nil {
		m.gone = map[string]string{}
	}
	m.gone[infoKey(m.kubeconfig, m.context)] = "unreachable"
	if m.goneReason() == "" {
		t.Fatal("expected unreachable")
	}
	if !sameColor(logoPixelColor(m.sideStrip(m.width, m.stripH())), sgr(th.Danger)) {
		t.Fatalf("unreachable logo with streaks %q want red %q", logoPixelColor(m.sideStrip(m.width, m.stripH())), sgr(th.Danger))
	}
}

func TestLogoGreenAndAccentIgnoreStreak(t *testing.T) {
	trueColor(t)
	for _, color := range []string{"green", "accent"} {
		cfg := testEnv(t)
		cfg.UI.LogoTitleColor = color
		m := newTestModel(t, cfg, nil)
		t.Cleanup(func() { useTheme(theme.Nord()) })
		m = splitPanes(t, m, []string{"kind-dev", "staging-eu-1"})
		m.syncTheme()
		want := sgr(logoBase(color))
		got := logoPixelColor(m.sideStrip(m.width, m.stripH()))
		if !sameColor(got, want) {
			t.Fatalf("%s logo %q want %q", color, got, want)
		}
	}
}
