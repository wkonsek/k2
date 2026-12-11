package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func clickRow(t *testing.T, m model, x, y int) model {
	t.Helper()
	m = sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionPress)
	return sendMouse(t, m, x, y, tea.MouseButtonLeft, tea.MouseActionRelease)
}

func viewRowWith(m model, name string) int {
	r := m.paneHitRects()[m.logID]
	ox, _, _, _ := m.contentOrigin(m.logID)
	for i, l := range strings.Split(ansi.Strip(m.View()), "\n") {
		if i <= r.Y || i >= r.Y+r.H-1 {
			continue
		}
		if ansi.StringWidth(l) > ox {
			l = string([]rune(l)[min(ox-1, len([]rune(l))):])
		}
		body := strings.TrimLeft(l, "┃│ ")
		if strings.HasPrefix(body, name+" ") || strings.TrimSpace(body) == name {
			return i
		}
	}
	return -1
}

func assertClickSelects(t *testing.T, m model, label string, names []string) {
	t.Helper()
	ox, _, _, _ := m.contentOrigin(m.logID)
	for _, name := range names {
		y := viewRowWith(m, name)
		if y < 0 {
			t.Fatalf("%s: %s not on screen:\n%s", label, name, ansi.Strip(m.View()))
		}
		mm := clickRow(t, m, ox+4, y)
		it, ok := mm.content.SelectedItem().(item)
		got := it.id
		title := strings.TrimSpace(ansi.Strip(it.title))
		if !ok || !(got == name || strings.HasSuffix(got, "/"+name) || title == name || strings.HasPrefix(title, name+" ")) {
			t.Errorf("%s: click on %s at row %d selected %q (index %d)", label, name, y, got, mm.content.Index())
		}
	}
}

func secretsClickModel(t *testing.T, pos string) model {
	t.Helper()
	c := &secretCluster{data: map[string]map[string]string{}}
	for _, n := range []string{"alpha", "bravo", "root-secret", "delta", "echo", "schema-cert-pass", "golf", "hotel"} {
		c.data[n] = map[string]string{"k": "v"}
	}
	cfg := testEnv(t)
	cfg.UI.SidebarPosition = pos
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = settle(t, next.(model), cmd)
	return resize(t, m, 140, 40)
}

var clickSecretNames = []string{"alpha", "root-secret", "echo", "schema-cert-pass", "hotel"}

func TestClickSelectsSecretRow(t *testing.T) {
	for _, pos := range []string{"bottom", "left", "right", "top"} {
		m := secretsClickModel(t, pos)
		assertClickSelects(t, m, "single "+pos, clickSecretNames)

		next, cmd := m.split(false)
		m = settle(t, next.(model), cmd)
		next, cmd = m.openResource("secrets")
		m = settle(t, next.(model), cmd)
		m = resize(t, m, 140, 40)
		_, oy, _, _ := m.contentOrigin(m.logID)
		if oy < 5 {
			t.Fatalf("%s: stacked pane origin y %d", pos, oy)
		}
		assertClickSelects(t, m, "stacked "+pos, clickSecretNames)

		m = secretsClickModel(t, pos)
		next, cmd = m.split(true)
		m = settle(t, next.(model), cmd)
		next, cmd = m.openResource("secrets")
		m = settle(t, next.(model), cmd)
		m = resize(t, m, 140, 40)
		assertClickSelects(t, m, "side by side "+pos, clickSecretNames)
	}
}

func TestClickSelectsRowWhileFiltering(t *testing.T) {
	m := secretsClickModel(t, "bottom")
	next, cmd := m.split(false)
	m = settle(t, next.(model), cmd)
	next, cmd = m.openResource("secrets")
	m = settle(t, next.(model), cmd)
	m = resize(t, m, 140, 40)
	m = pressSettle(t, m, "/")
	if !strings.Contains(ansi.Strip(m.View()), "Filter:") {
		t.Fatalf("filter input not shown:\n%s", ansi.Strip(m.View()))
	}
	assertClickSelects(t, m, "filter open", clickSecretNames)
	m = pressSettle(t, m, "e")
	assertClickSelects(t, m, "filtering", []string{"echo", "root-secret", "schema-cert-pass"})
	m = pressSettle(t, m, "enter")
	assertClickSelects(t, m, "filter applied", []string{"echo", "root-secret", "schema-cert-pass"})
}

func TestClickSelectsKustomizeDirRow(t *testing.T) {
	m := newTestModel(t, testEnv(t), describeCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m = resize(t, m, 140, 40)
	m = open(t, m, "kust")
	if m.stage != "kdir" || !m.content.ShowTitle() {
		t.Fatalf("stage %s", m.stage)
	}
	assertClickSelects(t, m, "kustomize dir", []string{"..", "actions.go", "alert.go"})
}
