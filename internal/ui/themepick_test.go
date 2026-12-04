package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"k2/internal/config"
	"k2/internal/theme"
)

func TestThemePopupSavesContext(t *testing.T) {
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	m.kubeconfig = "/kc"
	m.context = "kind-dev"
	m = pressSettle(t, m, "ctrl+t")
	if m.dlg == nil || m.dlg.act != "theme" || len(m.dlg.options) != len(theme.Names()) {
		t.Fatalf("dialog %+v", m.dlg)
	}
	if m.dlg.picked() != "matrix-reloaded" || len(m.dlg.notes) != 0 {
		t.Fatalf("cursor %q notes %v", m.dlg.picked(), m.dlg.notes)
	}
	if strings.Contains(ansi.Strip(m.View()), "arctic") {
		t.Fatal("theme popup still shows descriptions")
	}
	for m.dlg.picked() != "dracula" {
		m = press(t, m, "down")
	}
	m = pressSettle(t, m, "enter")
	if m.dlg != nil || m.themeName != "dracula" || m.cfg.ThemeFor("/kc", "kind-dev") != "dracula" {
		t.Fatalf("theme %s for %s dlg %v", m.themeName, m.cfg.ThemeFor("/kc", "kind-dev"), m.dlg != nil)
	}
	b, err := os.ReadFile(config.Path())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "kind-dev") || !strings.Contains(string(b), "dracula") {
		t.Fatalf("config:\n%s", b)
	}
	c, w := config.Parse(b)
	if len(w) != 0 || c.ThemeFor("/kc", "kind-dev") != "dracula" {
		t.Fatalf("parsed %+v %v", c.ContextThemes, w)
	}

	m = pressSettle(t, m, "ctrl+t", "enter")
	if len(m.cfg.ContextThemes) != 1 {
		t.Fatalf("duplicate rules %+v", m.cfg.ContextThemes)
	}
	b, _ = os.ReadFile(config.Path())
	if strings.Count(string(b), "kind-dev") != 1 {
		t.Fatalf("file duplicated:\n%s", b)
	}

	m.context = ""
	m = pressSettle(t, m, "ctrl+t")
	if m.dlg != nil || !strings.Contains(m.status, "context") {
		t.Fatalf("no context: dlg %v status %q", m.dlg != nil, m.status)
	}
}

func TestThemePopupPreviews(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context = "/kc", "kind-dev"
	m = pressSettle(t, m, "ctrl+t", "down")
	if m.themeName != "nord-dark-contrast" || th.Name != "nord-dark-contrast" {
		t.Fatalf("no preview: %s %s", m.themeName, th.Name)
	}
	m = pressSettle(t, m, "esc")
	if m.dlg != nil || m.themeName != "matrix-reloaded" || th.Name != "matrix-reloaded" || len(m.cfg.ContextThemes) != 0 {
		t.Fatalf("not restored: %s %s %+v", m.themeName, th.Name, m.cfg.ContextThemes)
	}
}

func TestThemeCommand(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-dev"
	m = open(t, m, "theme")
	if m.dlg == nil || m.dlg.act != "theme" {
		t.Fatalf("dlg %+v status %q", m.dlg, m.status)
	}
}

func boxHasRow(box, name string) bool {
	for _, line := range strings.Split(box, "\n") {
		row := strings.Trim(line, "│▎ ▸\t")
		if row == name {
			return true
		}
	}
	return false
}

func TestThemePopupScrollsInAShortPane(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-dev"
	m.height = 14
	m = press(t, m, "ctrl+t")
	names := theme.Names()
	box := ansi.Strip(m.dialogBox(40))
	if strings.Contains(box, "arctic") || boxHasRow(box, names[0]) || !boxHasRow(box, "matrix-reloaded") {
		t.Fatalf("box:\n%s", box)
	}
	m.dlg.idx = len(names) - 1
	box = ansi.Strip(m.dialogBox(40))
	if !boxHasRow(box, names[len(names)-1]) || boxHasRow(box, names[0]) {
		t.Fatalf("scrolled box:\n%s", box)
	}
}

func TestThemePopupBackgroundSwitch(t *testing.T) {
	defer useTheme(theme.Nord())
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context = "/kc", "kind-dev"
	m = pressSettle(t, m, "ctrl+t")
	if m.paintBg || !strings.Contains(ansi.Strip(m.View()), "background: transparent") {
		t.Fatalf("start painted %v", m.paintBg)
	}
	plain := m.View()
	m = pressSettle(t, m, "b")
	if !m.paintBg || m.dlg == nil || !strings.Contains(ansi.Strip(m.View()), "background: theme") {
		t.Fatalf("not switched: paint %v dlg %v", m.paintBg, m.dlg != nil)
	}
	if m.View() == plain {
		t.Fatal("view did not change")
	}
	for m.dlg.picked() != "solarized-light" {
		m = press(t, m, "down")
	}
	if !m.paintBg || th.Name != "solarized-light" {
		t.Fatalf("light preview paint %v %s", m.paintBg, th.Name)
	}
	m = pressSettle(t, m, "b")
	if m.paintBg || !strings.Contains(ansi.Strip(m.View()), "background: transparent") {
		t.Fatal("light theme did not go transparent")
	}
	m = pressSettle(t, m, "b", "up")
	if !m.paintBg || th.Light {
		t.Fatalf("dark preview after switch: paint %v %s", m.paintBg, th.Name)
	}
	m = pressSettle(t, m, "esc")
	if m.dlg != nil || m.paintBg || m.themeName != "matrix-reloaded" || m.cfg.UI.BackgroundSet {
		t.Fatalf("not reverted: paint %v theme %s cfg %+v", m.paintBg, m.themeName, m.cfg.UI.Background)
	}
	if _, err := os.Stat(config.Path()); err == nil {
		t.Fatal("esc wrote the config")
	}
}

func TestThemePopupSavesBackground(t *testing.T) {
	defer useTheme(theme.Nord())
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context = "/kc", "kind-dev"
	m = pressSettle(t, m, "ctrl+t", "down", "b", "enter")
	if m.dlg != nil || !m.paintBg || m.themeName != "nord-dark-contrast" || m.cfg.UI.Background != "theme" {
		t.Fatalf("paint %v theme %s bg %s", m.paintBg, m.themeName, m.cfg.UI.Background)
	}
	b, err := os.ReadFile(config.Path())
	if err != nil {
		t.Fatal(err)
	}
	c, w := config.Parse(b)
	if len(w) != 0 || c.UI.Background != "theme" || c.ThemeFor("/kc", "kind-dev") != "nord-dark-contrast" {
		t.Fatalf("config:\n%s", b)
	}

	cfg.UI, cfg.ContextThemes = c.UI, c.ContextThemes
	again := initialModel(Options{Runner: m.run, Config: &cfg})
	again.kubeconfig, again.context = "/kc", "kind-dev"
	if !again.paintBg {
		t.Fatal("saved background not used")
	}

	m = pressSettle(t, m, "ctrl+t", "enter")
	if !m.paintBg {
		t.Fatal("enter without switching dropped the background")
	}
	m = pressSettle(t, m, "ctrl+t", "b", "esc")
	if !m.paintBg || m.cfg.UI.Background != "theme" {
		t.Fatal("esc did not restore the saved background")
	}
}

func TestThemePopupStartsFromConfig(t *testing.T) {
	defer useTheme(theme.Nord())
	cfg := testEnv(t)
	cfg.UI.Background, cfg.UI.BackgroundSet = "theme", true
	m := newTestModel(t, cfg, nil)
	m.context = "kind-dev"
	m = pressSettle(t, m, "ctrl+t")
	if !m.paintBg || !strings.Contains(ansi.Strip(m.View()), "background: theme") {
		t.Fatal("config background not shown")
	}
	m = pressSettle(t, m, "b")
	if m.paintBg {
		t.Fatal("b did not switch off")
	}
}

func TestBackgroundKeyStillTypesInInputs(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.context = "kind-dev"
	m.dlg = m.newDialog("rename_tab", "rename", "", "", "").withField("", "", "")
	m = press(t, m, "b")
	if m.dlg == nil || m.dlg.input.Value() != "b" || m.paintBg {
		t.Fatalf("input %q paint %v", m.dlg.input.Value(), m.paintBg)
	}
}
