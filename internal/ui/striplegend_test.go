package ui

import (
	"github.com/charmbracelet/lipgloss"

	"strings"
	"testing"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/x/ansi"
)

func legendStripModel(t *testing.T, pos string, w int, token string) model {
	t.Helper()
	m := placedModel(t, pos, w, 40)
	m.context = "orchard-lab"
	n := now()
	switch token {
	case "ok":
		m.tok = tokenState{ctx: infoKey(m.kubeconfig, m.context), life: kube.TokenLife{Known: true, Start: n.Add(-time.Hour), End: n.Add(23 * time.Hour)}, at: n, seen: n}
	case "expired":
		m.tok = tokenState{ctx: infoKey(m.kubeconfig, m.context), life: kube.TokenLife{Known: true, Expired: true, Start: n.Add(-2 * time.Hour), End: n.Add(-time.Hour)}, at: n, seen: n}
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

func TestStripLegendTwoRows(t *testing.T) {
	for _, pos := range []string{"bottom", "top"} {
		for _, stage := range []string{"nav", "workpods"} {
			for _, token := range []string{"", "ok", "expired"} {
				m := legendStripModel(t, pos, 240, token)
				m.stage = stage
				m.refit()
				if !m.stripLegendLayout().ok {
					t.Fatalf("%s %s token=%q: legend not placed in the strip", pos, stage, token)
				}
				lines := viewLines(m)
				if len(lines) != 40 {
					t.Fatalf("%s %s token=%q: %d lines", pos, stage, token, len(lines))
				}
				label := "home"
				if stage == "workpods" {
					label = "pods"
				}
				nav := legendLineAt(lines, "navigate")
				act := nav - 1
				if nav < 1 || !strings.HasPrefix(strings.TrimSpace(lines[act]), label) {
					t.Fatalf("%s %s token=%q: actions at %d, navigate at %d\n%s", pos, stage, token, act, nav, strings.Join(lines, "\n"))
				}
				chips := legendLineAt(lines, "Kubeconfig")
				if chips < 0 || act != chips+2 {
					t.Fatalf("%s %s token=%q: chips at %d, actions at %d, want one row between\n%s", pos, stage, token, chips, act, strings.Join(lines, "\n"))
				}
				if strings.Index(lines[act], label) != strings.Index(lines[nav], "navigate") {
					t.Fatalf("labels not aligned:\n%s\n%s", lines[act], lines[nav])
				}
				if strings.Index(lines[act], label) != 1 {
					t.Fatalf("upper label at %d, want 1", strings.Index(lines[act], label))
				}
				if stage == "workpods" {
					if !strings.Contains(lines[act], "d describe") || strings.Contains(lines[act], "move") {
						t.Fatalf("actions row: %q", lines[act])
					}
					if !strings.Contains(lines[nav], "move") || strings.Contains(lines[nav], "describe") {
						t.Fatalf("navigate row: %q", lines[nav])
					}
				}
				if token == "expired" && !strings.Contains(strings.Join(lines, "\n"), ":login") {
					t.Fatalf("login hint lost:\n%s", strings.Join(lines, "\n"))
				}
				if token != "" && !strings.Contains(strings.Join(lines, "\n"), "token") {
					t.Fatalf("token row lost:\n%s", strings.Join(lines, "\n"))
				}
				if !strings.Contains(strings.Join(lines, "\n"), "8080 → 80") {
					t.Fatalf("forward lost:\n%s", strings.Join(lines, "\n"))
				}
				if pos == "bottom" && nav != len(lines)-1 {
					t.Fatalf("bottom: navigate row at %d, last line %d", nav, len(lines)-1)
				}
				if m.stripRows()+m.legendRows() != m.stripH()+1 {
					t.Fatalf("%s %s: header %d rows, want %d", pos, stage, m.stripRows()+m.legendRows(), m.stripH()+1)
				}
			}
		}
	}
}

func TestStripLegendNarrowFallback(t *testing.T) {
	for _, w := range []int{110, 90, 70} {
		m := legendStripModel(t, "bottom", w, "ok")
		if m.stripLegendLayout().ok {
			t.Fatalf("width %d: narrow strip should keep the legend below", w)
		}
		lines := viewLines(m)
		if !strings.Contains(lines[len(lines)-1], "enter pods") {
			t.Fatalf("width %d: legend is not on the last line:\n%s", w, strings.Join(lines, "\n"))
		}
		if m.stripRows() != m.stripH() {
			t.Fatalf("width %d: strip grew without the legend", w)
		}
	}
}

func TestStripLegendLeavesPrefixLegendBelow(t *testing.T) {
	m := legendStripModel(t, "bottom", 240, "ok")
	m.prefixOn = true
	if m.stripLegendLayout().ok {
		t.Fatal("prefix legend should stay on its own line")
	}
	lines := viewLines(m)
	if !strings.Contains(lines[len(lines)-1], "prefix") {
		t.Fatalf("prefix legend not last:\n%s", strings.Join(lines, "\n"))
	}
}

func TestSplitLegendGroups(t *testing.T) {
	m := placedModel(t, "bottom", 240, 40)
	m.stage = "workpods"
	parts, _ := m.legendParts()
	nav, actions := splitLegend(parts)
	if len(actions) == 0 || len(nav) == 0 || len(nav)+len(actions) != len(parts) {
		t.Fatalf("nav %d actions %d parts %d", len(nav), len(actions), len(parts))
	}
	for _, p := range actions {
		if strings.Contains(ansi.Strip(p), "quit") {
			t.Fatalf("quit is an action: %q", ansi.Strip(p))
		}
	}
}

func TestLegendViewName(t *testing.T) {
	m := placedModel(t, "bottom", 240, 40)
	m.stage = "nav"
	if got := m.legendViewName(); got != "home" {
		t.Fatalf("nav label %q", got)
	}
	m.stage, m.kind = "res", "secrets"
	if got := m.legendViewName(); got != "secrets" {
		t.Fatalf("secrets label %q", got)
	}
	m.kind = "veryLongCustomResourcePluralName"
	if got := m.legendViewName(); ansi.StringWidth(got) > 16 || !strings.HasSuffix(got, "…") {
		t.Fatalf("long label %q", got)
	}
}

func TestLegendViewNamesByStage(t *testing.T) {
	for _, c := range []struct{ stage, kind, want string }{
		{"nav", "", "home"}, {"", "", "home"}, {"contexts", "", "contexts"}, {"workpods", "", "pods"},
		{"res", "secrets", "secrets"}, {"res", "deployments", "deployments"}, {"logs", "", "logs"},
		{"describe", "", "describe"}, {"yaml", "configmaps", "configmaps"}, {"fwds", "", "forwards"},
		{"helm", "", "helm"}, {"kind", "", "kind"}, {"xray", "", "owner tree"}, {"pulse", "", "pulse"},
		{"projects", "", "namespaces"}, {"files", "", "kubeconfig"},
	} {
		m := placedModel(t, "bottom", 240, 40)
		m.stage, m.kind = c.stage, c.kind
		if got := m.legendViewName(); got != c.want {
			t.Errorf("stage %q kind %q: label %q, want %q", c.stage, c.kind, got, c.want)
		}
	}
}

func TestLegendLabelsUsePaneTitleStyle(t *testing.T) {
	m := legendStripModel(t, "bottom", 240, "")
	m.stage = "workpods"
	m.refit()
	l := m.stripLegendLayout()
	if !l.ok {
		t.Fatal("legend not in strip")
	}
	view := lipgloss.NewStyle().Foreground(glow(th.Accent)).Render("pods ·")
	nav := dimStyle.Render("navigate ·")
	if !strings.Contains(l.lines[0], view) {
		t.Fatalf("upper row is not the pane-title style: %q", l.lines[0])
	}
	if !strings.Contains(l.lines[1], nav) {
		t.Fatalf("lower row is not dim: %q", l.lines[1])
	}
	for _, line := range l.lines {
		if strings.Contains(line, "48;2;") || strings.Contains(line, "[48;") {
			t.Fatalf("label has a background: %q", line)
		}
	}
	up := ansi.Strip(l.lines[0])
	lo := ansi.Strip(l.lines[1])
	if strings.Index(up, "d describe") != strings.Index(lo, "↑↓ move") {
		t.Fatalf("items not aligned:\n%s\n%s", up, lo)
	}
}

func TestLegendHomeLabel(t *testing.T) {
	m := legendStripModel(t, "bottom", 240, "")
	m.stage = "nav"
	m.refit()
	if got := m.legendViewName(); got != "home" {
		t.Fatalf("home label %q", got)
	}
	lines := viewLines(m)
	nav := legendLineAt(lines, "navigate ·")
	if nav < 1 || !strings.HasPrefix(strings.TrimSpace(lines[nav-1]), "home ·") {
		t.Fatalf("home label missing:\n%s", strings.Join(lines, "\n"))
	}
}

func TestLegendViewNameContainersAndEditors(t *testing.T) {
	m := placedModel(t, "bottom", 240, 40)
	m.stage = "workpods"
	m.vs.podSel = "containers:shop/api-0"
	if got := m.legendViewName(); got != "containers" {
		t.Fatalf("containers label %q", got)
	}
	for _, c := range []struct {
		ed   *editor
		want string
	}{
		{&editor{kind: "shell"}, "shell"},
		{&editor{local: true}, "term"},
		{&editor{kind: "edit"}, "vi"},
	} {
		m := placedModel(t, "bottom", 240, 40)
		m.ed = c.ed
		if got := m.legendViewName(); got != c.want {
			t.Errorf("editor %+v: label %q, want %q", c.ed, got, c.want)
		}
	}
}

func TestLegendLabelFollowsFocusedPane(t *testing.T) {
	m := placedModel(t, "bottom", 200, 40)
	m.context = "orchard-lab"
	m.stage = "workpods"
	m.refit()
	m = press(t, m, "ctrl+a", "v")
	if len(m.panes) != 2 {
		t.Fatalf("panes %d", len(m.panes))
	}
	want := map[string]bool{}
	for i := range m.panes {
		m.focusPane(i)
		m.refit()
		want[m.legendViewName()] = true
		l := m.stripLegendLayout()
		if l.ok && !strings.HasPrefix(strings.TrimSpace(ansi.Strip(l.lines[0])), m.legendViewName()+" ·") {
			t.Fatalf("focus %d: row %q, label %q", i, ansi.Strip(l.lines[0]), m.legendViewName())
		}
	}
	if !want["pods"] || !want["home"] {
		t.Fatalf("focused panes labels %v, want pods and home", want)
	}
}
