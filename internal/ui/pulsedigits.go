package ui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var pulseGlyph5 = [10][5]string{
	{"▄█▄", "█ █", "█ █", "█ █", "▀█▀"},
	{"▄█ ", " █ ", " █ ", " █ ", "▀█▀"},
	{"▄█▄", "  █", "▄█▀", "█  ", "▀█▀"},
	{"▄█▄", "  █", " ▀█", "  █", "▀█▀"},
	{"█ █", "█ █", "▀█▄", "  █", "  █"},
	{"▄█▀", "█  ", "▀█▄", "  █", "▀█▀"},
	{"▄█▄", "█  ", "█▀▄", "█ █", "▀█▀"},
	{"▀█▀", "  █", " ▄▀", " █ ", " █ "},
	{"▄█▄", "█ █", "▄█▄", "█ █", "▀█▀"},
	{"▄█▄", "█ █", "▀▄█", "  █", "▀█▀"},
}

var pulseGlyph3 = [10][3]string{
	{"▄█▄", "█ █", "▀█▀"},
	{"▄█ ", " █ ", "▀█▀"},
	{"▀█▄", "▄▀ ", "▀▀▀"},
	{"▀█▄", " ▀▄", "▀█▀"},
	{"█ █", "▀█▄", "  █"},
	{"▄▀▀", "▀█▄", "▀█▀"},
	{"▄▀ ", "█▀▄", "▀█▀"},
	{"▀▀█", " ▄▀", " █ "},
	{"▄█▄", "▄█▄", "▀█▀"},
	{"▄█▄", "▀▄█", " ▀ "},
}

func pulseNumber(n int, rows int) []string {
	if n < 0 {
		n = 0
	}
	s := fmt.Sprintf("%d", n)
	out := make([]string, rows)
	for i, d := range s {
		if d < '0' || d > '9' {
			continue
		}
		idx := int(d - '0')
		var glyph []string
		if rows <= 3 {
			g := pulseGlyph3[idx]
			glyph = g[:]
		} else {
			g := pulseGlyph5[idx]
			glyph = g[:]
		}
		for r := 0; r < rows && r < len(glyph); r++ {
			if i > 0 {
				out[r] += " "
			}
			out[r] += glyph[r]
		}
	}
	for r := range out {
		if out[r] == "" {
			out[r] = " "
		}
	}
	return out
}

func pulseNumberWidth(n int, rows int) int {
	w := 0
	for _, line := range pulseNumber(n, rows) {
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
