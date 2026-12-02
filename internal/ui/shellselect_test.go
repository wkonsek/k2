package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func startSelectShell(t *testing.T, tweak func(*model)) *edHarness {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'HELLO-SEL\\nMARK-ME-NOW\\n'\nread x\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := newEdHarness(t, selectRow(t, actionModel(t, actionCluster()), "db-0"))
	h.m.width, h.m.height = 120, 40
	if tweak != nil {
		tweak(&h.m)
	}
	h.m.refit()
	h.keys("s")
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	h.pump(func() bool { return strings.Contains(h.m.ed.t.Plain(), "HELLO-SEL") }, "output")
	return h
}

func findViewCell(t *testing.T, view, needle string) (x, y int) {
	t.Helper()
	for i, l := range strings.Split(ansi.Strip(view), "\n") {
		if j := strings.Index(l, needle); j >= 0 {
			return ansi.StringWidth(l[:j]), i
		}
	}
	t.Fatalf("%q not on screen:\n%s", needle, ansi.Strip(view))
	return 0, 0
}

func dragCopy(t *testing.T, h *edHarness, x0, y0, x1, y1 int) string {
	t.Helper()
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.m.status = ""
	if h.m.ed != nil {
		h.m.ed.mark = false
	}
	h.send(tea.MouseMsg{X: x0, Y: y0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	return got
}

func TestShellMouseSelectAnchorsAtClick(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tweak func(*model)
		setup func(*edHarness)
	}{
		{name: "single pane"},
		{name: "split right", setup: func(h *edHarness) {
			next, cmd := h.m.split(true)
			h.m = next.(model)
			if cmd != nil {
				h.run(cmd)
			}
			h.m.lastPane()
		}},
		{name: "split down", setup: func(h *edHarness) {
			next, cmd := h.m.split(false)
			h.m = next.(model)
			if cmd != nil {
				h.run(cmd)
			}
			h.m.lastPane()
		}},
		{name: "zoomed", setup: func(h *edHarness) {
			h.m.zoom = true
			h.m.refit()
		}},
		{name: "tab bar", tweak: func(m *model) { m.cfg.UI.Tabbar = "always" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := startSelectShell(t, tc.tweak)
			if tc.setup != nil {
				tc.setup(h)
			}
			x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
			ox, oy, _, _ := h.m.shellOrigin()
			if x != ox || y != oy {
				t.Fatalf("HELLO-SEL at %d,%d, shell origin %d,%d", x, y, ox, oy)
			}
			if got := dragCopy(t, h, x, y, x+8, y); got != "HELLO-SEL" {
				t.Fatalf("drag of HELLO-SEL copied %q", got)
			}
			x, y = findViewCell(t, h.m.View(), "MARK-ME-NOW")
			if got := dragCopy(t, h, x+5, y, x+10, y); got != "ME-NOW" {
				t.Fatalf("drag from mid-word copied %q", got)
			}
		})
	}
}
