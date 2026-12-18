package ui

import (
	"fmt"
	"strings"

	"k2/internal/config"
	"k2/internal/forward"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	stripRows    = 5
	stripPad     = 2
	stripLeftPad = 1
	stripMidW    = 24
	stripLogo    = 18
	stripInfo    = 26
	stripFwds    = 30
	stripGap     = 2
	healthMark   = "⬢"
)

func (m model) stripped() bool {
	p := m.cfg.UI.SidebarPosition
	return !m.zoom && (p == "top" || p == "bottom")
}

func (m model) stripH() int {
	if !m.stripped() {
		return 0
	}
	h := m.height
	if h < 1 {
		h = 24
	}
	room := h - 1 - m.tabBarRows() - 8
	top := stripRows
	if m.cfg.UI.Logo == "mountain" {
		top = len(mountain) + 2
	}
	return min(top, max(room, 3))
}

func (m model) mainOrigin() (x, y int) {
	if m.zoom {
		return 0, 0
	}
	switch m.cfg.UI.SidebarPosition {
	case "right", "bottom":
		return 0, 0
	case "top":
		return 0, m.stripRows()
	}
	sideW, _, _ := m.layout()
	return sideW + 2, 0
}

func (m model) sideStrip(w, h int) string {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		return ""
	}
	inner := max(w-stripLeftPad-stripPad, 1)
	return padStripSides(m.padStrip(crop(m.stripBody(inner, h), inner, h), inner, h), w)
}

func padStripSides(s string, w int) string {
	left := strings.Repeat(" ", stripLeftPad)
	lines := strings.Split(s, "\n")
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = padVisual(left+line, w)
	}
	return strings.Join(out, "\n")
}

func (m model) padStrip(s string, w, h int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if s == "" {
		lines = nil
	}
	out := make([]string, h)
	for i := 0; i < h; i++ {
		line := ""
		if i < len(lines) {
			line = lines[i]
		}
		out[i] = padVisual(line, w)
	}
	return strings.Join(out, "\n")
}

func (m model) stripBodyH() int {
	return max(m.stripH(), 1)
}

type stripCol struct {
	w     int
	lines []string
}

func (m model) stripBody(inner, rows int) string {
	sep := strings.Repeat(" ", stripGap)
	info := m.stripInfo(stripInfo, rows)
	fwds := m.stripFwds(stripFwds, rows)
	logo, showInfo, showFwds, mid := stripCols(inner, len(info) > 0, len(fwds) > 0)
	var cols []stripCol
	if logo {
		cols = append(cols, stripCol{stripLogo, logoRowsTint(m.cfg.UI, stripLogo, rows, rows >= 3, m.readOnly, m.logoFrame(), m.logoStreakColor())})
	}
	cols = append(cols, stripCol{mid, m.stripMiddle(mid, rows)})
	if showInfo {
		cols = append(cols, stripCol{stripInfo, info})
	}
	if showFwds {
		cols = append(cols, stripCol{stripFwds, fwds})
	}
	out := make([]string, rows)
	for r := range out {
		parts := make([]string, len(cols))
		for i, c := range cols {
			line := ""
			if r < len(c.lines) {
				line = c.lines[r]
			}
			parts[i] = padPlain(line, c.w)
		}
		out[r] = strings.TrimRight(strings.Join(parts, sep), " ")
	}
	return strings.Join(out, "\n")
}

func stripCols(inner int, showInfo, showFwds bool) (logo, info, fwds bool, mid int) {
	logo, info, fwds = inner >= 80, showInfo, showFwds
	midW := func() int {
		w := inner
		if logo {
			w -= stripLogo + stripGap
		}
		if info {
			w -= stripInfo + stripGap
		}
		if fwds {
			w -= stripFwds + stripGap
		}
		return w
	}
	for _, drop := range []*bool{&logo, &info, &fwds} {
		if midW() >= stripMidW {
			break
		}
		*drop = false
	}
	return logo, info, fwds, max(midW(), 1)
}

func (m model) contextHealthDot() string {
	ci := m.cinfo[infoKey(m.kubeconfig, m.context)]
	switch {
	case m.goneReason() != "":
		return errStyle.Render(healthMark)
	case ci.v.Reachable:
		return okStyle.Render(healthMark)
	case ci.done:
		return errStyle.Render(healthMark)
	default:
		return dimStyle.Render(healthMark)
	}
}

func (m model) stripMiddle(w, rows int) []string {
	ctx, style := m.ctxLabel()
	where := itemStyle.Render(or(m.namespace, "all namespaces"))
	if why := m.goneReason(); why != "" {
		where = errStyle.Render(why) + dimStyle.Render(" · "+m.goneHint())
	}
	head := m.contextHealthDot() + " " + style.Render(ctx) + dimStyle.Render(" · ") + where
	if m.localView() {
		head = m.contextHealthDot() + " " + style.Render(ctx)
	}
	ident := []string{head}
	menu := m.stripMenu(w)
	if m.kubeconfig != "" && !m.localView() && len(menu)+2 <= rows {
		ident = append(ident, dimStyle.Render(config.HomePath(m.kubeconfig)))
	}
	lines := append(ident, menu...)
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

func headerKeyChip() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(th.Bg).Background(th.Accent).Bold(true)
}

func navKey(n navItem) string {
	k := strings.TrimSpace(n.key)
	if k == "" {
		k = "·"
	}
	return " " + k + " "
}

func (m model) stripMenu(w int) []string {
	var lines []string
	cur, curW := "", 0
	chip := headerKeyChip()
	for _, raw := range m.nav.Items() {
		n := raw.(navItem)
		key := navKey(n)
		item := chip.Render(key) + dimStyle.Render(" "+n.title)
		iw := ansi.StringWidth(key) + 1 + ansi.StringWidth(n.title)
		if cur != "" && curW+1+iw > w {
			lines = append(lines, cur)
			cur, curW = "", 0
		}
		if cur != "" {
			cur += " "
			curW++
		}
		cur += item
		curW += iw
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	return lines
}

func (m model) stripInfo(w, rows int) []string {
	alt := m
	alt.cfg.UI.TokenBar = false
	vers := splitRows(alt.infoBlock(w))
	tok := splitRows(m.tokenRows(w))
	if len(vers)+len(tok) > rows {
		vers = vers[:max(0, rows-len(tok))]
	}
	lines := append(vers, tok...)
	if len(lines) > rows {
		lines = lines[:rows]
	}
	return lines
}

func splitRows(s string) []string {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}

const stripFwdMax = 4

func (m model) stripFwds(w, rows int) []string {
	n := len(m.forwards)
	if n == 0 {
		return nil
	}
	room := rows - 1
	if room < 1 {
		return []string{dimStyle.Render(fmt.Sprintf("forwards %d", n))}
	}
	show := min(n, stripFwdMax, room)
	if show < n && show >= room {
		show = room - 1
	}
	lines := []string{dimStyle.Render("forwards")}
	for _, f := range m.forwards[:show] {
		dot := okStyle.Render(markSquare)
		if !forward.Up(f) {
			dot = errStyle.Render(markSquare)
		}
		ports, name := fwdPorts(f), fwdName(f)
		if room := stripNameRoom(w, ports); room >= stripNameMin {
			name = m.fitFwd(name, room)
		}
		lines = append(lines, clipLine(dot+itemStyle.Render(" "+ports)+dimStyle.Render("  "+name), w))
	}
	if show < n {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("+%d more", n-show)))
	}
	return lines
}
