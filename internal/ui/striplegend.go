package ui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

const stripLegendGap = 1

type stripLegend struct {
	ok    bool
	start int
	lines []string
	rows  int
	left  int
}

func (m model) stripInner() int {
	return max(max(1, m.width)-stripLeftPad-stripPad, 1)
}

func (m model) stripLeftWidth() int {
	inner := m.stripInner()
	logo, _, _, mid := stripCols(inner, len(m.stripInfo(stripInfo, stripRows)) > 0, len(m.stripFwds(stripFwds, stripRows)) > 0)
	if logo {
		return stripLogo + stripGap + mid
	}
	return mid
}

func (m model) stripLeftRows() int {
	rows := m.stripH()
	inner := m.stripInner()
	logo, _, _, mid := stripCols(inner, len(m.stripInfo(stripInfo, rows)) > 0, len(m.stripFwds(stripFwds, rows)) > 0)
	n := len(m.stripMiddle(mid, rows))
	if logo {
		n = max(n, len(logoRowsTint(m.cfg.UI, stripLogo, rows, rows >= 3, m.readOnly, m.logoFrame(), m.logoStreakColor())))
	}
	return min(n, rows)
}

func wrapLegend(parts []string, width int) []string {
	var lines []string
	cur := ""
	for _, p := range parts {
		if cur == "" {
			cur = p
			continue
		}
		for _, gap := range []string{"    ", "   ", "  "} {
			if ansi.StringWidth(cur)+ansi.StringWidth(gap)+ansi.StringWidth(p) <= width {
				cur += dimStyle.Render(gap) + p
				p = ""
				break
			}
		}
		if p == "" {
			continue
		}
		lines = append(lines, cur)
		cur = p
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	for i, l := range lines {
		if ansi.StringWidth(l) > width {
			lines[i] = clipLine(l, width)
		}
	}
	return lines
}

func (m model) stripLegendLayout() stripLegend {
	if !m.stripped() {
		return stripLegend{}
	}
	parts, line := m.legendParts()
	if line || len(parts) == 0 {
		return stripLegend{}
	}
	left := m.stripLeftWidth() - stripLeftPad
	for _, p := range parts {
		if ansi.StringWidth(p) > left {
			return stripLegend{}
		}
	}
	lines := wrapLegend(parts, left)
	base := m.stripH()
	start := m.stripLeftRows() + stripLegendGap
	if len(lines) == 0 || start+len(lines) > base+1 {
		return stripLegend{}
	}
	return stripLegend{ok: true, start: start, lines: lines, rows: max(base, start+len(lines)), left: m.stripLeftWidth()}
}

func (m model) stripRows() int {
	if l := m.stripLegendLayout(); l.ok {
		return l.rows
	}
	return m.stripH()
}

func (m model) legendRows() int {
	if m.stripLegendLayout().ok {
		return 0
	}
	return 1
}

func (m model) legendBelow() string {
	if m.stripLegendLayout().ok {
		return ""
	}
	return m.legend()
}

func joinStripLegend(strip string, l stripLegend, width int) string {
	lines := strings.Split(strip, "\n")
	for len(lines) < l.rows {
		lines = append(lines, "")
	}
	lines = lines[:l.rows]
	cut := stripLeftPad + l.left
	for i, text := range l.lines {
		r := l.start + i
		left := padVisual(strings.Repeat(" ", stripLeftPad)+text, cut)
		right := ""
		if ansi.StringWidth(lines[r]) > cut {
			right = ansi.Cut(lines[r], cut, ansi.StringWidth(lines[r]))
		}
		lines[r] = padVisual(left+right, width)
	}
	return strings.Join(lines, "\n")
}
