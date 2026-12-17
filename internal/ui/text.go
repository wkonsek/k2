package ui

import (
	"strings"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/x/ansi"
)

func wrapText(s string, width int) []string {
	s = strings.TrimSpace(s)
	if s == "" {
		return []string{""}
	}
	if width < 1 {
		width = 1
	}
	var out []string
	rs := []rune(s)
	for len(rs) > 0 {
		if ansi.StringWidth(string(rs)) <= width {
			out = append(out, string(rs))
			break
		}
		n, w := 0, 0
		for n < len(rs) {
			rw := ansi.StringWidth(string(rs[n]))
			if w+rw > width {
				break
			}
			w += rw
			n++
		}
		if n == 0 {
			n = 1
		}
		out = append(out, string(rs[:n]))
		rs = rs[n:]
	}
	return out
}

func padLines(s string, n int) string {
	if n < 1 {
		return ""
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[:n]
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return strings.Join(lines, "\n")
}

func padBlock(s string, width, height int) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		return ""
	}
	lines := strings.Split(crop(s, width, height), "\n")
	for len(lines) < height {
		lines = append(lines, "")
	}
	for i, ln := range lines {
		lines[i] = padPlain(ln, width)
	}
	return strings.Join(lines, "\n")
}

func padPlain(s string, width int) string {
	s = clipLine(s, width)
	w := textWidth(s)
	if w < width {
		s += strings.Repeat(" ", width-w)
	}
	return s
}

const markSquare = "■"

func clampWidth(s string, width int) string {
	if width < 1 {
		width = 1
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = padPlain(line, width)
	}
	return strings.Join(lines, "\n")
}

func clipLine(s string, width int) string {
	if width < 1 {
		return ""
	}
	s = sanitizeLine(s)
	if textWidth(s) <= width {
		return s
	}
	return ansi.Truncate(s, width, "…")
}

func crop(s string, width, height int) string {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}
	lines := strings.Split(s, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	for i, line := range lines {
		lines[i] = clipLine(line, width)
	}
	return strings.Join(lines, "\n")
}

func fitWidth(s string, n int) string {
	if n < 4 {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func fitMiddle(s string, n int) string {
	if n < 4 {
		return s
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	left := (n - 1) / 2
	right := n - 1 - left
	return string(r[:left]) + "…" + string(r[len(r)-right:])
}

func or(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func altLeak(msg tea.KeyMsg) bool { return msg.Type == tea.KeyRunes && msg.Alt }

func printable(msg tea.KeyMsg) bool {
	switch msg.Type {
	case tea.KeyRunes:
		return !msg.Alt
	case tea.KeySpace:
		return true
	}
	return false
}

func textWidth(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 0x20 && c < 0x7f:
			n++
		case c == 0x1b && i+1 < len(s) && s[i+1] == '[':
			j := i + 2
			for j < len(s) && s[j] >= 0x20 && s[j] < 0x40 {
				j++
			}
			if j >= len(s) || s[j] < 0x40 || s[j] > 0x7e {
				return ansi.StringWidth(s)
			}
			i = j
		case c >= 0x80:
			r, size := utf8.DecodeRuneInString(s[i:])
			if !narrowRune(r) {
				return ansi.StringWidth(s)
			}
			n++
			i += size - 1
		default:
			return ansi.StringWidth(s)
		}
	}
	return n
}

func narrowRune(r rune) bool {
	switch {
	case r >= 0xa0 && r <= 0x2ff:
		return r != 0xad
	case r >= 0x370 && r <= 0x482, r >= 0x48a && r <= 0x52f:
		return true
	case r >= 0x2010 && r <= 0x2027, r >= 0x2030 && r <= 0x205e:
		return true
	case r >= 0x2190 && r <= 0x22ff, r >= 0x2500 && r <= 0x25fc, r >= 0x2800 && r <= 0x28ff:
		return true
	case r >= 0x2b00 && r <= 0x2b1a, r >= 0x2b1d && r <= 0x2b4f:
		return true
	}
	return false
}
