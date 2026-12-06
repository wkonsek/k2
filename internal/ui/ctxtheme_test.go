package ui

import (
	"strings"
	"testing"

	"k2/internal/config"
	"k2/internal/theme"

	tea "github.com/charmbracelet/bubbletea"
)

type noopMsg struct{}

func TestContextThemeLiveSwitch(t *testing.T) {
	cfg := testEnv(t)
	cfg.Theme = "gruvbox"
	cfg.ContextThemes = []config.ContextTheme{{Context: "kind-*", Theme: "matrix"}, {Kubeconfig: "/lab/*", Theme: "dracula"}}
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	step := func() {
		next, _ := m.Update(noopMsg{})
		m = next.(model)
	}
	step()
	if th.Name != "gruvbox" || m.themeName != "gruvbox" {
		t.Fatalf("start: %s", th.Name)
	}
	m.context = "kind-kindest"
	step()
	if th.Name != "matrix" {
		t.Fatalf("kind context: %s", th.Name)
	}
	matrix, _ := theme.Lookup("matrix")
	if !strings.Contains(m.View(), stylePrefix(titleStyle)) || titleStyle.GetForeground() != matrix.Styles().Title.GetForeground() {
		t.Fatal("styles not rebuilt for matrix")
	}
	if m.cmd.PromptStyle.GetForeground() != keyStyle.GetForeground() {
		t.Fatal("inputs keep the old colors")
	}
	m.context, m.kubeconfig = "dev", "/lab/a.yaml"
	step()
	if th.Name != "dracula" {
		t.Fatalf("kubeconfig match: %s", th.Name)
	}
	m.kubeconfig = "/home/me/.kube/config"
	step()
	if th.Name != "gruvbox" {
		t.Fatalf("back to the global theme: %s", th.Name)
	}

	m.commit()
	other := m.snap()
	other.context = "kind-kindest"
	other.logID = newPaneID()
	m.panes = append(m.panes, other)
	m.focusPane(1)
	step()
	if th.Name != "matrix" {
		t.Fatalf("focused pane on kind: %s", th.Name)
	}
	m.focusPane(0)
	step()
	if th.Name != "gruvbox" {
		t.Fatalf("focus back: %s", th.Name)
	}
	var _ tea.Model = m
}

func TestContextThemeAtStart(t *testing.T) {
	cfg := testEnv(t)
	cfg.ContextThemes = []config.ContextTheme{{Context: "kind-*", Theme: "matrix"}}
	t.Setenv("KUBECONFIG", "")
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.context = "kind-a"
	m.syncTheme()
	if th.Name != "matrix" || m.themeName != "matrix" {
		t.Fatalf("%s", th.Name)
	}
	m.syncTheme()
	if th.Name != "matrix" {
		t.Fatal("unstable")
	}
}

func TestPanesKeepOwnTheme(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Theme = "nord"
	cfg.ContextThemes = []config.ContextTheme{
		{Context: "ctx-a", Theme: "matrix"},
		{Context: "ctx-b", Theme: "hacker"},
		{Context: "ctx-c", Theme: "matrix-reloaded"},
	}
	t.Setenv("KUBECONFIG", "")
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.width, m.height = 150, 40
	m.context = "ctx-a"
	m.commit()
	for _, c := range []string{"ctx-b", "ctx-c"} {
		p := m.snap()
		p.context = c
		p.logID = newPaneID()
		m.panes = append(m.panes, p)
	}
	focus := func(i int) {
		m.focusPane(i)
		m.syncTheme()
	}
	pane := func(i int, name string) string {
		pal, _ := theme.Lookup(name)
		prev := th
		useTheme(pal)
		defer useTheme(prev)
		return m.paneBlock(i, 40, 12)
	}

	focus(1)
	if th.Name != "hacker" {
		t.Fatalf("chrome theme: %s", th.Name)
	}
	first := m.themedPane(0, 40, 12)
	third := m.themedPane(2, 40, 12)
	if th.Name != "hacker" {
		t.Fatalf("theme leaked after pane render: %s", th.Name)
	}
	want0, want2 := pane(0, "matrix"), pane(2, "matrix-reloaded")
	if first != want0 || third != want2 {
		t.Fatal("unfocused panes are not drawn in their own themes")
	}
	if first == pane(0, "hacker") {
		t.Fatal("pane 1 took the focused pane's theme")
	}

	focus(0)
	if th.Name != "matrix" {
		t.Fatalf("chrome theme after focus: %s", th.Name)
	}
	if got := m.themedPane(2, 40, 12); got != want2 {
		t.Fatal("pane 3 changed with focus")
	}
	if got := m.themedPane(1, 40, 12); got != pane(1, "hacker") {
		t.Fatal("pane 2 is not drawn in hacker")
	}
	if th.Name != "matrix" {
		t.Fatalf("theme not restored: %s", th.Name)
	}
}

func TestPanesSameThemeUnchanged(t *testing.T) {
	cfg := testEnv(t)
	cfg.Theme = "nord"
	t.Setenv("KUBECONFIG", "")
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.width, m.height = 150, 40
	m.commit()
	p := m.snap()
	p.logID = newPaneID()
	m.panes = append(m.panes, p)
	m.syncTheme()
	if m.themedPane(1, 40, 12) != m.paneBlock(1, 40, 12) {
		t.Fatal("same theme must render untouched")
	}
}

func TestProdPaneKeepsMarkerAndTheme(t *testing.T) {
	trueColor(t)
	cfg := testEnv(t)
	cfg.Theme = "nord"
	cfg.Prod = []string{"ctx-prod"}
	cfg.ContextThemes = []config.ContextTheme{
		{Context: "ctx-a", Theme: "matrix"},
		{Context: "ctx-prod", Theme: "hacker"},
	}
	t.Setenv("KUBECONFIG", "")
	m := newTestModel(t, cfg, nil)
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.width, m.height = 150, 40
	m.context = "ctx-a"
	m.commit()
	p := m.snap()
	p.context = "ctx-prod"
	p.logID = newPaneID()
	m.panes = append(m.panes, p)
	m.focusPane(0)
	m.syncTheme()
	got := m.themedPane(1, 50, 12)
	if !strings.Contains(got, skull) {
		t.Fatal("prod pane lost its skull while unfocused")
	}
	hacker, _ := theme.Lookup("hacker")
	prev := th
	useTheme(hacker)
	want := m.paneBlock(1, 50, 12)
	useTheme(prev)
	if got != want {
		t.Fatal("prod pane is not drawn in its own theme")
	}
	useTheme(hacker)
	accent := stylePrefix(paneBorderStyle(false, true))
	useTheme(prev)
	if top, _, _ := strings.Cut(got, "\n"); !strings.Contains(top, accent) || strings.Contains(top, sgr(hacker.Danger)) {
		t.Fatal("prod frame must use the pane theme accent, not red")
	}
}
