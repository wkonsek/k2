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
			if !strings.Contains(plain, "kind-dev") || !strings.Contains(plain, "shop") || !strings.Contains(plain, "●") {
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
			rule := strings.Repeat("─", m.width)
			if pos == "top" && lines[len(lines)-1] != rule {
				t.Fatalf("%s top: last line is not a rule %q", borders, lines[len(lines)-1])
			}
			if pos == "bottom" && lines[0] != rule {
				t.Fatalf("%s bottom: first line is not a rule %q", borders, lines[0])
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
	if !strings.Contains(strip, okStyle.Render("●")) {
		t.Fatalf("reachable should be green:\n%s", ansi.Strip(strip))
	}
	m.setInfo(infoKey(m.kubeconfig, m.context), clusterInfo{
		v:    kube.Versions{Reachable: false},
		done: true,
	})
	strip = m.sideStrip(140, m.stripH())
	if !strings.Contains(strip, errStyle.Render("●")) {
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
