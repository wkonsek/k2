package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var pulseGlyph = [10][3]string{
	{"╭──╮", "│  │", "╰──╯"},
	{"┐", "│", "┴"},
	{"┌──┐", "┌──┘", "└──┘"},
	{"┌──┐", " ──┤", "└──┘"},
	{"┐  ┐", "└──┤", "   ┘"},
	{"┌──┐", "└──┐", "└──┘"},
	{"┌──┐", "├──┐", "└──┘"},
	{"┌──┐", "   │", "   ┴"},
	{"┌──┐", "├──┤", "└──┘"},
	{"┌──┐", "└──┤", "└──┘"},
}

var pulseGhostGlyph = [3]string{"┌  ┐", "│  │", "└  ┘"}

func pulseCountGlyphs(n int) (live, ghost []string) {
	if n < 0 {
		n = 0
	}
	live = make([]string, 3)
	ghost = make([]string, 3)
	copy(ghost, pulseGhostGlyph[:])
	if n == 0 {
		return live, ghost
	}
	var digits []int
	for _, c := range fmt.Sprintf("%d", n) {
		digits = append(digits, int(c-'0'))
	}
	for i, d := range digits {
		g := pulseGlyph[d]
		for r := 0; r < 3; r++ {
			if i > 0 {
				live[r] += " "
			}
			live[r] += g[r]
		}
	}
	return live, ghost
}

func pulseNumber(n int, rows int) []string {
	if n < 0 {
		n = 0
	}
	live, _ := pulseCountGlyphs(n)
	if n == 0 {
		live = append([]string{}, pulseGlyph[0][:]...)
	}
	out := make([]string, 3)
	for r := 0; r < 3; r++ {
		out[r] = strings.TrimRight(live[r], " ")
		if out[r] == "" {
			out[r] = live[r]
		}
		out[r] = " " + out[r] + " "
	}
	if rows > 0 && rows < 3 {
		return out[:rows]
	}
	return out
}

func pulseNumberWidth(n int, _ int) int {
	w := 0
	for _, line := range pulseNumber(n, 3) {
		if lw := lipgloss.Width(line); lw > w {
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
