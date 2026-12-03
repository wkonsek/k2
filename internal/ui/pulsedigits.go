package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var pulseGlyph = [10][3]string{
	{"┌─┐", "│ │", "└─┘"},
	{" ┐ ", " │ ", " ┴ "},
	{"┌─┐", "┌─┘", "└─┘"},
	{"┌─┐", " ─┤", "└─┘"},
	{"┐ ┐", "└─┤", "  ┘"},
	{"┌─┐", "└─┐", "└─┘"},
	{"┌─┐", "├─┐", "└─┘"},
	{"┌─┐", "  │", "  ┴"},
	{"┌─┐", "├─┤", "└─┘"},
	{"┌─┐", "└─┤", "└─┘"},
}

func pulseCountGlyphs(n int) (live, ghost []string) {
	if n < 0 {
		n = 0
	}
	var digits []int
	if n > 0 {
		for _, c := range fmt.Sprintf("%d", n) {
			digits = append(digits, int(c-'0'))
		}
	}
	liveN := len(digits)
	digits = append(digits, 0)
	live = make([]string, 3)
	ghost = make([]string, 3)
	for i, d := range digits {
		g := pulseGlyph[d]
		for r := 0; r < 3; r++ {
			if i == liveN && liveN > 0 {
				live[r] += " "
			} else if i > 0 && i < liveN {
				live[r] += " "
			}
			if i < liveN {
				live[r] += g[r]
			} else {
				ghost[r] += g[r]
			}
		}
	}
	return live, ghost
}

func pulseNumber(n int, rows int) []string {
	live, ghost := pulseCountGlyphs(n)
	out := make([]string, 3)
	for r := 0; r < 3; r++ {
		out[r] = live[r] + ghost[r]
	}
	if rows > 0 && rows < 3 {
		return out[:rows]
	}
	return out
}

func pulseNumberWidth(n int, _ int) int {
	live, ghost := pulseCountGlyphs(n)
	w := 0
	for r := 0; r < 3; r++ {
		if lw := lipgloss.Width(live[r] + ghost[r]); lw > w {
			w = lw
		}
	}
	return w
}

func padVisual(s string, width int) string {
	n := width - lipgloss.Width(s)
	if n <= 0 {
		return s
	}
	return s + strings.Repeat(" ", n)
}
