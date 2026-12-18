package ui

import (
	"github.com/charmbracelet/lipgloss"

	"strings"

	"github.com/charmbracelet/x/ansi"
)

const stripLegendGap = 1

type stripLegend struct {
	ok    bool
	start int
	lines []string
	rows  int
	left  int
	full  bool
}

func (m model) stripInner() int {
	return max(max(1, m.width)-stripLeftPad-stripPad, 1)
}

func (m model) stripLeftWidth() int {
	inner := m.stripInner()
	logo, _, _, mid := stripCols(inner, len(m.stripInfo(stripInfo, stripRows)) > 0, len(m.stripFwds(stripFwds, stripRows)) > 0)
	if logo {
		return stripLogo + stripGap + mid
	}
	return mid
}

func (m model) stripLeftRows() int {
	rows := m.stripH()
	inner := m.stripInner()
	logo, _, _, mid := stripCols(inner, len(m.stripInfo(stripInfo, rows)) > 0, len(m.stripFwds(stripFwds, rows)) > 0)
	n := len(m.stripMiddle(mid, rows))
	if logo {
		n = max(n, len(logoRowsTint(m.cfg.UI, stripLogo, rows, rows >= 3, m.readOnly, m.logoFrame(), m.logoStreakColor())))
	}
	return min(n, rows)
}

func legendFitWidth(parts []string, inner int) string {
	s := strings.Join(parts, dimStyle.Render("    "))
	for _, gap := range []string{"    ", "   ", "  "} {
		s = strings.Join(parts, dimStyle.Render(gap))
		if ansi.StringWidth(s) <= inner {
			break
		}
	}
	return s
}

func legendWidth(parts []string, inner int) int {
	return ansi.StringWidth(legendFitWidth(parts, inner))
}

func (m model) stripRightRows() int {
	rows := m.stripH()
	inner := m.stripInner()
	info := m.stripInfo(stripInfo, rows)
	fwds := m.stripFwds(stripFwds, rows)
	_, showInfo, showFwds, _ := stripCols(inner, len(info) > 0, len(fwds) > 0)
	n := 0
	if showInfo {
		n = len(info)
	}
	if showFwds {
		n = max(n, len(fwds))
	}
	return n
}

var legendNavLabels = map[string]bool{
	"move": true, "pods": true, "containers": true, "select": true, "logs": true, "values": true, "open": true,
	"rules": true, "back": true, "cmd": true, "filter": true, "sort": true, "kube": true, "ctx": true, "ns": true,
	"kust": true, "kubectl": true, "forwards": true, "full": true, "help": true, "quit": true, "scroll": true,
	"next": true, "all ns": true, "tabs": true, "leave": true, "literal": true, "panes": true,
}

func legendLabel(part string) string {
	t := strings.TrimSpace(ansi.Strip(part))
	if i := strings.Index(t, " "); i >= 0 {
		return strings.TrimSpace(t[i+1:])
	}
	return t
}

func legendIsNav(part string) bool {
	label := legendLabel(part)
	if (label == "values" || label == "logs") && !strings.HasPrefix(strings.TrimSpace(ansi.Strip(part)), "enter ") {
		return false
	}
	if legendNavLabels[label] || strings.HasPrefix(label, "clear ") || strings.Contains(label, " · ") {
		return true
	}
	t := strings.TrimSpace(ansi.Strip(part))
	return strings.Contains(t, "READ-ONLY")
}

func splitLegend(parts []string) (nav, actions []string) {
	for _, p := range parts {
		if legendIsNav(p) {
			nav = append(nav, p)
		} else {
			actions = append(actions, p)
		}
	}
	return nav, actions
}

func legendLabelChip() lipgloss.Style {
	bg := mixHex(th.Bg, th.Muted, 2, 5)
	if th.SelBg != "" && th.SelBg != th.Accent {
		bg = th.SelBg
	}
	return lipgloss.NewStyle().Foreground(th.Text).Background(bg)
}

func (m model) legendViewName() string {
	name := m.stage
	switch m.stage {
	case "nav":
		name = "contexts"
	case "workpods":
		name = "pods"
		if m.inContainers() {
			name = "containers"
		}
	case "res", "yaml", "view":
		name = or(m.kind, m.stage)
	case "describe":
		name = "describe"
	case "fwds":
		name = "forwards"
	case "kdir", "kust", "kout":
		name = "kustomize"
	case "kcmd":
		name = "kubectl"
	case "xray":
		name = "owner tree"
	case "helm":
		name = "helm"
	case "helmhist":
		name = "helm history"
	case "kind":
		name = "kind"
	case "kindlog":
		name = "kind logs"
	case "projects":
		name = "namespaces"
	case "contexts":
		name = "contexts"
	case "files":
		name = "kubeconfig"
	case "hdiff":
		name = "helm diff"
	case "htpl":
		name = "helm template"
	case "":
		name = "contexts"
	}
	if ansi.StringWidth(name) > 16 {
		name = clipLine(name, 16)
	}
	return name
}

func (m model) stripLegendLayout() stripLegend {
	if !m.stripped() {
		return stripLegend{}
	}
	parts, line := m.legendParts()
	if line || len(parts) == 0 {
		return stripLegend{}
	}
	base := m.stripH()
	limit := base + 1
	left := m.stripLeftRows()
	start := left + stripLegendGap
	if start+2 > limit {
		start = left
	}
	if start+2 > limit {
		return stripLegend{}
	}
	nav, actions := splitLegend(parts)
	width := max(1, m.stripLeftWidth()-stripLeftPad)
	rows := max(base, start+2)
	upper := m.legendViewName()
	inner := max(len("navigate"), ansi.StringWidth(upper))
	labelW := inner + 4
	chip := legendLabelChip()
	row := func(label string, items []string) string {
		head := chip.Render(" "+label+strings.Repeat(" ", inner-ansi.StringWidth(label))+" ") + " "
		if len(items) == 0 {
			return head
		}
		return clipLine(head+legendFitWidth(items, max(1, width-labelW)), width)
	}
	return stripLegend{ok: true, start: start, lines: []string{row(upper, actions), row("navigate", nav)}, rows: rows, left: m.stripLeftWidth()}
}

func (m model) stripRows() int {
	if l := m.stripLegendLayout(); l.ok {
		return l.rows
	}
	return m.stripH()
}

func (m model) legendRows() int {
	if m.stripLegendLayout().ok {
		return 0
	}
	return 1
}

func (m model) legendBelow() string {
	if m.stripLegendLayout().ok {
		return ""
	}
	return m.legend()
}

func joinStripLegend(strip string, l stripLegend, width int) string {
	lines := strings.Split(strip, "\n")
	for len(lines) < l.rows {
		lines = append(lines, "")
	}
	lines = lines[:l.rows]
	cut := stripLeftPad + l.left
	for i, text := range l.lines {
		r := l.start + i
		if r >= len(lines) {
			break
		}
		left := strings.Repeat(" ", stripLeftPad) + text
		if strings.TrimSpace(text) == "" {
			left = ""
		}
		left = padVisual(left, cut)
		right := ""
		if ansi.StringWidth(lines[r]) > cut {
			right = ansi.Cut(lines[r], cut, ansi.StringWidth(lines[r]))
		}
		lines[r] = padVisual(left+right, width)
	}
	return strings.Join(lines, "\n")
}
