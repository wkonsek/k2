package ui

import (
	"strings"
	"testing"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/x/ansi"
)

func legendStripModel(t *testing.T, pos string, w int, token bool) model {
	t.Helper()
	m := placedModel(t, pos, w, 40)
	m.context = "orchard-lab"
	if token {
		n := now()
		m.tok = tokenState{ctx: infoKey(m.kubeconfig, m.context), life: kube.TokenLife{Known: true, Start: n.Add(-time.Hour), End: n.Add(23 * time.Hour)}, at: n, seen: n}
	}
	m.refit()
	return m
}

func viewLines(m model) []string {
	var out []string
	for _, l := range strings.Split(strings.TrimRight(ansi.Strip(m.View()), "\n"), "\n") {
		out = append(out, strings.TrimRight(l, " "))
	}
	return out
}

func legendLineAt(lines []string, text string) int {
	for i, l := range lines {
		if strings.Contains(l, text) {
			return i
		}
	}
	return -1
}

func TestStripLegendMovesUpBesideToken(t *testing.T) {
	for _, pos := range []string{"bottom", "top"} {
		for _, token := range []bool{false, true} {
			m := legendStripModel(t, pos, 240, token)
			if !m.stripLegendLayout().ok {
				t.Fatalf("%s token=%v: legend not placed in the strip", pos, token)
			}
			lines := viewLines(m)
			if len(lines) != 40 {
				t.Fatalf("%s token=%v: %d lines", pos, token, len(lines))
			}
			chips := legendLineAt(lines, "Kubeconfig")
			legend := legendLineAt(lines, "enter pods")
			if chips < 0 || legend != chips+2 {
				t.Fatalf("%s token=%v: chips at %d, legend at %d, want one blank line between\n%s", pos, token, chips, legend, strings.Join(lines, "\n"))
			}
			if strings.TrimSpace(lines[chips+1]) != "" && !token {
				t.Fatalf("%s: row between chips and legend is not blank: %q", pos, lines[chips+1])
			}
			if token {
				if !strings.Contains(lines[chips+1], "token") {
					t.Fatalf("%s: token row missing\n%s", pos, strings.Join(lines, "\n"))
				}
				if strings.TrimSpace(lines[chips+1][:strings.Index(lines[chips+1], "token")]) != "" {
					t.Fatalf("%s: left of the token row is not blank: %q", pos, lines[chips+1])
				}
			}
			if col := strings.Index(lines[legend], "enter pods"); col != 1 {
				t.Fatalf("%s: legend starts at column %d, want 1", pos, col)
			}
			if pos == "bottom" && legend != len(lines)-1 {
				t.Fatalf("bottom: legend at %d, last line %d", legend, len(lines)-1)
			}
		}
	}
}

func TestStripLegendKeepsRightColumns(t *testing.T) {
	m := legendStripModel(t, "bottom", 240, true)
	m.stage = "workpods"
	m.refit()
	l := m.stripLegendLayout()
	if !l.ok || len(l.lines) != 2 {
		t.Fatalf("workpods legend layout %+v", l)
	}
	lines := viewLines(m)
	if !strings.Contains(strings.Join(lines, "\n"), "token") {
		t.Fatalf("token row lost:\n%s", strings.Join(lines, "\n"))
	}
	if !strings.Contains(strings.Join(lines, "\n"), "8080 → 80") {
		t.Fatalf("forward lost:\n%s", strings.Join(lines, "\n"))
	}
}

func TestStripLegendFallsBackWhenItDoesNotFit(t *testing.T) {
	for _, w := range []int{140, 90, 70} {
		m := legendStripModel(t, "bottom", w, true)
		if m.stripLegendLayout().ok {
			continue
		}
		lines := viewLines(m)
		if !strings.Contains(lines[len(lines)-1], "enter pods") {
			t.Fatalf("width %d: legend is not on the last line:\n%s", w, strings.Join(lines, "\n"))
		}
		if m.stripRows() != m.stripH() {
			t.Fatalf("width %d: strip grew without the legend", w)
		}
	}
	m := legendStripModel(t, "bottom", 70, false)
	if m.stripLegendLayout().ok {
		t.Fatal("narrow strip should keep the legend below")
	}
}

func TestStripLegendLeavesPrefixLegendBelow(t *testing.T) {
	m := legendStripModel(t, "bottom", 240, true)
	m.prefixOn = true
	if m.stripLegendLayout().ok {
		t.Fatal("prefix legend should stay on its own line")
	}
	lines := viewLines(m)
	if !strings.Contains(lines[len(lines)-1], "prefix") {
		t.Fatalf("prefix legend not last:\n%s", strings.Join(lines, "\n"))
	}
}

func TestWrapLegendBreaksBetweenParts(t *testing.T) {
	parts := []string{"aa", "bb", "cc", "dd"}
	got := wrapLegend(parts, 8)
	if len(got) != 2 || ansi.Strip(got[0]) != "aa    bb" || ansi.Strip(got[1]) != "cc    dd" {
		t.Fatalf("wrapped %q", got)
	}
}
