package ui

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"k2/internal/config"
	"k2/internal/forward"
	"k2/internal/kube"
	"k2/internal/shell"

	"github.com/charmbracelet/lipgloss"
)

var k8sStatusMsg = regexp.MustCompile(`"message"\s*:\s*"((?:\\.|[^"\\])*)"`)

func k8sStatusMessage(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "{"); i >= 0 {
		chunk := s[i:]
		if j := strings.LastIndex(chunk, "}"); j >= 0 {
			var st struct {
				Message string `json:"message"`
				Status  struct {
					Message string `json:"message"`
				} `json:"status"`
			}
			if json.Unmarshal([]byte(chunk[:j+1]), &st) == nil {
				if st.Message != "" {
					return st.Message
				}
				if st.Status.Message != "" {
					return st.Status.Message
				}
			}
		}
	}
	if m := k8sStatusMsg.FindStringSubmatch(s); len(m) == 2 {
		if u, err := strconv.Unquote(`"` + m[1] + `"`); err == nil {
			return u
		}
		return strings.ReplaceAll(m[1], `\"`, `"`)
	}
	return ""
}

func humanFwdErr(s string) string {
	s = strings.TrimSpace(s)
	for _, p := range []string{"restart failed: ", "error: "} {
		s = strings.TrimPrefix(s, p)
	}
	if msg := k8sStatusMessage(s); msg != "" {
		return msg
	}
	return shell.OneLine(s)
}

func homeRatioLabel(name string, healthy, total int, known bool) string {
	if !known {
		return name
	}
	if healthy < total {
		return fmt.Sprintf("%s %d/%d", name, healthy, total)
	}
	return fmt.Sprintf("%s %d", name, total)
}

func homeCountMode(inner int) (digits, bars bool) {
	switch {
	case inner >= 4*12+3:
		return true, true
	case inner >= 4*9+3:
		return true, false
	default:
		return false, false
	}
}

func (m model) homeFwdCounts() (alive, total int) {
	total = len(m.forwards)
	for _, f := range m.forwards {
		if forward.Up(f) {
			alive++
		}
	}
	return alive, total
}

func (m model) homeCountTiles() []kube.PulseTile {
	st, ok := m.currentHomeStat()
	pods := kube.PulseTile{ID: "pods", Label: "pods"}
	if ok && st.havePods {
		pods.Main, pods.Healthy, pods.Total = st.pods, st.ready, st.pods
		if st.ready < st.pods {
			pods.Fail = st.pods - st.ready
		}
		pods.Label = homeRatioLabel("pods", st.ready, st.pods, true)
	}
	nodes := kube.PulseTile{ID: "nodes", Label: "nodes"}
	if ok && st.haveNodes {
		nodes.Main, nodes.Healthy, nodes.Total = st.nodes, st.nodeReady, st.nodes
		if st.nodeReady < st.nodes {
			nodes.Fail = st.nodes - st.nodeReady
		}
		nodes.Label = homeRatioLabel("nodes", st.nodeReady, st.nodes, true)
	}
	alive, total := m.homeFwdCounts()
	fw := kube.PulseTile{ID: "forwards", Label: "forwards", Main: total, Healthy: alive, Total: total, Fail: total - alive}
	if total == 0 {
		fw.Total, fw.Healthy, fw.Fail = 0, 0, 0
		fw.Label = "forwards"
	} else {
		fw.Label = homeRatioLabel("forwards", alive, total, true)
	}
	errs := len(m.visibleErrs())
	et := kube.PulseTile{ID: "errors", Label: "errors", Main: errs}
	switch {
	case errs == 0:
		et.Total, et.Healthy = 1, 1
	case errs < 3:
		et.Total, et.Healthy, et.Fail = 2, 1, errs
	default:
		et.Total, et.Healthy, et.Fail = errs, 0, errs
	}
	return []kube.PulseTile{pods, nodes, fw, et}
}

func (m model) homeCardTone() tone {
	if m.context == "" {
		return toneMuted
	}
	if m.goneReason() != "" {
		return toneErr
	}
	if m.dangerous() {
		return toneErr
	}
	ci := m.cinfo[infoKey(m.kubeconfig, m.context)]
	if ci.done && ci.v.Server == "" && !ci.v.Reachable {
		return toneErr
	}
	alive, total := m.homeFwdCounts()
	if total > 0 && alive == 0 {
		return toneErr
	}
	if total > 0 && alive < total {
		return toneWarn
	}
	st, ok := m.currentHomeStat()
	if ok && st.haveNodes && st.nodes > 0 && st.nodeReady < st.nodes {
		if st.nodeReady == 0 {
			return toneErr
		}
		return toneWarn
	}
	if ok && st.havePods && st.pods > 0 && st.ready < st.pods {
		if st.ready == 0 {
			return toneErr
		}
		return toneWarn
	}
	if len(m.visibleErrs()) > 0 {
		return toneWarn
	}
	return toneOK
}

func (m model) homeHeaderLines(inner int) []string {
	ctx := or(m.context, "no context")
	st := titleStyle.Bold(true)
	if m.context == "" {
		st = dimStyle.Bold(true)
	}
	if m.dangerous() && m.context != "" {
		ctx = skull + " " + ctx
		st = errStyle.Bold(true)
	}
	lines := []string{st.Render(clipLine(ctx, inner))}
	kc := config.HomePath(or(m.kubeconfig, "no kubeconfig"))
	lines = append(lines, dimStyle.Render(clipLine(kc, inner)))
	if why := m.goneReason(); why != "" {
		lines[0] = errStyle.Bold(true).Render(clipLine(ctx, inner))
		lines = append(lines, errStyle.Render(clipLine(why, inner)), dimStyle.Render(clipLine(m.goneHint(), inner)))
		return lines
	}
	lines = append(lines, itemStyle.Render(clipLine(or(m.namespace, "all namespaces"), inner)))
	return lines
}

func (m model) homeDigitRows(inner int, tiles []kube.PulseTile, ws []int, gap, pad int) []string {
	cols := make([][]string, len(tiles))
	for i, tile := range tiles {
		known := tile.ID == "forwards" || tile.ID == "errors" || tile.Total > 0 || (tile.ID != "pods" && tile.ID != "nodes")
		if tile.ID == "pods" || tile.ID == "nodes" {
			st, ok := m.currentHomeStat()
			known = ok && ((tile.ID == "pods" && st.havePods) || (tile.ID == "nodes" && st.haveNodes))
		}
		if (tile.ID == "pods" || tile.ID == "nodes") && m.goneReason() != "" {
			cols[i] = goneDigits(ws[i])
		} else if !known {
			cols[i] = kindDashDigits(ws[i])
		} else {
			cols[i] = kindPulseDigits(tile, ws[i])
		}
	}
	return kindZipCols(cols, ws, gap, pad, inner)
}

func homeLabelRow(tiles []kube.PulseTile, inner int, ws []int, gap, pad int) string {
	cols := make([][]string, len(tiles))
	for i, tile := range tiles {
		cols[i] = []string{kindCountLabel(tile, ws[i])}
	}
	lines := kindZipCols(cols, ws, gap, pad, inner)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func (m model) homeErrorsHint() string {
	vis := m.visibleErrs()
	if len(vis) == 0 {
		return ""
	}
	k := m.cfg.Keys.LastError.Short()
	reason := strings.TrimSpace(vis[len(vis)-1].text)
	if strings.Contains(reason, "\n") {
		reason = strings.TrimSpace(reason[:strings.Index(reason, "\n")])
	}
	if kind := reachErrKind(reason); kind == kube.FailConn || kind == kube.FailAuth || reason == "api unreachable" || reason == "must be logged in" {
		if reason != "api unreachable" && reason != "must be logged in" && reason != kube.FailureReason(kind, reason) {
			if kind == kube.FailAuth && strings.Contains(strings.ToLower(reason), "you must be logged in") {
				reason = "must be logged in"
			} else {
				reason = kube.FailureReason(kind, reason)
			}
		}
		if k != "" {
			return k + "  " + reason
		}
		return reason
	}
	if k == "" {
		return ""
	}
	return k + " to view"
}

func (m model) homeLabelRows(tiles []kube.PulseTile, inner int, ws []int, gap, pad int) []string {
	row := homeLabelRow(tiles, inner, ws, gap, pad)
	if row == "" {
		return nil
	}
	hint := m.homeErrorsHint()
	if hint == "" {
		return []string{row}
	}
	cols := make([][]string, len(tiles))
	for i, tile := range tiles {
		if tile.ID == "errors" {
			cols[i] = []string{dimStyle.Render(centerText(hint, ws[i]))}
		} else {
			cols[i] = []string{strings.Repeat(" ", ws[i])}
		}
	}
	extra := kindZipCols(cols, ws, gap, pad, inner)
	return append([]string{row}, extra...)
}

func homeBarRow(tiles []kube.PulseTile, inner int, ws []int, gap, pad int) string {
	cols := make([][]string, len(tiles))
	for i, t := range tiles {
		if t.Total > 0 {
			cols[i] = []string{pulseHealthBar(t, ws[i], pulseTileTone(t))}
		} else {
			cols[i] = []string{strings.Repeat(" ", ws[i])}
		}
	}
	lines := kindZipCols(cols, ws, gap, pad, inner)
	if len(lines) == 0 {
		return ""
	}
	return lines[0]
}

func (m model) homeTextCounts(inner int, tiles []kube.PulseTile) []string {
	parts := make([]string, 0, len(tiles))
	for _, t := range tiles {
		st := dimStyle
		switch pulseTileTone(t) {
		case toneWarn:
			st = warnStyle
		case toneErr:
			st = errStyle
		}
		label := t.Label
		if strings.HasPrefix(label, "forwards") {
			label = "fwds" + strings.TrimPrefix(label, "forwards")
		}
		if label == "pods" || label == "nodes" {
			label += " —"
		}
		parts = append(parts, st.Render(label))
	}
	join := func(a []string) string { return clipLine(strings.Join(a, "  "), inner) }
	line := join(parts)
	if lipgloss.Width(line) <= inner || len(parts) < 4 {
		return []string{line}
	}
	return []string{join(parts[:2]), join(parts[2:])}
}

func (m model) homeMetricLines(inner int, charts bool) []string {
	st, ok := m.currentHomeStat()
	if !ok || !st.haveMetrics {
		return nil
	}
	cpuLine := itemStyle.Render("CPU  " + cpuText(st.cpuUsed))
	ramLine := itemStyle.Render("RAM  " + memText(st.memUsed))
	if !charts || inner < kindChartMinW*2+1 {
		if inner >= 40 {
			leftW := inner / 2
			return []string{kindJoinCols(clipLine(cpuLine, leftW), ramLine, leftW, inner)}
		}
		return []string{clipLine(cpuLine, inner), clipLine(ramLine, inner)}
	}
	ws, gap, pad := kindEqualCols(inner, 2)
	if len(ws) < 2 {
		return []string{clipLine(cpuLine, inner), clipLine(ramLine, inner)}
	}
	key := homeStatKey(m.kubeconfig, m.context, m.namespace)
	hist := m.homeLog[key]
	cpuCol := []string{clipLine(cpuLine, ws[0])}
	ramCol := []string{clipLine(ramLine, ws[1])}
	if len(hist) > 0 && ws[0] >= kindChartMinW {
		end := hist[len(hist)-1].at
		start := end.Add(-kindUsageWindow)
		cpuCol = append(cpuCol, pulseChartBars(hist, start, end, true, ws[0], kindChartH, cpuBarStyle)...)
		ramCol = append(ramCol, pulseChartBars(hist, start, end, false, ws[1], kindChartH, memBarStyle)...)
	}
	return kindZipCols([][]string{cpuCol, ramCol}, ws, gap, pad, inner)
}

func (m model) homeContextCard(width int) string {
	inner := kindCardInner(width)
	var lines []string
	lines = append(lines, m.homeHeaderLines(inner)...)
	lines = append(lines, "")
	tiles := m.homeCountTiles()
	digits, bars := homeCountMode(inner)
	if digits {
		ws, gap, pad := kindEqualCols(inner, 4)
		lines = append(lines, m.homeDigitRows(inner, tiles, ws, gap, pad)...)
		if bars {
			if row := homeBarRow(tiles, inner, ws, gap, pad); row != "" {
				lines = append(lines, row)
			}
		}
		if rows := m.homeLabelRows(tiles, inner, ws, gap, pad); len(rows) > 0 {
			lines = append(lines, rows...)
		}
	} else {
		lines = append(lines, m.homeTextCounts(inner, tiles)...)
		if hint := m.homeErrorsHint(); hint != "" {
			lines = append(lines, dimStyle.Render(clipLine(hint, inner)))
		}
	}
	charts := digits && inner >= kindSplitMin
	if metric := m.homeMetricLines(inner, charts); len(metric) > 0 {
		lines = append(lines, "")
		lines = append(lines, metric...)
	}
	return kindPaintCard(lines, width, m.homeCardTone(), true, false)
}

func homeFwdTarget(f forward.Forward) string {
	if f.Namespace != "" {
		return f.Namespace + "/" + f.Pod
	}
	return f.Pod
}

func (m model) homeFwdCard(f forward.Forward, width int) string {
	inner := kindCardInner(width)
	up := forward.Up(f)
	tn := toneErr
	dot := errStyle.Render(markSquare)
	state := errStyle.Render("dead")
	if up {
		tn = toneOK
		dot = okStyle.Render(markSquare)
		state = dimStyle.Render(forward.Age(f.Started))
	}
	ports := itemStyle.Render(f.Local + " → " + f.Remote)
	target := dimStyle.Render(homeFwdTarget(f))
	head := ports + "  " + target
	right := dot + " " + state
	line := kindJoinRight(head, right, inner, lipgloss.Width(right))
	lines := []string{line}
	if !up {
		if msg := humanFwdErr(f.Reason); msg != "" {
			lines = append(lines, errStyle.Render(clipLine(msg, inner)))
		}
	}
	return kindPaintCard(lines, width, tn, false, false)
}

type homeHint struct {
	key, cmd, what string
}

type homeHintGroup struct {
	title string
	items []homeHint
}

func (m model) homeHintGroups() []homeHintGroup {
	k := m.cfg.Keys
	return []homeHintGroup{
		{"Explore", []homeHint{
			{k.Select.Label(), "pods", "list pods"},
			{k.Forwards.Short(), "forwards", "port-forwards"},
			{k.Kind.Short(), "kind", "kind clusters"},
			{k.Term.Short(), "term", "local shell"},
			{"", "pulse", "cluster health as a tile grid"},
			{k.Helm.Short(), "helm", "helm releases"},
			{"", "xray deploy", "owner trees (tab completes kinds and names)"},
			{"", "logs <sel>", "logs of many pods"},
		}},
		{"Context", []homeHint{
			{k.Kubeconfig.Short(), "kubeconfig", "pick a kubeconfig file"},
			{k.Context.Short(), "context", "pick a context"},
			{k.Namespace.Short(), "ns", "pick a namespace"},
		}},
		{"Tools", []homeHint{
			{k.Kustomize.Short(), "kustomize", "browse kustomizations"},
			{k.Kubectl.Short(), "kubectl", "run kubectl"},
			{k.Favorites.Short(), "fav", "favorites: pinned context + namespace"},
			{k.CmdFavorites.Short(), "cmds", "favorite commands (" + k.CmdSave.Short() + " in : saves)"},
			{k.Theme.Short(), "theme", "theme for this context, saved to the config"},
		}},
	}
}

func homeHintCell(h homeHint) string {
	return keyStyle.Render(fmt.Sprintf("%-3s", h.key)) + " " + dimStyle.Render(fmt.Sprintf("%-12s %s", ":"+h.cmd, h.what))
}

func homeHintRows(items []homeHint, width int) []string {
	cells := make([]string, len(items))
	for i, h := range items {
		cells[i] = homeHintCell(h)
	}
	if width < 56 || len(cells) < 2 {
		return cells
	}
	cols := 2
	gutter := 2
	maxW := width/cols - gutter
	if maxW < 24 {
		return cells
	}
	height := (len(cells) + cols - 1) / cols
	out := make([]string, height)
	step := maxW + gutter
	for i, h := range cells {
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

func (m model) homeShortcutCard(width int) string {
	inner := kindCardInner(width)
	var lines []string
	for i, g := range m.homeHintGroups() {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, dimStyle.Bold(true).Render(clipLine(g.title, inner)))
		for _, c := range homeHintRows(g.items, inner) {
			lines = append(lines, clipLine(c, inner))
		}
	}
	return kindPaintCard(lines, width, toneMuted, false, true)
}

func (m model) homeBody(innerW int) string {
	if innerW < 1 {
		innerW = 1
	}
	width := kindCardWidth(innerW)
	var blocks []string
	blocks = append(blocks, m.homeContextCard(width))
	if status := m.homeStatus(strings.TrimSpace(m.status)); status != "" && status != "pick an action" {
		blocks = append(blocks, strings.Repeat(" ", width))
		for _, row := range wrapLine(status, width) {
			blocks = append(blocks, dimStyle.Render(clipLine(row, width)))
		}
	}
	if len(m.forwards) == 0 {
		blocks = append(blocks, strings.Repeat(" ", width))
		blocks = append(blocks, dimStyle.Render(clipLine("no forwards", width)))
	} else {
		for _, f := range m.forwards {
			blocks = append(blocks, strings.Repeat(" ", width))
			blocks = append(blocks, m.homeFwdCard(f, width))
		}
	}
	blocks = append(blocks, strings.Repeat(" ", width))
	blocks = append(blocks, m.homeShortcutCard(width))
	body := strings.Join(blocks, "\n")
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	for i, ln := range lines {
		lines[i] = padVisual(clipLine(ln, width), width)
	}
	if m.boxH > 0 {
		lines = pageLines(lines, m.vs.homeAt, m.boxH)
		blank := strings.Repeat(" ", width)
		for len(lines) < m.boxH {
			lines = append(lines, blank)
		}
		if len(lines) > m.boxH {
			lines = lines[:m.boxH]
		}
	}
	return strings.Join(lines, "\n")
}

func goneDigits(width int) []string {
	width = max(width, 1)
	fill := pulseFillStyle(toneErr, false)
	out := make([]string, 3)
	for r := range out {
		cell := strings.Repeat(" ", width)
		if r == 1 {
			cell = centerText("gone", width)
		}
		out[r] = fill.Render(cell)
	}
	return out
}

func (m model) homeStatus(s string) string {
	low := strings.ToLower(s)
	raw := klogAlert.MatchString(s)
	for _, n := range []string{"couldn't get current server api group list", "unable to connect to the server", "connection refused"} {
		if strings.Contains(low, n) {
			raw = true
		}
	}
	if !raw {
		return s
	}
	if why := m.goneReason(); why != "" {
		return why
	}
	return "api unreachable"
}
