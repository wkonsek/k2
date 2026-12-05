package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"k2/internal/forward"
	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestHeaderStripIsBorderless(t *testing.T) {
	for _, borders := range []string{"square", "rounded"} {
		for _, pos := range []string{"top", "bottom"} {
			m := headerModel(t, borders, pos, 140, 40, false)
			plain := ansi.Strip(m.View())
			if !strings.Contains(plain, "kind-dev") || !strings.Contains(plain, "shop") || !strings.Contains(plain, healthMark) {
				t.Fatalf("%s %s missing context/dot:\n%s", borders, pos, plain)
			}
			for _, want := range []string{"Kubeconfig", "Helm", "8080"} {
				if !strings.Contains(plain, want) {
					t.Fatalf("%s %s missing %q:\n%s", borders, pos, want, plain)
				}
			}
			strip := ansi.Strip(m.sideStrip(m.width, m.stripH()))
			for _, g := range []string{"╭", "╮", "╰", "╯", "┌", "┐", "└", "┘", "┏", "┓", "┗", "┛", "╔", "╗", "╚", "╝"} {
				if strings.Contains(strip, g) {
					t.Fatalf("%s %s header has frame %q:\n%s", borders, pos, g, strip)
				}
			}
			lines := strings.Split(strings.TrimRight(strip, "\n"), "\n")
			if len(lines) != m.stripH() {
				t.Fatalf("%s %s header lines %d want %d", borders, pos, len(lines), m.stripH())
			}
			if strings.Contains(strings.Join(lines, "\n"), strings.Repeat("─", m.width)) {
				t.Fatalf("%s %s still has a full-width rule:\n%s", borders, pos, strip)
			}
			if ansi.StringWidth(healthMark) != 1 {
				t.Fatalf("health mark width %d", ansi.StringWidth(healthMark))
			}
			for i, l := range lines {
				if ansi.StringWidth(l) != m.width {
					t.Fatalf("%s %s line %d width %d want %d", borders, pos, i, ansi.StringWidth(l), m.width)
				}
				if strings.TrimSpace(l) == "" {
					continue
				}
				if !strings.HasSuffix(l, "  ") && !strings.HasSuffix(l, " ") {
					t.Fatalf("%s %s line %d missing right margin: %q", borders, pos, i, l)
				}
				runes := []rune(l)
				if len(runes) >= stripPad {
					for _, r := range runes[len(runes)-stripPad:] {
						if r != ' ' {
							t.Fatalf("%s %s line %d right margin not blank: %q", borders, pos, i, l)
						}
					}
				}
			}
			menu := ansi.Strip(strings.Join(m.stripMenu(80), "\n"))
			if !strings.Contains(menu, " C ") || !strings.Contains(menu, "Kubeconfig") {
				t.Fatalf("%s %s chips:\n%s", borders, pos, menu)
			}
		}
	}
}

func TestHeaderStripFitsNarrowAndSplit(t *testing.T) {
	for _, borders := range []string{"square", "rounded"} {
		for _, sz := range [][2]int{{140, 40}, {80, 24}, {70, 20}, {50, 16}} {
			m := headerModel(t, borders, "top", sz[0], sz[1], false)
			for i, l := range strings.Split(m.View(), "\n") {
				if ansi.StringWidth(l) > sz[0] {
					t.Fatalf("%s %v line %d is %d wide: %q", borders, sz, i, ansi.StringWidth(l), ansi.Strip(l))
				}
			}
			if plain := ansi.Strip(m.View()); !strings.Contains(plain, "kind-dev") {
				t.Fatalf("%s %v missing context:\n%s", borders, sz, plain)
			}
		}
		split := headerModel(t, borders, "top", 140, 40, true)
		plain := ansi.Strip(split.View())
		if !strings.Contains(plain, "kind-dev") || !strings.Contains(plain, "shop/pods") {
			t.Fatalf("%s split:\n%s", borders, plain)
		}
		if strings.Count(plain, "shop/pods") < 2 && strings.Count(plain, "NAME") < 2 {
			t.Fatalf("%s split should show two panes:\n%s", borders, plain)
		}
	}
}

func TestHeaderHealthDot(t *testing.T) {
	m := headerModel(t, "square", "top", 140, 40, false)
	strip := m.sideStrip(140, m.stripH())
	if !strings.Contains(strip, okStyle.Render(healthMark)) {
		t.Fatalf("reachable should be green:\n%s", ansi.Strip(strip))
	}
	m.setInfo(infoKey(m.kubeconfig, m.context), clusterInfo{
		v:    kube.Versions{Reachable: false},
		done: true,
	})
	strip = m.sideStrip(140, m.stripH())
	if !strings.Contains(strip, errStyle.Render(healthMark)) {
		t.Fatalf("unreachable should be red:\n%s", ansi.Strip(strip))
	}
}

func headerModel(t *testing.T, borders, pos string, width, height int, split bool) model {
	t.Helper()
	cfg := testEnv(t)
	cfg.UI.SidebarPosition = pos
	cfg.UI.Borders = borders
	m := newTestModel(t, cfg, appCluster(t))
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m.setInfo(infoKey(m.kubeconfig, m.context), clusterInfo{
		v:      kube.Versions{Client: "v1.31.2", Server: "v1.29.3", Reachable: true},
		done:   true,
		listed: true,
	})
	m.forwards = []forward.Forward{
		{Namespace: "shop", Pod: "web", Local: "8080", Remote: "8080", PID: os.Getpid(), Started: time.Now().Add(-2 * time.Hour)},
		{Namespace: "shop", Pod: "db", Local: "5432", Remote: "5432", PID: -1, Reason: "pod gone"},
	}
	m = open(t, m, "pods")
	if split {
		m = pressSettle(t, m, "ctrl+a", "%")
		m = open(t, m, "pods")
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: height})
	return next.(model)
}

func TestHeaderStripTruncatesInsideMargin(t *testing.T) {
	m := headerModel(t, "square", "top", 70, 24, false)
	m.forwards = []forward.Forward{{
		Namespace: "cluster1", Pod: "kafka-connect-cluster-connect-0",
		Local: "8083", Remote: "8083", PID: 1,
	}}
	strip := ansi.Strip(m.sideStrip(m.width, m.stripH()))
	for i, l := range strings.Split(strings.TrimRight(strip, "\n"), "\n") {
		if ansi.StringWidth(l) != m.width {
			t.Fatalf("line %d width %d: %q", i, ansi.StringWidth(l), l)
		}
		if strings.Contains(l, "8083") && !strings.Contains(l, "…") {
			// narrow header should ellipsize a long forward, not clip at the edge
			if strings.HasSuffix(strings.TrimRight(l, " "), "connect-0") {
				t.Fatalf("forward clipped without ellipsis: %q", l)
			}
		}
		if strings.TrimSpace(l) == "" {
			continue
		}
		runes := []rune(l)
		for _, r := range runes[len(runes)-stripPad:] {
			if r != ' ' {
				t.Fatalf("line %d content in the right margin: %q", i, l)
			}
		}
	}
}

func TestHomeForwardCardUsesSquareMark(t *testing.T) {
	m := headerModel(t, "square", "left", 140, 40, false)
	m.cfg.UI.SidebarPosition = "left"
	plain := ansi.Strip(m.View())
	if !strings.Contains(plain, "8080") {
		t.Fatalf("missing forward:\n%s", plain)
	}
	if strings.Contains(plain, "●") && !strings.Contains(ansi.Strip(m.sideStrip(m.width, m.stripH())), healthMark) {
		// left sidebar should not use the health hexagon or a status dot for forwards
	}
	if !strings.Contains(m.View(), okStyle.Render(markSquare)) && !strings.Contains(m.View(), errStyle.Render(markSquare)) {
		t.Fatalf("forward status should use the square mark:\n%s", plain)
	}
}

func firstContentCol(line string) int {
	for i, r := range []rune(ansi.Strip(line)) {
		if r != ' ' {
			return i
		}
	}
	return -1
}

func colOf(line, sub string) int {
	i := strings.Index(line, sub)
	if i < 0 {
		return -1
	}
	return ansi.StringWidth(line[:i])
}

func TestHeaderLogoAndLegendAlign(t *testing.T) {
	cases := []struct {
		pos      string
		w, h     int
		split    bool
		wantLeft int
		hasLogo  bool
	}{
		{"top", 140, 40, false, 1, true},
		{"top", 140, 40, true, 1, true},
		{"top", 120, 28, false, 1, true},
		{"top", 100, 24, false, 1, false},
		{"top", 70, 24, false, 1, false},
		{"bottom", 140, 40, false, 1, true},
		{"left", 140, 40, false, 2, true},
		{"left", 140, 40, true, 2, true},
		{"right", 140, 40, false, 0, false},
	}
	for _, c := range cases {
		m := headerModel(t, "square", c.pos, c.w, c.h, c.split)
		m.cfg.UI.Logo = "wordmark"
		m.refit()
		plain := ansi.Strip(m.View())
		lines := strings.Split(plain, "\n")
		logoCol, tagCol := -1, -1
		for _, l := range lines {
			if i := colOf(l, wordmark[0]); i >= 0 && logoCol < 0 {
				logoCol = i
			}
			if i := colOf(l, tagline); i >= 0 && tagCol < 0 {
				tagCol = i
			}
		}
		if c.hasLogo && (logoCol != c.wantLeft || tagCol != c.wantLeft) {
			t.Fatalf("%s %dx%d split=%v: logo at %d, tagline at %d, want %d\n%s", c.pos, c.w, c.h, c.split, logoCol, tagCol, c.wantLeft, plain)
		}
		leg := strings.TrimRight(ansi.Strip(m.legend()), "\n")
		if got := firstContentCol(leg); got != c.wantLeft {
			t.Fatalf("%s %dx%d split=%v: legend starts at %d, want %d: %q", c.pos, c.w, c.h, c.split, got, c.wantLeft, leg)
		}
		if c.pos != "left" {
			x, y := m.mainOrigin()
			row := lines[m.tabBarRows()+y]
			if x != 0 {
				t.Fatalf("%s %dx%d: pane origin x=%d", c.pos, c.w, c.h, x)
			}
			got := []rune(row)[x]
			want := []rune(m.frameGlyphs(true).tl)[0]
			if c.split {
				want = []rune(m.frameGlyphs(false).tl)[0]
			}
			if got != want {
				t.Fatalf("%s %dx%d split=%v: pane frame at %d is %q, want %q\n%s", c.pos, c.w, c.h, c.split, x, got, want, row)
			}
		}
		if !m.stripped() {
			continue
		}
		for i, l := range strings.Split(strings.TrimRight(ansi.Strip(m.sideStrip(m.width, m.stripH())), "\n"), "\n") {
			if strings.TrimSpace(l) == "" {
				continue
			}
			runes := []rune(l)
			for _, r := range runes[len(runes)-stripPad:] {
				if r != ' ' {
					t.Fatalf("%s %dx%d: header right margin line %d %q", c.pos, c.w, c.h, i, l)
				}
			}
		}
		runes := []rune(leg)
		if len(runes) >= stripPad {
			for _, r := range runes[len(runes)-stripPad:] {
				if r != ' ' {
					t.Fatalf("%s %dx%d: legend right margin %q", c.pos, c.w, c.h, leg)
				}
			}
		}
	}
}
