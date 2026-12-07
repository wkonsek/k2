package ui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"k2/internal/theme"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

const streakW = 10

const streakCells = 7

func (m model) paneCtx(i int) string {
	if i != m.focus && i < len(m.panes) {
		return m.panes[i].context
	}
	return m.context
}

func (m model) contextStrips() map[string]lipgloss.Color {
	if !m.cfg.UI.ContextStrips {
		return nil
	}
	var order []string
	seen := map[string]bool{}
	for _, id := range m.tabIDs() {
		ctx := m.paneCtx(m.paneIdx(id))
		if ctx == "" || seen[ctx] {
			continue
		}
		seen[ctx] = true
		order = append(order, ctx)
	}
	if len(order) < 2 {
		return nil
	}
	pal := stripColors(len(order))
	out := make(map[string]lipgloss.Color, len(order))
	for i, ctx := range order {
		out[ctx] = pal[i]
	}
	return out
}

func (m model) paneStrip(i int) lipgloss.Color {
	if c, ok := m.contextStrips()[m.paneCtx(i)]; ok {
		return c
	}
	return ""
}

func stripColors(n int) []lipgloss.Color {
	avoid := []lipgloss.Color{th.Bg, th.Muted, th.Accent, glow(th.Accent), th.Danger}
	cands := []lipgloss.Color{th.Accent2, th.Accent3, th.OK, th.Warn, th.Bright, th.Text}
	for _, deg := range []int{40, 80, 130, 180, 220, 280} {
		cands = append(cands, shiftHue(th.Accent2, deg), shiftHue(th.OK, deg))
	}
	var out []lipgloss.Color
	for _, c := range cands {
		if !stripReadable(c, th.Bg) || closeColor(c, avoid) || closeColor(c, out) {
			continue
		}
		out = append(out, c)
		if len(out) == n {
			return out
		}
	}
	for len(out) < n {
		out = append(out, cands[len(out)%len(cands)])
	}
	return out
}

func stripReadable(c, bg lipgloss.Color) bool {
	return theme.Contrast(c, bg) >= 2.2
}

func closeColor(c lipgloss.Color, others []lipgloss.Color) bool {
	for _, o := range others {
		if c == o {
			return true
		}
		dh := hueDelta(theme.Hue(c), theme.Hue(o))
		dc := math.Abs(theme.Contrast(c, th.Bg) - theme.Contrast(o, th.Bg))
		if dh < 28 && dc < 1.2 {
			return true
		}
		if colorDist(c, o) < 0.22 {
			return true
		}
	}
	return false
}

func hueDelta(a, b float64) float64 {
	d := math.Abs(a - b)
	if d > 180 {
		d = 360 - d
	}
	return d
}

func colorDist(a, b lipgloss.Color) float64 {
	ar, ag, ab := rgb01(a)
	br, bg, bb := rgb01(b)
	return math.Sqrt((ar-br)*(ar-br) + (ag-bg)*(ag-bg) + (ab-bb)*(ab-bb))
}

func rgb01(c lipgloss.Color) (r, g, b float64) {
	s := string(c)
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return 0, 0, 0
	}
	return float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255
}

func shiftHue(c lipgloss.Color, deg int) lipgloss.Color {
	r, g, b := rgb01(c)
	h, s, l := rgbToHsl(r, g, b)
	if s < 0.35 {
		s = 0.55
	}
	h = math.Mod(h+float64(deg), 360)
	r, g, b = hslToRgb(h, s, l)
	to := func(v float64) int {
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		return int(math.Round(v * 255))
	}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", to(r), to(g), to(b)))
}

func rgbToHsl(r, g, b float64) (h, s, l float64) {
	hi, lo := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	l = (hi + lo) / 2
	d := hi - lo
	if d == 0 {
		return 0, 0, l
	}
	if l > 0.5 {
		s = d / (2 - hi - lo)
	} else {
		s = d / (hi + lo)
	}
	switch hi {
	case r:
		h = math.Mod((g-b)/d, 6)
	case g:
		h = (b-r)/d + 2
	default:
		h = (r-g)/d + 4
	}
	h *= 60
	if h < 0 {
		h += 360
	}
	return h, s, l
}

func hslToRgb(h, s, l float64) (r, g, b float64) {
	if s == 0 {
		return l, l, l
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hk := h / 360
	t := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 1.0/2:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return t(hk + 1.0/3), t(hk), t(hk - 1.0/3)
}

func (m model) streakShimmerOn() bool {
	return m.cfg.UI.Animations && m.cfg.UI.ContextStrips && m.cfg.UI.ContextStripShimmer
}

func (m model) shimmerOn() bool {
	return m.streakShimmerOn() && !m.zoom && len(m.contextStrips()) >= 2
}

func (m model) streakHighlightAt() int {
	if !m.shimmerOn() || m.shimmer <= 0 {
		return -1
	}
	return (m.shimmer - 1) % streakCells
}

func contextStreak(base lipgloss.Color, hi int) string {
	return formatStreak(base, hi, true)
}

func formatStreak(base lipgloss.Color, hi int, gaps bool) string {
	if base == "" {
		return ""
	}
	bright, mid, dark := streakShades(base)
	cells := []lipgloss.Color{bright, bright, bright, bright, mid, mid, dark}
	if hi >= 0 && hi < len(cells) {
		cells[hi] = streakHighlight(cells[hi])
	}
	head, midg, tail := streakCellsPaint(cells[:4]), streakCellsPaint(cells[4:6]), streakCellsPaint(cells[6:])
	if gaps {
		return head + " " + midg + " " + tail + " "
	}
	return head + midg + tail + " "
}

func streakCellsPaint(cs []lipgloss.Color) string {
	var b strings.Builder
	for i := 0; i < len(cs); {
		n := 1
		for i+n < len(cs) && cs[i+n] == cs[i] {
			n++
		}
		b.WriteString(streakCell(cs[i], n))
		i += n
	}
	return b.String()
}

func streakHighlight(c lipgloss.Color) lipgloss.Color {
	h := fadeToward(c, lipgloss.Color("#ffffff"), 0.58)
	if lipgloss.ColorProfile() != termenv.TrueColor {
		h = to256(h)
		if h == to256(c) {
			h = stepToward256(h, lipgloss.Color("#ffffff"))
		}
	}
	return h
}

func streakCell(c lipgloss.Color, n int) string {
	return lipgloss.NewStyle().Foreground(c).Render(strings.Repeat(markSquare, n))
}

func streakShades(base lipgloss.Color) (bright, mid, dark lipgloss.Color) {
	bright = base
	mid = fadeToward(base, th.Bg, 0.38)
	dark = fadeToward(base, th.Bg, 0.68)
	if lipgloss.ColorProfile() != termenv.TrueColor {
		bright, mid, dark = distinct256(bright, mid, dark)
	}
	return bright, mid, dark
}

func fadeToward(c, toward lipgloss.Color, part float64) lipgloss.Color {
	r, g, b := rgb01(c)
	tr, tg, tb := rgb01(toward)
	if tr == 0 && tg == 0 && tb == 0 && toward != "#000000" && toward != "#000" {
		if th.Light {
			tr, tg, tb = 1, 1, 1
		}
	}
	mix := func(a, t float64) float64 { return a*(1-part) + t*part }
	to := func(v float64) int {
		if v < 0 {
			v = 0
		}
		if v > 1 {
			v = 1
		}
		return int(math.Round(v * 255))
	}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", to(mix(r, tr)), to(mix(g, tg)), to(mix(b, tb))))
}

var cube256 = [6]int{0, 95, 135, 175, 215, 255}

func to256(c lipgloss.Color) lipgloss.Color {
	r, g, b := rgbByte(c)
	return rgbHex(nearCube(r), nearCube(g), nearCube(b))
}

func rgbByte(c lipgloss.Color) (r, g, b int) {
	rr, gg, bb := rgb01(c)
	return int(math.Round(rr * 255)), int(math.Round(gg * 255)), int(math.Round(bb * 255))
}

func nearCube(v int) int {
	best, bd := cube256[0], 999
	for _, x := range cube256 {
		d := x - v
		if d < 0 {
			d = -d
		}
		if d < bd {
			best, bd = x, d
		}
	}
	return best
}

func rgbHex(r, g, b int) lipgloss.Color {
	clamp := func(v int) int {
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return v
	}
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", clamp(r), clamp(g), clamp(b)))
}

func distinct256(a, b, c lipgloss.Color) (lipgloss.Color, lipgloss.Color, lipgloss.Color) {
	a, b, c = to256(a), to256(b), to256(c)
	if b == a {
		b = stepToward256(b, th.Bg)
	}
	if c == b || c == a {
		c = stepToward256(b, th.Bg)
		if c == b || c == a {
			c = stepToward256(c, th.Bg)
		}
	}
	return a, b, c
}

func stepToward256(c, toward lipgloss.Color) lipgloss.Color {
	r, g, b := rgbByte(c)
	tr, tg, tb := rgbByte(to256(toward))
	step := func(v, t int) int {
		if v == t {
			return v
		}
		// move one cube step toward t
		vi := 0
		for i, x := range cube256 {
			if x == nearCube(v) {
				vi = i
				break
			}
		}
		if v < t && vi < 5 {
			return cube256[vi+1]
		}
		if v > t && vi > 0 {
			return cube256[vi-1]
		}
		return v
	}
	return to256(rgbHex(step(r, tr), step(g, tg), step(b, tb)))
}
