package ui

import (
	"regexp"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

const styleReset = "\x1b[0m"

func matchSpans(filter string, re *regexp.Regexp, line string) [][2]int {
	if filter == "" || line == "" {
		return nil
	}
	var out [][2]int
	if re != nil {
		for _, r := range re.FindAllStringIndex(line, -1) {
			if r[1] > r[0] {
				out = append(out, [2]int{r[0], r[1]})
			}
		}
		return out
	}
	for at := 0; at < len(line); {
		i := strings.Index(line[at:], filter)
		if i < 0 {
			break
		}
		out = append(out, [2]int{at + i, at + i + len(filter)})
		at += i + len(filter)
	}
	return out
}

func (m model) highlightLogMatches(line string) string {
	var filter string
	var re *regexp.Regexp
	switch {
	case m.stage == "mlogs" && m.vs.ml != nil:
		filter, re = m.vs.ml.filter, m.vs.ml.re
	case m.logFilterOn():
		filter, re = m.vs.logFilter, m.vs.logRe
	}
	if filter == "" || !m.cfg.UI.LogHighlight {
		return line
	}
	v := m.vs.ml
	spans := matchSpans(filter, re, line)
	if len(spans) == 0 {
		return line
	}
	open := ""
	srcEnd := 0
	if src, _, ok := strings.Cut(line, " "); ok && src != "" && m.stage == "mlogs" && v != nil {
		if c, known := v.colors[src]; known {
			srcEnd = len(src)
			open = strings.TrimSuffix(m.mlogStyle(c).Render(src), src)
			if open == m.mlogStyle(c).Render(src) {
				open = ""
			}
		}
	}
	st := lipgloss.NewStyle().Foreground(th.Warn).Bold(true)
	var b strings.Builder
	b.Grow(len(line) + 16*len(spans))
	at := 0
	for _, s := range spans {
		if s[0] < at {
			continue
		}
		m.writeLogSeg(&b, line, at, s[0], srcEnd, open, "")
		b.WriteString(st.Render(line[s[0]:s[1]]))
		at = s[1]
		if open != "" && at < srcEnd {
			b.WriteString(open)
		}
	}
	m.writeLogSeg(&b, line, at, len(line), srcEnd, open, styleReset)
	return b.String()
}

func (m model) writeLogSeg(b *strings.Builder, line string, from, to, srcEnd int, open, close string) {
	if from >= to {
		return
	}
	if open == "" || from >= srcEnd {
		b.WriteString(line[from:to])
		return
	}
	head := min(to, srcEnd)
	b.WriteString(open + line[from:head] + close)
	if to > head {
		b.WriteString(line[head:to])
	}
}
