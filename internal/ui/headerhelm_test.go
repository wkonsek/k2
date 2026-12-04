package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"k2/internal/config"
)

func TestHeaderShowsHelm(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.SidebarPosition = "top"
	m := newTestModel(t, cfg, nil)
	row := ansi.Strip(strings.Join(m.stripMenu(200), "\n"))
	k, h := strings.Index(row, "Kustomize"), strings.Index(row, "Helm")
	if h < 0 || k < 0 || h < k || strings.Count(row, "\n") != 0 || !strings.Contains(row, " K ") || !strings.Contains(row, " H ") {
		t.Fatalf("wide row %q", row)
	}
	for _, line := range m.stripMenu(24) {
		if w := ansi.StringWidth(line); w > 24 {
			t.Fatalf("narrow line %d wide: %q", w, ansi.Strip(line))
		}
	}
	if !strings.Contains(ansi.Strip(strings.Join(m.stripMenu(24), "\n")), "Helm") {
		t.Fatal("narrow lost Helm")
	}
	if !strings.Contains(ansi.Strip(m.sidebarBody(26, 40)), "H  Helm") {
		t.Fatal("sidebar lacks Helm")
	}

	cfg = testEnv(t)
	cfg.Keys.Helm = config.Binding{"ctrl+h"}
	m = newTestModel(t, cfg, nil)
	menu := ansi.Strip(strings.Join(m.stripMenu(200), " "))
	if !strings.Contains(ansi.Strip(m.sidebarBody(26, 40)), "Helm") || !strings.Contains(menu, "Helm") || !strings.Contains(menu, "^h") && !strings.Contains(menu, "ctrl+h") {
		t.Fatalf("rebound: %q", menu)
	}
}
