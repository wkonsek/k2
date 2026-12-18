package ui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"k2/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const tagline = "kubectl, elevated"

const (
	sweepHold     = 10
	sweepTick     = 250 * time.Millisecond
	twinklePeriod = 13
	twinkleStride = 5
	twinkleStep   = 3 * time.Second
	shimmerStep   = 700 * time.Millisecond
)

type twinkleMsg struct{ seq int }

func (m model) twinkleEvery() time.Duration {
	if m.cfg.UI.Logo == "mountain" {
		return sweepTick
	}
	return twinkleStep
}

func twinkleTick(seq int, d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return twinkleMsg{seq} })
}

func (m model) twinkleOn() bool {
	return m.cfg.UI.Animations && m.cfg.UI.LogoTwinkle && !m.zoom
}

func (m model) animTickOn() bool {
	return m.cfg.UI.Animations && !m.zoom && (m.cfg.UI.LogoTwinkle || m.streakShimmerOn())
}

func (m model) logoFrame() int {
	if !m.twinkleOn() {
		return 0
	}
	return m.twinkle
}

func (m *model) twinkleStep(msg twinkleMsg) tea.Cmd {
	if msg.seq != m.twinkleSeq {
		return nil
	}
	if !m.animTickOn() {
		m.twinkleAt = time.Time{}
		return nil
	}
	m.twinkle++
	m.twinkleAt = now()
	return twinkleTick(m.twinkleSeq, m.twinkleEvery())
}

func (m *model) twinkleStart() tea.Cmd {
	if now().Sub(m.twinkleAt) < m.twinkleEvery() || !m.animTickOn() {
		return nil
	}
	m.twinkleSeq++
	m.twinkleAt = now()
	return twinkleTick(m.twinkleSeq, m.twinkleEvery())
}

func shimmerTick(seq int, d time.Duration) tea.Cmd {
	return tea.Tick(d, func(time.Time) tea.Msg { return shimmerMsg{seq} })
}

type shimmerMsg struct{ seq int }

func (m *model) shimmerStep(msg shimmerMsg) tea.Cmd {
	if msg.seq != m.shimmerSeq {
		return nil
	}
	if !m.shimmerOn() {
		m.shimmerAt = time.Time{}
		return nil
	}
	m.shimmer++
	m.shimmerAt = now()
	return shimmerTick(m.shimmerSeq, shimmerStep)
}

func (m *model) shimmerStart() tea.Cmd {
	if now().Sub(m.shimmerAt) < shimmerStep || !m.shimmerOn() {
		return nil
	}
	m.shimmerSeq++
	m.shimmerAt = now()
	return shimmerTick(m.shimmerSeq, shimmerStep)
}

func parseHex(s string) (r, g, b int, ok bool) {
	s = strings.TrimPrefix(strings.ToLower(s), "#")
	if len(s) != 6 {
		return 0, 0, 0, false
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, false
	}
	return int(v >> 16), int((v >> 8) & 0xff), int(v & 0xff), true
}

func mixHex(a, b lipgloss.Color, num, den int) lipgloss.Color {
	ar, ag, ab, ok1 := parseHex(string(a))
	br, bg, bb, ok2 := parseHex(string(b))
	if !ok1 || !ok2 || den == 0 {
		if den != 0 && num*2 >= den {
			return b
		}
		return a
	}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", ar+(br-ar)*num/den, ag+(bg-ag)*num/den, ab+(bb-ab)*num/den))
}

func twinkleLevel(frame, idx int) int {
	if frame <= 0 {
		return 0
	}
	phase := (frame + idx*twinkleStride) % twinklePeriod
	switch phase {
	case 0, 2:
		return 1
	case 1:
		return 2
	default:
		return 0
	}
}

func twinkleAny(frame, n int) bool {
	if frame <= 0 || n < 1 {
		return false
	}
	for i := 0; i < n; i++ {
		if twinkleLevel(frame, i) > 0 {
			return true
		}
	}
	return false
}

func twinkleColor(base, bright lipgloss.Color, level int) lipgloss.Color {
	switch level {
	case 1:
		return mixHex(base, bright, 1, 2)
	case 2:
		return bright
	default:
		return base
	}
}

func glyphHalves(ch rune) (top, bot bool) {
	return ch == '█' || ch == '▀', ch == '█' || ch == '▄'
}

func paintCell(ch rune, topLv, botLv int, base, bright lipgloss.Color, style lipgloss.Style) string {
	topOn, botOn := glyphHalves(ch)
	if !topOn && !botOn {
		return " "
	}
	topC, botC := twinkleColor(base, bright, topLv), twinkleColor(base, bright, botLv)
	switch {
	case topOn && botOn && topC == botC:
		return style.Foreground(topC).Render("█")
	case topOn && botOn:
		return style.Foreground(topC).Background(botC).Render("▀")
	case topOn:
		return style.Foreground(topC).Render("▀")
	default:
		return style.Foreground(botC).Render("▄")
	}
}

func sweepLit(frame, idx, n int) bool {
	if frame <= 0 || n < 1 {
		return false
	}
	pos := (frame - 1) % (n + sweepHold)
	if pos >= n {
		return true
	}
	return idx <= pos
}

func sweepColor(base, bright lipgloss.Color) lipgloss.Color {
	if base == bright {
		return mixHex(base, lipgloss.Color("#ffffff"), 1, 3)
	}
	return mixHex(base, bright, 2, 5)
}

func glyphQuads(ch rune) (tl, tr, bl, br bool) {
	switch ch {
	case '█':
		return true, true, true, true
	case '▀':
		return true, true, false, false
	case '▄':
		return false, false, true, true
	case '▟':
		return false, true, true, true
	case '▙':
		return true, false, true, true
	case '▛':
		return true, true, true, false
	case '▜':
		return true, true, false, true
	case '▌':
		return true, false, true, false
	case '▐':
		return false, true, false, true
	case '▘':
		return true, false, false, false
	case '▝':
		return false, true, false, false
	case '▖':
		return false, false, true, false
	case '▗':
		return false, false, false, true
	case '▚':
		return true, false, false, true
	case '▞':
		return false, true, true, false
	}
	return false, false, false, false
}

func quadGlyph(on [2][2]bool) rune {
	tl, tr, bl, br := on[0][0], on[0][1], on[1][0], on[1][1]
	switch {
	case tl && tr && bl && br:
		return '█'
	case tl && tr && !bl && !br:
		return '▀'
	case !tl && !tr && bl && br:
		return '▄'
	case tl && !tr && bl && !br:
		return '▌'
	case !tl && tr && !bl && br:
		return '▐'
	case tl && !tr && !bl && !br:
		return '▘'
	case !tl && tr && !bl && !br:
		return '▝'
	case !tl && !tr && bl && !br:
		return '▖'
	case !tl && !tr && !bl && br:
		return '▗'
	case tl && tr && bl && !br:
		return '▛'
	case tl && tr && !bl && br:
		return '▜'
	case tl && !tr && bl && br:
		return '▙'
	case !tl && tr && bl && br:
		return '▟'
	case tl && !tr && !bl && br:
		return '▚'
	case !tl && tr && bl && !br:
		return '▞'
	default:
		return 0
	}
}

func quadColor(on [2][2]bool, col [2][2]lipgloss.Color, y, x int) (lipgloss.Color, bool) {
	if !on[y][x] {
		return "", false
	}
	return col[y][x], true
}

func halfColor(on [2][2]bool, col [2][2]lipgloss.Color, y int) (lipgloss.Color, bool) {
	a, oka := quadColor(on, col, y, 0)
	b, okb := quadColor(on, col, y, 1)
	switch {
	case oka && okb:
		if a == b {
			return a, true
		}
		return a, true
	case oka:
		return a, true
	case okb:
		return b, true
	default:
		return "", false
	}
}

func paintQuads(on [2][2]bool, col [2][2]lipgloss.Color, style lipgloss.Style) string {
	g := quadGlyph(on)
	if g == 0 {
		return " "
	}
	var first lipgloss.Color
	n, same := 0, true
	for y := 0; y < 2; y++ {
		for x := 0; x < 2; x++ {
			if !on[y][x] {
				continue
			}
			if n == 0 {
				first = col[y][x]
			} else if col[y][x] != first {
				same = false
			}
			n++
		}
	}
	if n == 0 {
		return " "
	}
	if same {
		return style.Foreground(first).Render(string(g))
	}
	topC, topOK := halfColor(on, col, 0)
	botC, botOK := halfColor(on, col, 1)
	if topOK && botOK && on[0][0] == on[0][1] && on[1][0] == on[1][1] {
		return style.Foreground(topC).Background(botC).Render("▀")
	}
	if topOK {
		return style.Foreground(topC).Render(string(g))
	}
	return style.Foreground(botC).Render(string(g))
}

func taglineRows(text string, inner int) []string {
	text = strings.Join(strings.Fields(sanitizeLine(text)), " ")
	switch {
	case text == "":
		return nil
	case ansi.StringWidth(text) <= inner:
		return []string{text}
	}
	best, bestW := -1, 1<<30
	for i, r := range text {
		if r != ' ' {
			continue
		}
		a, b := text[:i], text[i+1:]
		wa, wb := ansi.StringWidth(a), ansi.StringWidth(b)
		if wa <= inner && wb <= inner && max(wa, wb) < bestW {
			best, bestW = i, max(wa, wb)
		}
	}
	if best >= 0 {
		return []string{text[:best], text[best+1:]}
	}
	return wrapLine(text, max(inner, 2))
}

func logoBase(color string) lipgloss.Color {
	return logoBaseTint(color, "")
}

func logoBaseTint(color string, streak lipgloss.Color) lipgloss.Color {
	if color == "green" {
		return th.OK
	}
	if color == "context" && streak != "" {
		return streak
	}
	return th.Accent
}

func logoTitle(color string) lipgloss.Style {
	return logoTitleTint(color, "")
}

func logoTitleTint(color string, streak lipgloss.Color) lipgloss.Style {
	return lipgloss.NewStyle().Foreground(logoBaseTint(color, streak)).Bold(true)
}

func (m model) logoStreakColor() lipgloss.Color {
	if m.cfg.UI.LogoTitleColor != "context" {
		return ""
	}
	if m.context == "" || len(m.tabIDs()) < 2 || !m.cfg.UI.ContextStrips {
		return ""
	}
	if m.localView() {
		return ""
	}
	if m.goneReason() != "" {
		return th.Danger
	}
	if m.dangerous() {
		if c := m.paneStrip(m.focus); c != "" {
			return c
		}
		return th.Danger
	}
	return m.paneStrip(m.focus)
}

var wordmark = []string{"█ ▄ ▀█", "█▀▄ █▄"}

func wordmarkPixels() int {
	n := 0
	for _, row := range wordmark {
		for _, ch := range row {
			top, bot := glyphHalves(ch)
			if top {
				n++
			}
			if bot {
				n++
			}
		}
	}
	return n
}

func paintWordmark(style lipgloss.Style, base, bright lipgloss.Color, frame int) []string {
	if !twinkleAny(frame, wordmarkPixels()) {
		out := make([]string, len(wordmark))
		for i, row := range wordmark {
			out[i] = style.Render(row)
		}
		return out
	}
	out := make([]string, len(wordmark))
	idx := 0
	for i, row := range wordmark {
		var b strings.Builder
		for _, ch := range row {
			top, bot := glyphHalves(ch)
			topLv, botLv := 0, 0
			if top {
				topLv = twinkleLevel(frame, idx)
				idx++
			}
			if bot {
				botLv = twinkleLevel(frame, idx)
				idx++
			}
			b.WriteString(paintCell(ch, topLv, botLv, base, bright, style))
		}
		out[i] = b.String()
	}
	return out
}

func brandRows(cfg config.UI, inner int, big bool) []string {
	return brandRowsLocked(cfg, inner, big, false, 0)
}

func brandRowsLocked(cfg config.UI, inner int, big, lock bool, frame int) []string {
	return brandRowsTint(cfg, inner, big, lock, frame, "")
}

func brandRowsTint(cfg config.UI, inner int, big, lock bool, frame int, streak lipgloss.Color) []string {
	style := logoTitleTint(cfg.LogoTitleColor, streak)
	var rows []string
	if big && ansi.StringWidth(wordmark[0]) <= inner {
		rows = append(rows, paintWordmark(style, logoBaseTint(cfg.LogoTitleColor, streak), th.Bright, frame)...)
	} else {
		rows = append(rows, style.Render("k2"))
	}
	for _, t := range taglineRows(tagline, max(inner, 1)) {
		rows = append(rows, dimStyle.Render(t))
	}
	return decorateReadOnly(rows, lock, inner)
}

var mountain = []string{
	"      ▄      ",
	"     ▟█▙     ",
	"    ▟███▙    ",
	"  ▄▟█████▙▄  ",
	"▄▟█████████▙▄",
}

var mountainMask = []string{
	"      S      ",
	"     SSS     ",
	"    AAAAA    ",
	"  BAAAAAAAB  ",
	"BBAAAAAAAAABB",
}

func mountainWidth() int {
	w := 0
	for _, row := range mountain {
		if n := ansi.StringWidth(row); n > w {
			w = n
		}
	}
	return w
}

func mountainColor(kind rune) lipgloss.Color {
	switch kind {
	case 'S':
		return th.Bright
	case 'A':
		return th.Accent
	case 'B':
		return th.Muted
	default:
		return ""
	}
}

func mountainStyle(kind rune) lipgloss.Style {
	if kind == 'B' {
		return dimStyle
	}
	c := mountainColor(kind)
	if c == "" {
		return lipgloss.NewStyle()
	}
	return lipgloss.NewStyle().Foreground(c)
}

type mdot struct {
	row, col, dy, dx int
}

func mountainDots() []mdot {
	var out []mdot
	for i := len(mountain) - 1; i >= 0; i-- {
		r := []rune(mountain[i])
		mk := []rune(mountainMask[i])
		for dy := 1; dy >= 0; dy-- {
			for j, ch := range r {
				if mountainColor(mk[j]) == "" {
					continue
				}
				tl, tr, bl, br := glyphQuads(ch)
				on := [2][2]bool{{tl, tr}, {bl, br}}
				for dx := 0; dx < 2; dx++ {
					if on[dy][dx] {
						out = append(out, mdot{i, j, dy, dx})
					}
				}
			}
		}
	}
	return out
}

func paintMountainPlain(i int) string {
	r, mk := []rune(mountain[i]), []rune(mountainMask[i])
	var b strings.Builder
	for j := 0; j < len(r); {
		k := j + 1
		for k < len(r) && mk[k] == mk[j] {
			k++
		}
		run := string(r[j:k])
		switch mk[j] {
		case 'S':
			run = lipgloss.NewStyle().Foreground(th.Bright).Render(run)
		case 'A':
			run = lipgloss.NewStyle().Foreground(th.Accent).Render(run)
		case 'B':
			run = dimStyle.Render(run)
		}
		b.WriteString(run)
		j = k
	}
	return b.String()
}

func paintMountain(i int, frame int) string {
	dots := mountainDots()
	if frame <= 0 {
		return paintMountainPlain(i)
	}
	r, mk := []rune(mountain[i]), []rune(mountainMask[i])
	var b strings.Builder
	for j, ch := range r {
		if ch == ' ' || mk[j] == ' ' {
			b.WriteRune(' ')
			continue
		}
		tl, tr, bl, br := glyphQuads(ch)
		on := [2][2]bool{{tl, tr}, {bl, br}}
		var lit [2][2]bool
		var col [2][2]lipgloss.Color
		base := mountainColor(mk[j])
		for idx, d := range dots {
			if d.row != i || d.col != j {
				continue
			}
			if sweepLit(frame, idx, len(dots)) {
				lit[d.dy][d.dx] = true
			}
		}
		for y := 0; y < 2; y++ {
			for x := 0; x < 2; x++ {
				if !on[y][x] {
					continue
				}
				if lit[y][x] {
					col[y][x] = sweepColor(base, th.Bright)
				} else {
					col[y][x] = base
				}
			}
		}
		style := mountainStyle(mk[j])
		if lit[0][0] || lit[0][1] || lit[1][0] || lit[1][1] {
			style = lipgloss.NewStyle()
		}
		b.WriteString(paintQuads(on, col, style))
	}
	return b.String()
}

const lockIcon = ""

func readOnlyMark(full bool) string {
	if full {
		return warnStyle.Render(lockIcon + " READ-ONLY")
	}
	return warnStyle.Render("READ-ONLY")
}

func decorateReadOnly(rows []string, on bool, inner int) []string {
	if !on || len(rows) == 0 {
		return rows
	}
	full, short := readOnlyMark(true), readOnlyMark(false)
	icon := warnStyle.Render(lockIcon)
	tryAttach := func(mark string) ([]string, bool) {
		for i := range rows {
			cand := rows[i] + " " + mark
			if ansi.StringWidth(ansi.Strip(cand)) <= inner {
				out := append([]string(nil), rows...)
				out[i] = cand
				return out, true
			}
		}
		return nil, false
	}
	if out, ok := tryAttach(full); ok {
		return out
	}
	if ansi.StringWidth(ansi.Strip(full)) <= inner {
		return append(append([]string(nil), rows...), full)
	}
	if out, ok := tryAttach(short); ok {
		return out
	}
	if ansi.StringWidth(ansi.Strip(short)) <= inner {
		return append(append([]string(nil), rows...), short)
	}
	if out, ok := tryAttach(icon); ok {
		return out
	}
	if ansi.StringWidth(ansi.Strip(icon)) <= inner {
		return append(append([]string(nil), rows...), icon)
	}
	return rows
}

func mountainRows(cfg config.UI, inner int, lock bool, frame int) []string {
	return mountainRowsTint(cfg, inner, lock, frame, "")
}

func mountainRowsTint(cfg config.UI, inner int, lock bool, frame int, streak lipgloss.Color) []string {
	var rows []string
	for i := range mountain {
		row := paintMountain(i, frame)
		if cfg.SidebarPosition != "right" {
			row = strings.TrimRight(row, " ")
		}
		rows = append(rows, row)
	}
	rows = append(rows, logoTitleTint(cfg.LogoTitleColor, streak).Render("k2"))
	for _, t := range taglineRows(tagline, max(inner, 1)) {
		rows = append(rows, dimStyle.Render(t))
	}
	return decorateReadOnly(rows, lock, inner)
}

func logoRows(cfg config.UI, inner, room int, big, lock bool, frame int) []string {
	return logoRowsTint(cfg, inner, room, big, lock, frame, "")
}

func logoRowsTint(cfg config.UI, inner, room int, big, lock bool, frame int, streak lipgloss.Color) []string {
	if cfg.Logo == "mountain" && mountainWidth() <= inner {
		if rows := mountainRowsTint(cfg, inner, lock, frame, streak); len(rows) <= room {
			return rows
		}
		var art []string
		for i := range mountain {
			row := paintMountain(i, frame)
			if cfg.SidebarPosition != "right" {
				row = strings.TrimRight(row, " ")
			}
			art = append(art, row)
		}
		if rows := decorateReadOnly(art, lock, inner); len(rows) <= room {
			return rows
		}
	}
	return brandRowsTint(cfg, inner, big, lock, frame, streak)
}

func (m model) mark(inner, level int) string {
	streak := m.logoStreakColor()
	if level >= 2 && m.cfg.UI.Logo == "mountain" && mountainWidth() <= inner {
		return strings.Join(mountainRowsTint(m.cfg.UI, inner, m.readOnly, m.logoFrame(), streak), "\n") + "\n\n"
	}
	return strings.Join(brandRowsTint(m.cfg.UI, inner, level >= 1, m.readOnly, m.logoFrame(), streak), "\n") + "\n\n"
}
