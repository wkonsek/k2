package ui

import (
	"fmt"
	"strconv"
	"strings"

	"k2/internal/config"
	"k2/internal/forward"
	"k2/internal/kube"
	"k2/internal/layout"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func (m model) panel(focused bool, width int) lipgloss.Style {
	border := th.Muted
	if focused {
		border = m.accent()
	}
	_, _, panelH := m.layout()
	return lipgloss.NewStyle().
		Width(width).
		Height(panelH-2).
		Padding(1, 1).
		Border(m.frameBorder(focused)).
		BorderForeground(border)
}

func (m model) sidebarBody(boxW, height int) string {
	inner := boxW
	if inner < 10 {
		inner = 10
	}
	dock := m.fwdDock(inner)
	info := m.infoBlock(inner)
	if m.sideRight() {
		info = rightBlock(info, inner)
	}
	body := func(level int, withInfo bool) string {
		var b strings.Builder
		b.WriteString(m.mark(inner, level))
		b.WriteString(m.identityBlock(inner))
		b.WriteString(m.menuBlock(inner))
		if withInfo && info != "" {
			b.WriteString("\n")
			b.WriteString(info)
		}
		return b.String()
	}
	fits := func(s string) bool { return lineCount(s)+lineCount(dock) <= height }
	var top string
	for _, level := range []int{2, 1, 0} {
		if top = body(level, true); fits(top) {
			break
		}
		if top = body(level, false); fits(top) {
			break
		}
	}
	if dock == "" {
		lines := strings.Split(strings.TrimRight(top, "\n"), "\n")
		if len(lines) > height {
			lines = lines[:height]
		}
		return m.sideAlign(strings.Join(lines, "\n"), boxW)
	}
	return m.sideAlign(pinBottom(top, dock, height), boxW)
}

func (m model) sideRight() bool {
	return m.cfg.UI.SidebarPosition == "right"
}

func (m model) sideAlign(s string, width int) string {
	if !m.sideRight() {
		return s
	}
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		lines[i] = flushRight(line, width)
	}
	return strings.Join(lines, "\n")
}

func flushRight(s string, width int) string {
	if s == "" || width < 1 {
		return s
	}
	s = clipLine(s, width)
	if w := ansi.StringWidth(s); w < width {
		s = strings.Repeat(" ", width-w) + s
	}
	return s
}

func rightBlock(s string, width int) string {
	if s == "" {
		return s
	}
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	wide := 0
	for _, line := range lines {
		wide = max(wide, ansi.StringWidth(clipLine(line, width)))
	}
	for i, line := range lines {
		lines[i] = flushRight(padPlain(line, wide), width)
	}
	return strings.Join(lines, "\n") + "\n"
}

func lineCount(s string) int {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func (m model) menuBlock(inner int) string {
	var b strings.Builder
	chip := headerKeyChip()
	for _, raw := range m.nav.Items() {
		n := raw.(navItem)
		key := navKey(n)
		keyW := ansi.StringWidth(key)
		var line string
		if m.sideRight() {
			room := max(1, inner-keyW-1)
			line = clipLine(dimStyle.Render(n.title), room) + " " + chip.Render(key)
		} else {
			line = chip.Render(key) + dimStyle.Render(" "+n.title)
		}
		b.WriteString(clipLine(line, inner) + "\n")
	}
	return b.String()
}

func (m model) fwdDock(inner int) string {
	if len(m.forwards) == 0 {
		return ""
	}
	rows := []string{dimStyle.Render("forwards")}
	shown := 0
	for _, f := range m.forwards {
		if shown >= m.cfg.UI.ForwardDockRows {
			rows = append(rows, dimStyle.Render(fmt.Sprintf("+%d", len(m.forwards)-shown)))
			break
		}
		dot := okStyle.Render(markSquare)
		if !forward.Up(f) {
			dot = errStyle.Render(markSquare)
		}
		room := max(1, inner-2)
		ports := m.fitFwd(fwdPorts(f), room)
		name := m.fitFwd(fwdName(f), room)
		if m.sideRight() {
			rows = append(rows, itemStyle.Render(ports+" ")+dot, dimStyle.Render(name+"  "))
		} else {
			rows = append(rows, dot+itemStyle.Render(" "+ports), dimStyle.Render("  "+name))
		}
		shown++
	}
	return strings.Join(rows, "\n")
}

func pinBottom(top, bottom string, height int) string {
	if height < 1 {
		height = 1
	}
	topLines := strings.Split(strings.TrimRight(top, "\n"), "\n")
	botLines := strings.Split(strings.TrimRight(bottom, "\n"), "\n")
	if len(botLines) >= height {
		return strings.Join(botLines[len(botLines)-height:], "\n")
	}
	room := height - len(botLines)
	if len(topLines) > room {
		topLines = topLines[:room]
	}
	for len(topLines) < room {
		topLines = append(topLines, "")
	}
	return strings.Join(append(topLines, botLines...), "\n")
}

func (m model) ctxLabel() (string, lipgloss.Style) {
	if m.localView() {
		return "local · kind", titleStyle
	}
	ctx := or(m.context, "no context")
	style := titleStyle
	if m.context == "" {
		style = dimStyle
	}
	warn := false
	if m.dangerous() && m.context != "" {
		ctx = skull + " " + ctx
		style = errStyle
		if c := m.paneStrip(m.focus); c != "" {
			style = lipgloss.NewStyle().Foreground(c).Bold(true)
		}
		warn = true
	}
	if m.goneReason() != "" {
		style = errStyle
		warn = true
	}
	if !warn && m.context != "" {
		if c := m.paneStrip(m.focus); c != "" {
			style = lipgloss.NewStyle().Foreground(c).Bold(true)
		}
	}
	return ctx, style
}

func (m model) identityBlock(inner int) string {
	ctx, ctxStyle := m.ctxLabel()
	var b strings.Builder
	line := func(s string) { b.WriteString(clipLine(s, inner) + "\n") }
	dot, pad := m.contextHealthDot(), ansi.StringWidth(healthMark)+1
	for i, part := range wrapText(ctx, max(1, inner-pad)) {
		if i == 0 {
			line(dot + " " + ctxStyle.Render(part))
			continue
		}
		line(strings.Repeat(" ", pad) + ctxStyle.Render(part))
	}
	if m.kubeconfig != "" && !m.localView() {
		for _, part := range wrapText(config.HomePath(m.kubeconfig), inner) {
			line(dimStyle.Render(part))
		}
	}
	if m.localView() {
		line("")
		return b.String()
	}
	if why := m.goneReason(); why != "" {
		line(errStyle.Render(why))
		line(dimStyle.Render(m.goneHint()))
		line("")
		return b.String()
	}
	ns := or(m.namespace, "all namespaces")
	for _, part := range wrapText(ns, inner) {
		line(itemStyle.Render(part))
	}
	line("")
	return b.String()
}

func (m model) paneView() string {
	switch m.stage {
	case "nav":
		return "home"
	case "logs":
		return logLabel(m.logPod)
	case "workpods":
		if ns, pod, ok := parseContainerSel(m.vs.podSel); ok {
			return containersLabel(ns, pod, len(m.content.Items()))
		}
		return scopeLabel(m.namespace, "pods")
	case "res", "yaml", "view":
		label := or(m.subject, or(m.kind, m.stage))
		if tag := secretTag(m.stage, m.vs, m.subject, m.kind); tag != "" {
			label += " · " + tag
		}
		if (m.stage == "yaml" || m.stage == "view") && m.vs.watchOn {
			label += " · watching"
		}
		return label
	case "describe":
		label := "describe " + m.subject
		if m.vs.watchOn {
			label += " · watching"
		}
		return label
	case "fwds":
		return "forwards"
	case "kdir", "kust":
		return "kustomize"
	case "kcmd":
		return "kubectl"
	case "kout":
		return or(m.subject, "kustomize")
	case "xray":
		return "owner tree"
	case "helm":
		return "helm releases"
	case "kind":
		return "kind clusters"
	case "kindlog":
		return "kind logs"
	case "pulse":
		return pulseTitle(m.namespace)
	case "mlogs":
		return m.mlogTitle()
	case "projects":
		return "namespace"
	case "contexts":
		return "context"
	case "files":
		return "kubeconfig"
	default:
		if m.stage == "" {
			return "home"
		}
		return m.stage
	}
}

func pair(k, v string) string {
	return keyStyle.Render(k) + " " + dimStyle.Render(v)
}

func (m model) legendLeftPad() int {
	if !m.zoom && m.cfg.UI.SidebarPosition == "left" {
		return stripPad
	}
	if m.stripped() {
		return stripLeftPad
	}
	return 0
}

func fitLegend(parts []string, width, leftPad int) string {
	if len(parts) == 0 {
		return ""
	}
	if width < 1 {
		width = 1
	}
	if leftPad < 0 {
		leftPad = 0
	}
	inner := max(width-leftPad-stripPad, 1)
	s := strings.Join(parts, dimStyle.Render("    "))
	for _, gap := range []string{"    ", "   ", "  "} {
		s = strings.Join(parts, dimStyle.Render(gap))
		if ansi.StringWidth(s) <= inner {
			break
		}
	}
	s = clipLine(s, inner)
	return padVisual(strings.Repeat(" ", leftPad)+s, width)
}

func (m model) legendLine(parts []string) string {
	return fitLegend(parts, max(1, m.width), m.legendLeftPad())
}

func (m model) zoomLegendKey() string {
	k := m.cfg.Keys
	if m.ed.kind == "shell" && !m.cfg.UI.ShellBareZoom {
		return k.Prefix.Short() + " " + k.Fullscreen.Short()
	}
	return k.Fullscreen.Short()
}

func (m model) legend() string {
	parts, line := m.legendParts()
	if line {
		return parts[0]
	}
	return m.legendLine(parts)
}

func (m model) legendParts() ([]string, bool) {
	k := m.cfg.Keys
	if m.prefixOn {
		return []string{m.prefixLegend()}, true
	}
	if m.repeatOn {
		return []string{m.repeatLegend()}, true
	}
	if m.ed.live() {
		p := k.Prefix.Short()
		head := keyStyle.Render(m.ed.tool()) + " " + dimStyle.Render("· "+p+" k2")
		if m.zoom && m.ed.kind == "shell" && !m.showTabBar() {
			head += " " + dimStyle.Render("·") + " " + lipgloss.NewStyle().Foreground(th.Accent).Bold(true).Render("zoom")
		}
		parts := []string{
			head,
			pair("^←→↑↓", "panes"),
			pair(m.zoomLegendKey(), "full"),
			pair(k.ClosePane.PaneShort(k.Prefix), "close"),
			pair(p+" "+k.Quit.Label(), "quit"),
			pair(p+" "+p, "literal"),
		}
		if m.ed.kind == "shell" {
			parts = append(parts[:2], append([]string{pair(k.ViewBack.Short(), "leave")}, parts[2:]...)...)
		}
		return parts, false
	}
	parts := []string{
		pair("↑↓", "move"),
		pair(k.Select.Label(), "select"),
	}
	if m.stage == "nav" {
		parts = []string{pair(k.Select.Label(), "pods")}
	} else if m.inContainers() {
		parts[1] = pair(k.Select.Label(), "logs")
	} else if m.stage == "workpods" {
		parts[1] = pair(k.Select.Label(), "containers")
	}
	backKeys, backWhat := k.Back.Short(), m.backLegend()
	if m.canClearMarks() {
		backKeys, backWhat = m.clearKeys(), fmt.Sprintf("clear %d", m.markCount())
	}
	back, cmd := pair(backKeys, backWhat), pair(k.Command.Short(), "cmd")
	if m.stage == "nav" {
		parts = append(parts, pair(k.Kubeconfig.Short(), "kube"), pair(k.Context.Short(), "ctx"), pair(k.Namespace.Short(), "ns"), pair(k.Kustomize.Short(), "kust"), pair(k.Kubectl.Short(), "kubectl"), pair(k.Forwards.Short(), "forwards"), cmd)
	} else {
		parts = append(parts, back, cmd)
	}
	if m.readOnly {
		parts = append([]string{warnStyle.Render(lockIcon + " READ-ONLY")}, parts...)
	}
	if m.inContainers() {
		parts = append(parts, pair(k.Previous.Short(), "previous"), pair(k.Shell.Short(), "shell"), pair(podForwardKey(k), "forward"), pair(k.Describe.Short(), "describe pod"))
		parts = append(parts, m.tableLegend()...)
	} else if m.stage == "workpods" {
		parts = append(parts, pair(k.Describe.Short(), "describe"), pair(podForwardKey(k), "forward"), pair(k.Scale.Short(), "scale"), pair(k.Shell.Short(), "shell"), pair(k.SetImage.Short(), "image"), pair(k.Edit.Short(), "edit"), pair(k.Delete.Short(), "delete"),
			pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "all logs"), pair(k.Sanitize.Short(), "sanitize"), pair(k.JumpOwner.Short(), "owner"))
		parts = append(parts, m.tableLegend()...)
	} else if m.stage == "res" {
		parts = append(parts, pair(k.Describe.Short(), "describe"))
		if kube.ForwardKind(m.kind) != "" {
			parts = append(parts, pair(k.PortForward.Short(), "forward"))
		}
		parts = append(parts, m.kindLegend()...)
		parts = append(parts, pair(k.JumpOwner.Short(), "owner"), pair(k.Edit.Short(), "edit"), pair(k.Delete.Short(), "delete"))
		if kube.IsSecretKind(m.kind) {
			parts = append(parts, pair(k.Decode.Short(), "decode"), pair(k.Seal.Short(), "seal"), pair(k.CopySecret.Short(), "copy to ns"))
		}
		if kube.IsRBACKind(m.kind) {
			if len(parts) > 1 {
				parts[1] = pair(k.Select.Label(), "rules")
			}
			parts = append(parts, pair(k.Yaml.Short(), "yaml"))
		}
		parts = append(parts, m.tableLegend()...)
	} else if m.stage == "xray" {

		parts = append(parts, m.xrayFoot(), pair(k.Describe.Short(), "describe"), pair(k.Yaml.Short(), "yaml"),
			pair(k.MultiLogs.Short(), "logs"), pair(k.CopyName.Short(), "copy name"))
	} else if m.stage == "helmhist" {
		parts = append(parts, pair(keyName(k.HelmMark.Short()), "mark"), pair(k.HelmDiff.Short(), "diff"), pair(k.HelmValues.Short(), "values"), pair(k.HelmManifest.Short(), "manifest"))
		if m.helmCLI() != "" {
			parts = append(parts, pair(k.HelmRollback.Short(), "roll back to it"))
		}
	} else if m.stage == "helm" {
		parts[1] = pair(k.Select.Label(), "values")
		parts = append(parts, pair(k.HelmComputed.Short(), "computed"), pair(k.HelmManifest.Short(), "manifest"),
			pair(k.HelmNotes.Short(), "notes"), pair(k.HelmHistory.Short(), "history"), pair(k.AllNamespaces.Short(), "all ns"))
		if m.helmCLI() != "" {
			parts = append(parts, pair(k.HelmInstall.Short(), "install"), pair(k.HelmUpgrade.Short(), "upgrade"), pair(k.HelmValues.Short(), "edit values"), pair(k.HelmRollback.Short(), "rollback"), pair(k.Delete.Short(), "uninstall"))
		}
		parts = append(parts, m.tableLegend()...)
	} else if m.stage == "kind" {
		parts[1] = pair(k.Select.Label(), m.kindEnterHint())
		parts = append(parts, pair("space", "use"), pair(k.HelmInstall.Short(), "create"), pair(k.Delete.Short(), "delete"), pair(k.Edit.Short(), "charts"), pair(k.KindToggle.Short(), m.kindToggleHint()), pair(k.KindProxy.Short(), "proxy"), pair(k.Watch.Short(), "refresh"))
	} else if m.stage == "projects" {
		parts = append(parts, pair(k.Describe.Short(), "describe"), pair(k.Edit.Short(), "edit"), pair(k.Yaml.Short(), "yaml"), pair(k.Delete.Short(), "delete"), pair("/", "filter"))
	} else if m.stage == "pulse" {
		parts[1] = pair("enter", "open")
		parts = append(parts, pair("tab", "next"), pair(k.AllNamespaces.Short(), "all ns"))
	} else if m.viewing() {
		parts = append(parts, pair(m.scrollKeys(), "scroll"), pair(k.Wrap.Short(), "wrap"), pair(k.CopyMode.Short(), "copy mode"), pair(k.Vim.Short(), m.editorTool()))
		if m.helmValuesView() && m.helmCLI() != "" {
			parts = append(parts, pair(k.HelmValues.Short(), "edit"))
		}
		if m.kustDiff() {
			parts = append(parts, pair(k.Apply.Short(), "apply"))
		}
		if m.sealPreview() {
			parts = append(parts, pair(k.SealSave.Short(), "save"), pair(k.CopyAll.Short(), "copy"), pair(k.Apply.Short(), "apply"))
		}
		if m.stage == "logs" {
			parts = append(parts, pair(k.LogMark.Short(), "mark"), pair(k.Previous.Short(), "previous"), pair(k.Log30.Short(), "30m"), pair(k.Log60.Short(), "60m"))
		}
		if watchable(m.stage, m.vs) {
			parts = append(parts, pair(k.Watch.Short(), m.watchLegend()))
		}
		if m.secretCycles() {
			parts = append(parts, pair(k.Decode.Short(), m.secretLegend()))
		}
		if m.secretMode() != "" {
			parts = append(parts, pair(k.Seal.Short(), "seal"))
		}
		if m.stage == "mlogs" {
			parts = append(parts, pair(k.LogMark.Short(), "mark"), pair(k.LogFilter.Short(), "filter"))
		}
	} else if m.stage == "rbac" {
		parts = []string{pair("↑↓", "move"), back, pair(k.Yaml.Short(), "yaml")}
	} else if m.stage == "kcmd" {
		parts = append(parts, pair(k.Complete.Short(), "complete"), pair("↑↓", "history"), pair(k.Output.Short(), "output"), pair(k.JQ.Short(), "jq"))
	} else if m.stage == "kdir" || m.stage == "kust" {
		parts = append(parts, pair(k.Apply.Short(), "apply"), pair(k.KustomizeDelete.Short(), "delete"), pair(k.Diff.Short(), "diff"), pair(k.Edit.Short(), m.editorTool()), pair(k.KustomizePath.Short(), "path"), pair(k.OpenFolder.Short(), m.folderApp()))
	} else if m.stage == "fwds" {
		parts = append(parts, pair(k.Delete.Short(), "delete"), pair(k.DeleteAll.Short(), "delete all"))
	} else if m.stage == "files" {
		parts = append(parts, pair(k.Login.Short(), "login"), pair(k.KubeconfigRefresh.Short(), "recheck"), pair(k.Delete.Short(), "delete"), pair("/", "filter"))
	} else if m.stage != "nav" && m.stage != "logs" && m.stage != "yaml" {
		parts = append(parts, pair("/", "filter"))
	}
	if len(m.tabIDs()) > 1 && !m.zoom {
		parts = append(parts, pair(k.ClosePane.PaneShort(k.Prefix), "close"))
	}
	if len(m.tabs) > 1 && !m.zoom {
		tabs := k.PrevTab.PaneShort(k.Prefix) + "/" + k.NextTab.PaneShort(k.Prefix)
		if a, b := k.PrefixedFor("prev_tab"), k.PrefixedFor("next_tab"); a != "" && b != "" && k.PrevTab.PaneShort(k.Prefix) == short(k.Prefix)+" "+a {
			tabs = short(k.Prefix) + " " + a + "/" + b
		}
		parts = append(parts, pair(tabs, "tabs"))
	}
	if m.zoom {
		tail := []string{pair(k.Fullscreen.Short(), "split"), pair(k.Help.Short(), "help"), pair(k.Quit.Short(), "quit")}
		return []string{fitLegendTail(parts, tail, max(1, m.width), m.legendLeftPad())}, true
	}
	parts = append(parts, pair(k.Fullscreen.Short(), "full"), pair(k.Help.Short(), "help"))
	parts = append(parts, pair(k.Quit.Short(), "quit"))
	return parts, false
}

func fitLegendTail(parts, tail []string, width, leftPad int) string {
	inner := max(width-max(leftPad, 0)-stripPad, 1)
	for keep := len(parts); keep > 0; keep-- {
		for n := len(tail); n > 0; n-- {
			all := append([]string{}, parts[:keep]...)
			all = append(all, tail[:n]...)
			if ansi.StringWidth(strings.Join(all, "  ")) <= inner {
				return fitLegend(all, width, leftPad)
			}
		}
	}
	return fitLegend(tail, width, leftPad)
}

func (m model) watchLegend() string {
	if m.vs.watchOn {
		return "watching"
	}
	return "watch"
}

func (m model) kindLegend() []string {
	k := m.cfg.Keys
	var parts []string
	switch kube.BaseKind(m.kind) {
	case "deployments", "statefulsets":
		parts = append(parts, pair(k.Scale.Short(), "scale"), pair(k.Restart.Short(), "restart"), pair(k.SetImage.Short(), "image"), pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "logs"))
	case "replicasets":
		parts = append(parts, pair(k.Scale.Short(), "scale"), pair(k.SetImage.Short(), "image"), pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "logs"))
	case "daemonsets":
		parts = append(parts, pair(k.Restart.Short(), "restart"), pair(k.SetImage.Short(), "image"), pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "logs"))
	case "cronjobs":
		parts = append(parts, pair(k.Trigger.Short(), "trigger"), pair(k.SetImage.Short(), "image"), pair(k.Xray.Short(), "xray"))
	case "services":
		parts = append(parts, pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "logs"))
	case "installplans":
		parts = append(parts, pair(k.Approve.Short(), "approve"))
	case "subscriptions":
		parts = append(parts, pair(k.Select.Short(), "csv"))
	case "clusterserviceversions":
		parts = append(parts, pair(k.Select.Short(), "owned"))
	case "customresourcedefinitions":
		parts = append(parts, pair(k.Select.Short(), "list CRs"))
	case "jobs":
		parts = append(parts, pair(k.Select.Short(), "pods"), pair(k.Xray.Short(), "xray"), pair(k.MultiLogs.Short(), "logs"))
	}
	return parts
}

func (m model) tableLegend() []string {
	k := m.cfg.Keys
	return []string{pair("/", "filter"), pair(k.SortNext.Short()+k.SortPrev.Short(), "sort"), pair(k.CopyName.Short(), "copy name")}
}

func podForwardKey(k config.Keys) string {
	if k.PortForward.Has("F") {
		return "F"
	}
	return k.PortForward.Short()
}

func (m model) podsHint() string {
	k := m.cfg.Keys
	return k.Select.Label() + " logs/containers, " + k.PodLogs.Label() + " logs, " + k.Describe.Label() + " describe, " + podForwardKey(k) + " forward, " + k.Shell.Label() + " shell, " + k.Edit.Label() + " edit, " + k.Delete.Label() + " delete"
}

func (m model) scrollKeys() string {
	return glyph(m.cfg.Keys.ScrollDown.Short()) + glyph(m.cfg.Keys.ScrollUp.Short())
}

func glyph(k string) string {
	if a, ok := arrowGlyphs[k]; ok {
		return a
	}
	return k
}

var arrowGlyphs = map[string]string{"up": "↑", "down": "↓", "left": "←", "right": "→"}

func (m model) yn() string {
	return m.cfg.Keys.Yes.Label() + " / " + m.cfg.Keys.No.Label()
}

func (m model) statusBody(innerW int) string {
	return m.homeBody(innerW)
}

func flowDown(hints []string, width, rows int) []string {
	if rows < 1 || len(hints) == 0 || width < 16 {
		return hints
	}
	maxW := 1
	for _, h := range hints {
		if w := ansi.StringWidth(h); w > maxW {
			maxW = w
		}
	}
	gutter := 2
	cols := 1
	if maxW+gutter > 0 {
		cols = width / (maxW + gutter)
	}
	if cols < 2 && width >= 56 {
		cols = width / 28
		if cols < 2 {
			cols = 2
		}
		maxW = width/cols - gutter
		if maxW < 16 {
			return hints
		}
	}
	if cols < 2 {
		return hints
	}
	need := (len(hints) + rows - 1) / rows
	if need < cols {
		cols = need
	}
	height := (len(hints) + cols - 1) / cols
	out := make([]string, height)
	step := maxW + gutter
	for i, h := range hints {
		col := i / height
		row := i % height
		cell := clipLine(h, maxW)
		if col > 0 {
			out[row] = padTo(out[row], col*step)
		}
		out[row] += cell
	}
	return out
}

func padTo(s string, n int) string {
	w := ansi.StringWidth(s)
	if w >= n {
		return s
	}
	return s + strings.Repeat(" ", n-w)
}

func pageLines(lines []string, at, height int) []string {
	if height <= 0 || len(lines) <= height {
		return lines
	}
	if at < 0 {
		at = 0
	}
	if at > len(lines)-height {
		at = len(lines) - height
	}
	return lines[at:]
}

func (m model) rightBody(innerW int) string {
	switch m.stage {
	case "workpods", "res", "rbac", "xray", "helm", "helmhist", "projects":
		m.content.SetShowTitle(false)
		marks := m.vs.marks
		if m.stage == "projects" {
			marks = activeNSMark(m.namespace)
		}
		pick := m.canMarkRows() || len(marks) > 0
		m.content.SetDelegate(rowDelegate{width: innerW, marks: marks, pick: pick})
		reflowList(&m.content, innerW, pick)
		head := dimStyle.Bold(true).Render(clipLine(tableHeader(m.content, m.vs), innerW))
		if len(m.content.Items()) == 0 {
			if m.load.active() || !m.vs.listed {
				msg := "loading"
				if m.load.what != "" {
					msg = m.load.what
				} else if m.kind != "" {
					msg = "loading " + m.kind
				}
				return head + "\n" + dimStyle.Render(clipLine(msg+"\u2026", innerW))
			}
			if hint := m.emptyHint(); hint != "" {
				return head + "\n" + dimStyle.Render(clipLine(hint, innerW))
			}
		}
		fitListPager(&m.content)
		return head + "\n" + padBlock(m.content.View(), innerW, max(m.boxH-1, 1))
	case "pulse":
		return m.pulseBody(innerW)
	case "logs", "yaml", "view", "kout", "describe", "mlogs", "hdiff", "htpl", "kindlog":
		body := m.logsBody(innerW)
		h := m.boxH
		if h < 1 {
			h = max(strings.Count(body, "\n")+1, 1)
		}
		return padBlock(body, innerW, h)
	case "kind":
		return m.kindBody(innerW)
	case "files":
		return m.kubeconfigBody(innerW)
	case "contexts":
		m.content.SetShowTitle(false)
		m.content.SetDelegate(selectRowDelegate{width: innerW})
		fitListPager(&m.content)
		return padBlock(m.content.View(), innerW, max(m.boxH, 1))
	case "fwds":
		head := ""
		if len(m.forwards) > 0 {
			head = dimStyle.Bold(true).Render(clipLine(" "+m.forwardHeader(), innerW)) + "\n"
		}
		fitListPager(&m.content)
		return head + padBlock(m.content.View(), innerW, max(m.boxH-strings.Count(head, "\n"), 1))
	case "kcmd":
		return m.shellBody(innerW)
	case "nav":
		return m.statusBody(innerW)
	default:
		fitListPager(&m.content)
		return padBlock(m.content.View(), innerW, max(m.boxH, 1))
	}
}

func (m model) View() string {
	if m.skipView && m.pace != nil && m.pace.frame != "" {
		return m.pace.frame
	}
	out := m.view()
	if m.pace != nil {
		m.pace.frame = out
	}
	return out
}

func (m model) view() string {
	if m.copy != nil {
		return m.copyView()
	}
	if m.editorBare() && m.dlg == nil && !m.pfOn && !m.prefixOn {
		w, h := m.editorSize(m.logID)
		return m.ed.body(true, w, h, m.cfg.Keys.Back.Label())
	}
	out := m.withDialog(m.withPopup(m.screen()))
	if m.paintBg {
		out = paintBackground(out, m.width, m.height)
	}
	return out
}

func (m model) screen() string {
	if m.zoom {
		return m.zoomView()
	}
	sideW, mainW, panelH := m.layout()
	area := m.paneArea()
	innerW, innerH := area.W, area.H
	right := padBlock(padLines(m.renderNode(m.tabs[m.tab].root, innerW, innerH), innerH), mainW, panelH)
	var body string
	strip := m.sideStrip(mainW, m.stripRows())
	if l := m.stripLegendLayout(); l.ok {
		strip = joinStripLegend(strip, l, max(mainW, 1))
	}
	switch m.cfg.UI.SidebarPosition {
	case "top":
		body = lipgloss.JoinVertical(lipgloss.Left, strip, right)
	case "bottom":
		body = lipgloss.JoinVertical(lipgloss.Left, right, strip)
	case "right":
		sidebar := m.panel(false, sideW).Render(crop(m.sidebarBody(sideW-2, panelH-4), sideW-2, panelH-4))
		body = lipgloss.JoinHorizontal(lipgloss.Top, right, sidebar)
	default:
		sidebar := m.panel(false, sideW).Render(crop(m.sidebarBody(sideW-2, panelH-4), sideW-2, panelH-4))
		body = lipgloss.JoinHorizontal(lipgloss.Top, sidebar, right)
	}
	out := m.withTabBar(body)
	if below := m.legendBelow(); below != "" {
		out = m.withTabBar(lipgloss.JoinVertical(lipgloss.Left, body, below))
	}
	return clampWidth(out, max(1, m.width))
}

func (m model) renderNode(n *layout.Node, w, h int) string {
	if n == nil {
		return ""
	}
	if n.Dir == layout.Leaf {
		i := m.paneIdx(n.Pane)
		if i < 0 {
			return padLines("", h)
		}
		return m.paneBlock(i, w, max(h, 2))
	}
	var parts []string
	if n.Dir == layout.Col {
		for i, size := range layout.Shares(h, len(n.Kids)) {
			parts = append(parts, m.renderNode(n.Kids[i], w, size))
		}
		return strings.Join(parts, "\n")
	}
	for i, size := range layout.Shares(w, len(n.Kids)) {
		parts = append(parts, m.renderNode(n.Kids[i], size, h))
	}
	return lipgloss.JoinHorizontal(lipgloss.Top, parts...)
}

func (m model) zoomView() string {
	if m.ed.live() && m.ed.kind == "shell" {
		w, h := m.editorSize(m.logID)
		body := m.ed.body(!m.pfOn && !m.dialogActive(), w, h, m.cfg.Keys.Back.Label())
		return clampWidth(m.withTabBar(lipgloss.JoinVertical(lipgloss.Left, body, m.legend())), max(1, m.width))
	}
	_, mainW, panelH := m.layout()
	box := m.paneBlock(m.focus, mainW, panelH)
	return clampWidth(m.withTabBar(lipgloss.JoinVertical(lipgloss.Left, box, m.legend())), max(1, m.width))
}

func (m model) paneBlock(i, width, h int) string {
	bodyW := width - 4
	if bodyW < 4 {
		bodyW = 4
	}
	body := ""
	ed := m.ed
	if i != m.focus && i < len(m.panes) {
		ed = m.panes[i].ed
	}
	switch {
	case ed != nil:
		body = ed.body(i == m.focus && !m.pfOn && !m.dialogActive(), bodyW, h-2, m.cfg.Keys.Back.Label())
	case i != m.focus && i < len(m.panes):
		body = m.snapBody(m.panes[i], bodyW, h-2)
	default:
		m.boxH = h - 2
		body = m.rightBody(bodyW)
	}
	if m.cmdOn && i == m.focus && h > 4 {
		hint := m.cmdHint
		if hint == "" {
			hint = m.cfg.Keys.Complete.Label() + " completes"
		}
		foot := clipLine(m.cmdView(bodyW), bodyW) + "\n" + dimStyle.Render(clipLine(hint, bodyW))
		body = padBlock(body, bodyW, h-4) + "\n" + foot
	}
	if i == m.focus {
		body = m.paintSel(body, bodyW, h-2)
	}
	foot := ""
	if i == m.focus {
		foot = m.toastLabel(width - 2)
	}
	hot, active := m.paneHot(i), i == m.focus
	frame := borderStyle(active, hot)
	strip := m.paneStrip(i)
	if hot && strip != "" {
		frame = lipgloss.NewStyle().Foreground(strip)
	}
	label, badge := m.paneWatchTitle(i, width, frame)
	hi := -1
	if i == m.focus {
		hi = m.streakHighlightAt()
	}
	return drawBoxWith(m.frameGlyphs(active), body, width, h, active, label, foot, hot, badge, strip, hi)
}

type boxGlyphs struct{ tl, tr, bl, br, h, v string }

var (
	roundGlyphs  = boxGlyphs{"╭", "╮", "╰", "╯", "─", "│"}
	squareGlyphs = boxGlyphs{"┌", "┐", "└", "┘", "─", "│"}
	thickGlyphs  = boxGlyphs{"┏", "┓", "┗", "┛", "━", "┃"}
	doubleGlyphs = boxGlyphs{"╔", "╗", "╚", "╝", "═", "║"}
)

func (m model) squareBorders() bool {
	return m.cfg.UI.Borders != "rounded"
}

func (m model) frameGlyphs(active bool) boxGlyphs {
	thin := squareGlyphs
	if !m.squareBorders() {
		thin = roundGlyphs
	}
	if !active {
		return thin
	}
	switch m.cfg.UI.ActiveBorder {
	case "thick":
		return thickGlyphs
	case "double":
		return doubleGlyphs
	default:
		return thin
	}
}

func (m model) chromeGlyphs() boxGlyphs {
	if m.squareBorders() {
		return squareGlyphs
	}
	return roundGlyphs
}

func (m model) frameBorder(accent bool) lipgloss.Border {
	g := m.chromeGlyphs()
	return lipgloss.Border{
		Top: g.h, Bottom: g.h, Left: g.v, Right: g.v,
		TopLeft: g.tl, TopRight: g.tr, BottomLeft: g.bl, BottomRight: g.br,
	}
}

func borderStyle(active, hot bool) lipgloss.Style {
	switch {
	case hot:
		return errStyle
	case active:
		return lipgloss.NewStyle().Foreground(glow(th.Accent))
	}
	return dimStyle
}

func glow(c lipgloss.Color) lipgloss.Color {
	s := string(c)
	if len(s) != 7 || s[0] != '#' {
		return c
	}
	n, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return c
	}
	r, g, b := int(n>>16), int((n>>8)&0xff), int(n&0xff)
	toward, part := 255, 42
	if th.Light {
		toward, part = 0, 28
	}
	mix := func(v int) int { return (v*(100-part) + toward*part) / 100 }
	return lipgloss.Color(fmt.Sprintf("#%02x%02x%02x", mix(r), mix(g), mix(b)))
}

func drawBox(content string, width, height int, active bool, label, foot string, hot bool) string {
	return drawBoxWith(roundGlyphs, content, width, height, active, label, foot, hot, "", "", -1)
}

func drawBoxWith(g boxGlyphs, content string, width, height int, active bool, label, foot string, hot bool, right string, strip lipgloss.Color, hi int) string {
	if width < 4 {
		width = 4
	}
	if height < 2 {
		height = 2
	}
	innerW := width - 2
	textW := innerW - 2
	if textW < 1 {
		textW = 1
	}
	innerH := height - 2
	if innerH < 0 {
		innerH = 0
	}
	lines := []string{}
	if innerH > 0 {
		lines = strings.Split(padBlock(content, textW, innerH), "\n")
	}
	st := borderStyle(active, hot)
	if hot && strip != "" {
		st = lipgloss.NewStyle().Foreground(strip)
	}
	top := boxTopStrip(g, st, innerW, label, right, strip, hi)
	bot := st.Render(g.bl + strings.Repeat(g.h, innerW) + g.br)
	if fw := ansi.StringWidth(foot); foot != "" && fw+3 <= innerW {
		bot = st.Render(g.bl+strings.Repeat(g.h, innerW-fw-2)) + foot + st.Render(g.h+g.h+g.br)
	}
	var b strings.Builder
	b.WriteString(top)
	for _, ln := range lines {
		b.WriteString("\n")
		b.WriteString(st.Render(g.v))
		b.WriteString(" " + padPlain(ln, textW) + " ")
		b.WriteString(st.Render(g.v))
	}
	b.WriteString("\n")
	b.WriteString(bot)
	return padLines(b.String(), height)
}

func boxTop(g boxGlyphs, st lipgloss.Style, innerW int, label, right string) string {
	return boxTopStrip(g, st, innerW, label, right, "", -1)
}

func boxTopStrip(g boxGlyphs, st lipgloss.Style, innerW int, label, right string, strip lipgloss.Color, hi int) string {
	rightW := 0
	if right != "" {
		rightW = ansi.StringWidth(right) + 2
	}
	streak := ""
	sw := 0
	if strip != "" {
		streak = contextStreak(strip, hi)
		sw = streakW
	}
	room := innerW - rightW
	if room < 0 {
		room = 0
	}
	if sw > 0 && room-sw < 8 {
		streak, sw = "", 0
	}
	room -= sw
	if room < 0 {
		room = 0
	}
	sep := " "
	if streak != "" {
		sep = " · "
	}
	mark := " " + label + sep
	if ansi.StringWidth(mark) > room {
		mark = clipLine(mark, room)
	}
	rest := room - ansi.StringWidth(mark)
	if rest < 0 {
		rest = 0
	}
	fill := strings.Repeat(g.h, rest)
	var left string
	if strings.Contains(label, "\x1b[") {
		left = st.Render(g.tl+" ") + clipLine(label, max(0, room-2-ansi.StringWidth(sep)+1)) + st.Render(sep) + streak + st.Render(fill)
	} else {
		left = st.Render(g.tl+mark) + streak + st.Render(fill)
	}
	if right == "" {
		return left + st.Render(g.tr)
	}
	return left + st.Render(" ") + right + st.Render(" "+g.tr)
}
