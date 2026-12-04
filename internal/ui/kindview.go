package ui

import (
	"context"
	"errors"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

const (
	kindIconRunning = "■"
	kindIconStopped = "□"
	kindIconFailed  = "×"
	kindIconActive  = "⬢"
	kindIconIdle    = "⬡"
	kindIconKube    = "⊚"
	kindIconCharts  = "▦"
	kindIconStep    = "›"
	kindIconSel     = "▸"
	kindTileSafe    = 1
	kindBarCells    = 5
	kindSplitMin    = 54
	kindStatGap     = 3
)

func kindSpinFrames() []string {
	return spinner.MiniDot.Frames
}

func kindSpinGlyph(beat int) string {
	frames := kindSpinFrames()
	if len(frames) == 0 {
		return "⠋"
	}
	if beat < 0 {
		beat = -beat
	}
	return frames[beat%len(frames)]
}

func kindLabel(icon, text string) string {
	return icon + "  " + text
}

func kindJoinRight(left, right string, inner, reserve int) string {
	if inner < 1 {
		return ""
	}
	rw := lipgloss.Width(right)
	if reserve < rw {
		reserve = rw
	}
	if reserve >= inner {
		return clipLine(right, inner)
	}
	room := inner - reserve - 1
	if room < 1 {
		room = 1
	}
	left = clipLine(left, room)
	pad := inner - lipgloss.Width(left) - reserve
	if pad < 1 {
		pad = 1
	}
	return left + strings.Repeat(" ", pad) + right
}

func kindCardWidth(innerW int) int {
	w := innerW - kindTileSafe
	if w < 1 {
		w = max(1, innerW)
	}
	return w
}

func kindStatColWidth(inner int) int {
	w := len("control-plane") + 2 + 8
	if cap := inner / 2; cap < w {
		w = cap
	}
	if w < 16 {
		w = min(16, max(8, inner-kindStatGap-12))
	}
	return w
}

func kindJoinCols(left, right string, leftW, inner int) string {
	if inner < 1 {
		return ""
	}
	if right == "" {
		return clipLine(left, inner)
	}
	left = padPlain(clipLine(left, leftW), leftW)
	room := inner - leftW - kindStatGap
	if room < 1 {
		return clipLine(left, inner)
	}
	return clipLine(left+strings.Repeat(" ", kindStatGap)+clipLine(right, room), inner)
}

type kindTile struct {
	name, status, step, last, kubeconfig, cacheStart string
	active, kcOK, usageOK, chartsOK, proxyOK         bool
	nodes                                            kube.KindNodes
	usage                                            kube.KindUsage
	pods                                             kube.KindPods
	charts                                           []string
	proxyUse                                         kube.KindProxyUse
	started                                          time.Time
	err                                              error
}

type kindLineMsg struct {
	pane, name, line, step string
	ch                     chan tea.Msg
}

type kindConfigDoneMsg struct{}

type kindValuesDoneMsg struct{}

type kindNodeImagesMsg struct {
	images []string
}

type kindInstalledMsg struct {
	pane, name, text, notes string
	err                     error
}

func (m model) kindBusy() bool {
	for _, j := range m.kindJobs {
		if j != nil && (j.status == "deploying" || j.status == "deleting") {
			return true
		}
	}
	return false
}

func (m *model) ensureKindJob(name, status, step string) *kindJob {
	if m.kindJobs == nil {
		m.kindJobs = map[string]*kindJob{}
	}
	j := m.kindJobs[name]
	if j == nil {
		j = &kindJob{name: name, started: now()}
		m.kindJobs[name] = j
	}
	if status != "" {
		j.status = status
	}
	if step != "" {
		j.step = step
	}
	if j.started.IsZero() {
		j.started = now()
	}
	return j
}

func kindStep(line string) string {
	l := strings.ToLower(strings.TrimSpace(line))
	switch {
	case l == "":
		return ""
	case strings.Contains(l, "ipaddresspool") || strings.Contains(l, "l2advertisement") || strings.Contains(l, "metallb pool"):
		return "configuring metallb"
	case strings.Contains(l, "uninstall"):
		return "uninstalling " + kindStepName(l, "uninstall")
	case strings.Contains(l, "creating cluster") || strings.Contains(l, "creating node") || strings.Contains(l, "starting control-plane") || strings.Contains(l, "installing storage") || strings.Contains(l, "installing cni") || strings.Contains(l, "installing kubernetes") || strings.Contains(l, "ensuring node") || strings.Contains(l, "preparing node") || strings.Contains(l, "writing configuration") || (strings.Contains(l, "waiting") && strings.Contains(l, "control-plane")):
		return "creating cluster"
	case strings.Contains(l, "helm install") || strings.HasPrefix(l, "install ") || strings.Contains(l, "installing "):
		return "installing " + kindStepName(l, "install")
	case strings.Contains(l, "repo add") || strings.Contains(l, "repo update"):
		return "adding helm repos"
	case strings.Contains(l, "deleting"):
		return "deleting cluster"
	default:
		return ""
	}
}

func kindStepName(line, verb string) string {
	fields := strings.Fields(line)
	for i, f := range fields {
		if strings.EqualFold(f, verb) || strings.EqualFold(f, "helm") && i+1 < len(fields) && strings.EqualFold(fields[i+1], verb) {
			start := i + 1
			if strings.EqualFold(f, "helm") {
				start = i + 2
			}
			for _, n := range fields[start:] {
				if strings.HasPrefix(n, "-") {
					continue
				}
				n = strings.Trim(n, `"'`)
				if n != "" && n != verb {
					return n
				}
			}
		}
	}
	return "charts"
}

func (m model) kindTiles() []kindTile {
	seen := map[string]bool{}
	var tiles []kindTile
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
		tiles = append(tiles, m.kindTileFor(name))
	}
	for _, name := range m.vs.kindNames {
		add(name)
	}
	for name, j := range m.kindJobs {
		if j != nil && !seen[name] && (j.status == "deploying" || j.status == "deleting" || j.status == "failed") {
			add(name)
		}
	}
	return tiles
}

func (m model) kindTileFor(name string) kindTile {
	t := kindTile{name: name, nodes: m.vs.kindNodes[name]}
	if path, ok := m.kindKubeconfigFor(name); ok {
		t.kubeconfig, t.kcOK = path, true
		t.active = m.kubeconfig == path && (m.context == kube.KindContext(name) || strings.HasPrefix(m.context, "kind-"+name))
	} else {
		home, _ := os.UserHomeDir()
		t.kubeconfig = kube.KindKubeconfig(name, home)
	}
	if u, ok := m.kindUsage[name]; ok {
		t.usage, t.usageOK = u, u.OK
	}
	if names, ok := m.kindCatalog[name]; ok {
		t.charts, t.chartsOK = names, true
	}
	if p, ok := m.kindPods[name]; ok {
		t.pods = p
	}
	if use, ok := m.kindProxyUse[name]; ok && use != kube.KindProxyUnknown {
		t.proxyUse, t.proxyOK = use, true
	}
	if j := m.kindJobs[name]; j != nil && (j.status == "deploying" || j.status == "deleting" || j.status == "failed") && !m.kindJobHidden(name, j) {
		t.status, t.step, t.last, t.started, t.err, t.cacheStart = j.status, j.step, j.last, j.started, j.err, j.cacheStart
		return t
	}
	if s, ok := m.kindToggle[name]; ok {
		t.status, t.started = s.op, s.at
		return t
	}
	if t.nodes.Total > 0 && t.nodes.Running == 0 {
		t.status = "stopped"
		return t
	}
	t.status = "running"
	return t
}

func (m model) selectedKind() (string, bool) {
	tiles := m.kindTiles()
	if len(tiles) == 0 || m.kindProxySelected() {
		return "", false
	}
	i := m.vs.kindSel
	if i < 0 || i >= len(tiles) {
		i = 0
	}
	return tiles[i].name, true
}

func (m *model) selectKind(name string) {
	for i, t := range m.kindTiles() {
		if t.name == name {
			m.vs.kindSel = i
			m.ensureKindVisible()
			return
		}
	}
}

func (m *model) moveKind(delta int) {
	n := m.kindCardCount()
	if n == 0 {
		return
	}
	i := m.vs.kindSel
	if i < 0 || i >= n {
		i = 0
	}
	i += delta
	if i < 0 {
		i = 0
	}
	if i >= n {
		i = n - 1
	}
	m.vs.kindSel = i
	m.ensureKindVisible()
}

func kindKeepVisible(starts, heights []int, sel, at, viewH int) int {
	if viewH <= 0 || len(starts) == 0 {
		return 0
	}
	last := len(starts) - 1
	total := starts[last] + heights[last]
	if total <= viewH {
		return 0
	}
	if sel < 0 {
		sel = 0
	}
	if sel > last {
		sel = last
	}
	top, h := starts[sel], heights[sel]
	bot := top + h
	switch {
	case h >= viewH:
		at = top
	case top < at:
		at = top
	case bot > at+viewH:
		at = bot - viewH
	}
	if maxAt := total - viewH; at > maxAt {
		at = maxAt
	}
	if at < 0 {
		at = 0
	}
	return at
}

func (m model) kindViewHeight() int {
	if m.boxH > 0 {
		return m.boxH
	}
	_, h := m.paneBox(m.logID)
	return max(h-2, 1)
}

func (m *model) ensureKindVisible() {
	if m.stage != "kind" {
		return
	}
	_, starts, heights := m.kindCardBlocks(m.tableWidth())
	m.vs.kindAt = kindKeepVisible(starts, heights, m.vs.kindSel, m.vs.kindAt, m.kindViewHeight())
}

func (m model) kindCardBlocks(innerW int) (blocks []string, starts, heights []int) {
	tiles := m.kindTiles()
	tileW := kindCardWidth(innerW)
	sel := m.vs.kindSel
	if sel < 0 || sel >= len(tiles) && !m.kindProxySelected() {
		sel = 0
	}
	line := 0
	for i, t := range tiles {
		if i > 0 {
			line++
		}
		starts = append(starts, line)
		card := strings.TrimRight(m.renderKindTile(t, i == sel, tileW, 0, nil), "\n")
		h := 0
		if card != "" {
			h = strings.Count(card, "\n") + 1
		}
		heights = append(heights, h)
		blocks = append(blocks, card)
		line += h
	}
	if m.kindProxyShown() {
		if len(tiles) > 0 {
			line++
		}
		starts = append(starts, line)
		card := strings.TrimRight(m.renderKindProxy(m.vs.kindSel == len(tiles), tileW), "\n")
		heights = append(heights, strings.Count(card, "\n")+1)
		blocks = append(blocks, card)
	}
	return blocks, starts, heights
}

func (m model) kindBody(innerW int) string {
	tiles := m.kindTiles()
	if len(tiles) == 0 && !m.kindProxyShown() && !m.load.active() {
		k := m.cfg.Keys
		msg := "no kind clusters"
		hint := "press " + k.HelmInstall.Label() + " to create one, " + k.KindProxy.Label() + " for a registry proxy"
		return "\n" + dimStyle.Render(msg) + "\n" + dimStyle.Render(hint) + "\n"
	}
	if len(tiles) == 0 && !m.kindProxyShown() {
		return m.loadingBlock(innerW)
	}
	blocks, starts, heights := m.kindCardBlocks(innerW)
	body := strings.Join(blocks, "\n")
	if m.boxH <= 0 {
		return body
	}
	lines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	at := kindKeepVisible(starts, heights, m.vs.kindSel, m.vs.kindAt, m.boxH)
	return strings.Join(pageLines(lines, at, m.boxH), "\n")
}

func (m model) kindSideLines(t kindTile, width int) []string {
	busy := t.status == "deploying" || t.status == "deleting"
	switch {
	case busy && t.step != "":
		return []string{clipLine(dimStyle.Render(kindLabel(kindIconStep, ""))+itemStyle.Render(t.step), width)}
	case t.err != nil:
		return []string{clipLine(errStyle.Render(kindLabel(kindIconStep, t.err.Error())), width)}
	case t.status == "failed" && t.last != "":
		return []string{clipLine(errStyle.Render(kindLabel(kindIconCharts, t.last)), width)}
	case busy && t.last != "":
		return []string{clipLine(dimStyle.Render(kindLabel(kindIconCharts, t.last)), width)}
	default:
		return m.kindUsageLines(t, width)
	}
}

func (m model) kindExtraLines(t kindTile, width int) []string {
	busy := t.status == "deploying" || t.status == "deleting"
	if busy {
		var lines []string
		if t.last != "" && t.step != "" {
			lines = append(lines, clipLine(dimStyle.Render(kindLabel(kindIconCharts, t.last)), width))
		}
		if row := m.kindDeployCacheLine(t, width); row != "" {
			lines = append(lines, row)
		}
		if len(lines) > 0 {
			return lines
		}
	}
	if t.status == "failed" && t.last != "" && t.err != nil {
		return []string{clipLine(errStyle.Render(kindLabel(kindIconCharts, t.last)), width)}
	}
	lines := m.kindChartsLines(t, width)
	if row := m.kindProxyUseLine(t, width); row != "" {
		lines = append(lines, row)
	}
	return lines
}

func (m model) kindDeployCacheLine(t kindTile, width int) string {
	if t.cacheStart == "" {
		return ""
	}
	label, st := "registry cache  starting", dimStyle
	switch t.cacheStart {
	case "ready":
		label, st = "registry cache  running", okStyle
	case "failed":
		label, st = "registry cache  failed", errStyle
	}
	return clipLine(st.Render(kindLabel(kindIconProxy, label)), width)
}

func kindCardTone(t kindTile) tone {
	switch t.status {
	case "failed":
		return toneErr
	case "stopped", "deploying", "deleting", "starting", "stopping":
		return toneWarn
	}
	if t.nodes.Total > 0 && t.nodes.Running < t.nodes.Total {
		fail := t.nodes.Total - t.nodes.Running
		return pulseTileTone(kube.PulseTile{Healthy: t.nodes.Running, Total: t.nodes.Total, Fail: fail})
	}
	if t.status == "running" && t.pods.OK && t.pods.Total > 0 && t.pods.Running < t.pods.Total {
		fail := t.pods.Total - t.pods.Running
		return pulseTileTone(kube.PulseTile{Healthy: t.pods.Running, Total: t.pods.Total, Fail: fail})
	}
	return toneOK
}

func kindCardFill(tn tone, selected bool) lipgloss.Color {
	bg := mixHex(th.Bg, th.Accent, 1, 12)
	switch tn {
	case toneWarn:
		bg = mixHex(th.Bg, th.Warn, 1, 10)
	case toneErr:
		bg = mixHex(th.Bg, th.Danger, 1, 10)
	case toneMuted:
		bg = mixHex(th.Bg, th.Muted, 1, 14)
	}
	if selected {
		bg = mixHex(th.Bg, th.Accent, 1, 10)
		switch tn {
		case toneWarn:
			bg = mixHex(th.Bg, th.Warn, 1, 9)
		case toneErr:
			bg = mixHex(th.Bg, th.Danger, 1, 9)
		}
	}
	return bg
}

func kindPaintCard(lines []string, width int, tn tone, selected bool) string {
	if width < 1 {
		width = 1
	}
	bg := lipgloss.NewStyle().Background(kindCardFill(tn, selected))
	out := []string{bg.Render(strings.Repeat(" ", width))}
	for _, line := range lines {
		if lipgloss.Width(line) > width {
			line = clipLine(line, width)
		}
		out = append(out, bg.Render(padVisual(line, width)))
	}
	out = append(out, bg.Render(strings.Repeat(" ", width)))
	return strings.Join(out, "\n")
}

func kindNodeCounts(t kindTile) (cp, wr int) {
	cp, wr = t.nodes.Planes, t.nodes.Workers
	if cp == 0 && wr == 0 && t.nodes.Total > 0 {
		cp = t.nodes.Total
	}
	return
}

func (m model) kindCountTiles(t kindTile) []kube.PulseTile {
	cp, wr := kindNodeCounts(t)
	pods := kube.PulseTile{ID: "pods", Label: "pods"}
	if t.status == "running" && t.pods.OK {
		pods.Main, pods.Healthy, pods.Total = t.pods.Total, t.pods.Running, t.pods.Total
		if t.pods.Running < t.pods.Total {
			pods.Fail = t.pods.Total - t.pods.Running
		}
	}
	return []kube.PulseTile{
		{ID: "control-plane", Label: "control-plane", Main: cp},
		{ID: "workers", Label: "workers", Main: wr},
		pods,
	}
}

func kindCountMode(inner int) (digits, bars bool, tileW int) {
	switch {
	case inner >= 3*12+2:
		return true, true, (inner - 2) / 3
	case inner >= 3*9+2:
		return true, false, (inner - 2) / 3
	default:
		return false, false, 0
	}
}

func kindDashTile(width int, label string, selected bool) []string {
	if width < 1 {
		width = 1
	}
	fill := pulseFillStyle(toneMuted, selected)
	numW := width
	if numW > 6 {
		numW = 6
	}
	if numW < 1 {
		numW = 1
	}
	padL := max(0, (width-numW)/2)
	var out []string
	for r := 0; r < 3; r++ {
		cell := strings.Repeat(" ", numW)
		if r == 1 {
			cell = centerText("—", numW)
		}
		out = append(out, padVisual(strings.Repeat(" ", padL)+fill.Render(cell), width))
	}
	lab := centerText(label, width)
	if selected {
		out = append(out, pulseSelStyle.Render(lab))
	} else {
		out = append(out, dimStyle.Render(lab))
	}
	for i, line := range out {
		if lipgloss.Width(line) > width {
			line = clipLine(line, width)
		}
		out[i] = padVisual(line, width)
	}
	return out
}

func (m model) kindDigitRows(t kindTile, inner int, tileW int) []string {
	tiles := m.kindCountTiles(t)
	gap := 1
	extra := inner - tileW*len(tiles) - gap*(len(tiles)-1)
	var bodies [][]string
	var ws []int
	for i, tile := range tiles {
		w := tileW
		if i < extra {
			w++
		}
		if w < 8 {
			w = max(8, tileW)
		}
		if tile.ID == "pods" && tile.Total == 0 {
			bodies = append(bodies, kindDashTile(w, tile.Label, false))
		} else {
			bodies = append(bodies, renderPulseTile(tile, pulseTileExtra{}, w, false, false, false, 0))
		}
		ws = append(ws, w)
	}
	h := 0
	for _, body := range bodies {
		if len(body) > h {
			h = len(body)
		}
	}
	var lines []string
	for r := 0; r < h; r++ {
		var b strings.Builder
		for j, body := range bodies {
			if j > 0 {
				b.WriteString(" ")
			}
			line := ""
			if r < len(body) {
				line = body[r]
			}
			b.WriteString(padVisual(line, ws[j]))
		}
		lines = append(lines, padVisual(b.String(), inner))
	}
	return lines
}

func (m model) kindHealthRows(t kindTile, inner int) []string {
	if inner < 12 {
		return nil
	}
	var lines []string
	if t.nodes.Total > 0 {
		nt := kube.PulseTile{ID: "nodes", Label: "nodes", Main: t.nodes.Total, Healthy: t.nodes.Running, Total: t.nodes.Total, Fail: max(0, t.nodes.Total-t.nodes.Running)}
		tn := pulseTileTone(nt)
		if t.status == "stopped" {
			tn = toneWarn
		}
		barW := min(inner, max(12, inner/2))
		cap := "nodes " + strconv.Itoa(t.nodes.Running) + "/" + strconv.Itoa(t.nodes.Total)
		lines = append(lines, clipLine(pulseHealthBar(nt, barW, tn)+"  "+dimStyle.Render(cap), inner))
	}
	if t.status == "running" && t.pods.OK && t.pods.Total > 0 {
		pt := kube.PulseTile{ID: "pods", Label: "pods", Main: t.pods.Total, Healthy: t.pods.Running, Total: t.pods.Total, Fail: max(0, t.pods.Total-t.pods.Running)}
		barW := min(inner, max(12, inner/2))
		cap := "pods " + t.pods.Label()
		lines = append(lines, clipLine(pulseHealthBar(pt, barW, pulseTileTone(pt))+"  "+dimStyle.Render(cap), inner))
	}
	return lines
}

func (m model) kindK8sLine(t kindTile, inner int) string {
	ver := t.nodes.Version
	if ver == "" {
		ver = "—"
	}
	return kindStatLine("k8s", ver, inner)
}

func (m model) kindCountAndHealth(t kindTile, inner int) []string {
	var lines []string
	digits, _, tileW := kindCountMode(inner)
	if digits {
		lines = append(lines, m.kindDigitRows(t, inner, tileW)...)
	} else {
		info := m.kindInfoLines(t, inner)
		if len(info) > 1 {
			lines = append(lines, info[1:]...)
		}
	}
	return append(lines, m.kindHealthRows(t, inner)...)
}

func (m model) kindWideDetails(t kindTile, inner int) []string {
	var lines []string
	lines = append(lines, m.kindCountAndHealth(t, inner)...)
	leftW := kindStatColWidth(inner)
	info := []string{m.kindK8sLine(t, leftW)}
	side := m.kindSideLines(t, max(8, inner-leftW-kindStatGap))
	n := max(len(info), len(side))
	for i := 0; i < n; i++ {
		left, right := "", ""
		if i < len(info) {
			left = info[i]
		}
		if i < len(side) {
			right = side[i]
		}
		lines = append(lines, kindJoinCols(left, right, leftW, inner))
	}
	return append(lines, m.kindExtraLines(t, inner)...)
}

func (m model) kindNarrowDetails(t kindTile, inner int) []string {
	var lines []string
	lines = append(lines, m.kindCountAndHealth(t, inner)...)
	lines = append(lines, m.kindK8sLine(t, inner))
	lines = append(lines, m.kindSideLines(t, inner)...)
	return append(lines, m.kindExtraLines(t, inner)...)
}

func (m model) kindTileContent(t kindTile, selected bool, inner int) []string {
	name := t.name
	if selected {
		name = kindLabel(kindIconSel, t.name)
	}
	var title string
	if selected {
		title = pulseSelStyle.Render(name)
	} else {
		title = titleStyle.Render(name)
	}
	if t.active {
		title = title + " " + keyStyle.Render(kindIconActive+" active")
	}
	status := m.kindStatusLine(t, inner)
	icon, iconSt := kindIconIdle, dimStyle
	if t.active {
		icon, iconSt = kindIconActive, keyStyle
	}
	iw := lipgloss.Width(icon)
	if iw < 1 {
		iw = 1
	}
	title = kindJoinRight(title, iconSt.Render(icon), inner, iw+kindTileSafe)
	var lines []string
	lines = append(lines, title, status)
	if inner >= kindSplitMin {
		lines = append(lines, m.kindWideDetails(t, inner)...)
	} else {
		lines = append(lines, m.kindNarrowDetails(t, inner)...)
	}
	kc := config.HomePath(t.kubeconfig)
	if kc == "" {
		kc = "—"
	}
	lines = append(lines, clipLine(dimStyle.Render(kindLabel(kindIconKube, kc)), inner))
	return lines
}

func (m model) renderKindTile(t kindTile, selected bool, width, contentH int, lines []string) string {
	inner := max(8, width-2)
	if lines == nil {
		lines = m.kindTileContent(t, selected, inner)
	}
	if contentH > 0 {
		for len(lines) < contentH {
			lines = append(lines, "")
		}
		if len(lines) > contentH {
			lines = lines[:contentH]
		}
	}
	padded := make([]string, len(lines))
	for i, line := range lines {
		if lipgloss.Width(line) > inner {
			line = clipLine(line, inner)
		}
		padded[i] = " " + padVisual(line, inner)
	}
	return kindPaintCard(padded, width, kindCardTone(t), selected)
}

func (m model) kindStatusIcon(status string) string {
	switch status {
	case "stopped":
		return kindIconStopped
	case "deploying":
		if m.cfg.UI.Animations {
			return kindSpinGlyph(m.beat)
		}
		return kindSpinGlyph(0)
	case "deleting":
		if m.cfg.UI.Animations {
			return kindSpinGlyph(m.beat + 2)
		}
		return kindSpinGlyph(0)
	case "stopping", "starting":
		if m.cfg.UI.Animations {
			return kindSpinGlyph(m.beat + 1)
		}
		return kindSpinGlyph(0)
	case "failed":
		return kindIconFailed
	default:
		return kindIconRunning
	}
}

func kindNodeUptime(n kube.KindNodes) string {
	if !n.StartedAt.IsZero() {
		return kube.FormatKindUptime(now().Sub(n.StartedAt))
	}
	return n.Uptime
}

func (m model) kindStatusLine(t kindTile, _ int) string {
	icon, label := m.kindStatusIcon(t.status), t.status
	var st lipgloss.Style
	switch t.status {
	case "stopped":
		st = dimStyle
	case "deploying":
		st = warnStyle
		label = t.status + "  " + elapsed(now().Sub(t.started))
	case "deleting", "stopping", "starting":
		st = warnStyle
		label = t.status + "  " + elapsed(now().Sub(t.started))
	case "failed":
		st, label = errStyle, "failed"
	default:
		st, label = okStyle, "running"
		if up := kindNodeUptime(t.nodes); up != "" {
			label += " · " + up
		}
	}
	return st.Render(kindLabel(icon, label))
}

var hostCPUs = runtime.NumCPU

func kindMiniBar(pct float64, n int) string {
	if n < 1 {
		n = kindBarCells
	}
	filled := int(pct/100*float64(n) + 0.5)
	if filled < 0 {
		filled = 0
	}
	if filled > n {
		filled = n
	}
	if pct > 0 && filled == 0 {
		filled = 1
	}
	return strings.Repeat("■", filled) + strings.Repeat("□", n-filled)
}

func kindMetricStyle(m model, pct float64) lipgloss.Style {
	st := okStyle
	switch {
	case pct >= float64(max(1, m.cfg.UI.MetricsCrit)):
		st = errStyle
	case pct >= float64(max(1, m.cfg.UI.MetricsWarn)):
		st = warnStyle
	}
	return st
}

func kindStatLine(label, value string, inner int) string {
	pad := len("control-plane") + 2 - len(label)
	if pad < 1 {
		pad = 1
	}
	return clipLine(dimStyle.Render(label+strings.Repeat(" ", pad))+itemStyle.Render(value), inner)
}

func (m model) kindInfoLines(t kindTile, inner int) []string {
	ver := t.nodes.Version
	if ver == "" {
		ver = "—"
	}
	cp, wr := t.nodes.Planes, t.nodes.Workers
	if cp == 0 && wr == 0 && t.nodes.Total > 0 {
		cp = t.nodes.Total
	}
	pods := "—"
	if t.status == "running" && t.pods.OK {
		pods = t.pods.Label()
	}
	return []string{
		kindStatLine("k8s", ver, inner),
		kindStatLine("control-plane", strconv.Itoa(cp), inner),
		kindStatLine("workers", strconv.Itoa(wr), inner),
		kindStatLine("pods", pods, inner),
	}
}

func (m model) kindUsageLines(t kindTile, width int) []string {
	if t.status == "stopped" || !t.usageOK {
		return []string{
			clipLine(dimStyle.Render("CPU  —"), width),
			clipLine(dimStyle.Render("RAM  —"), width),
		}
	}
	cpus := hostCPUs()
	hostPct := kube.HostCPUPct(t.usage.CPU, cpus)
	cpuBar := kindMiniBar(hostPct, kindBarCells)
	ramBar := kindMiniBar(t.usage.MemPct, kindBarCells)
	cpu := "CPU  " + kube.FormatCores(t.usage.CPU, cpus) + "  " + kindMetricStyle(m, hostPct).Render(cpuBar)
	ram := "RAM  " + kube.FormatBytes(t.usage.MemUsed) + " (" + kube.FormatCPU(t.usage.MemPct) + ")  " + kindMetricStyle(m, t.usage.MemPct).Render(ramBar)
	return []string{clipLine(cpu, width), clipLine(ram, width)}
}

func (m model) kindProxyUseLine(t kindTile, inner int) string {
	if !t.proxyOK || t.proxyUse == kube.KindProxyUnknown {
		return ""
	}
	if t.proxyUse == kube.KindProxyWired {
		return clipLine(okStyle.Render(kindLabel(kindIconProxy, kindProxyBadge)), inner)
	}
	return clipLine(dimStyle.Render(kindLabel(kindIconProxy, "direct")), inner)
}

func (m model) kindChartsLines(t kindTile, inner int) []string {
	if !t.chartsOK {
		if t.status != "running" {
			return nil
		}
		return []string{dimStyle.Render(kindLabel(kindIconCharts, "—"))}
	}
	if len(t.charts) == 0 {
		return []string{dimStyle.Render(kindLabel(kindIconCharts, "none"))}
	}
	prefix := kindLabel(kindIconCharts, "")
	padW := lipgloss.Width(prefix)
	room := inner - padW
	if room < 8 {
		room = 8
	}
	parts := wrapCSV(t.charts, room)
	indent := strings.Repeat(" ", padW)
	var lines []string
	for i, p := range parts {
		head := prefix
		if i > 0 {
			head = indent
		}
		lines = append(lines, clipLine(dimStyle.Render(head)+itemStyle.Render(p), inner))
	}
	return lines
}

func wrapCSV(items []string, width int) []string {
	width = max(width, 2)
	var lines []string
	var cur string
	flush := func() {
		if cur != "" {
			lines = append(lines, cur)
			cur = ""
		}
	}
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		cand := item
		if cur != "" {
			cand = cur + ", " + item
		}
		if lipgloss.Width(cand) <= width {
			cur = cand
			continue
		}
		flush()
		if lipgloss.Width(item) <= width {
			cur = item
			continue
		}
		parts := wrapLine(item, width)
		if len(parts) == 0 {
			continue
		}
		lines = append(lines, parts[:len(parts)-1]...)
		cur = parts[len(parts)-1]
	}
	flush()
	return lines
}

func kindDetailParts(line string) (prefix, value string, ok bool) {
	if len(line) < kindDetailCol+1 || line[kindDetailCol] != ' ' {
		return "", "", false
	}
	return line[:kindDetailCol+1], line[kindDetailCol+1:], true
}

func wrapKindDetail(line string, width int) []string {
	prefix, value, ok := kindDetailParts(line)
	if !ok {
		return wrapLine(line, width)
	}
	width = max(width, 2)
	if lipgloss.Width(line) <= width {
		return []string{line}
	}
	padW := lipgloss.Width(prefix)
	vw := max(width-padW, 2)
	var parts []string
	if strings.Contains(value, ", ") {
		parts = wrapCSV(strings.Split(value, ", "), vw)
	} else {
		parts = wrapLine(value, vw)
	}
	if len(parts) == 0 {
		return []string{strings.TrimRight(prefix, " ")}
	}
	pad := strings.Repeat(" ", padW)
	out := make([]string, len(parts))
	out[0] = prefix + parts[0]
	for i := 1; i < len(parts); i++ {
		out[i] = pad + parts[i]
	}
	return out
}

func (m *model) applyKindLine(msg kindLineMsg) {
	if msg.name == "" {
		return
	}
	j := m.ensureKindJob(msg.name, "", "")
	if msg.step != "" {
		j.step = msg.step
	} else if step := kindStep(msg.line); step != "" {
		j.step = step
	}
	if msg.line != "" {
		j.last = strings.TrimSpace(msg.line)
		if j.log != "" && !strings.HasSuffix(j.log, "\n") {
			j.log += "\n"
		}
		j.log += msg.line
		if !strings.HasSuffix(j.log, "\n") {
			j.log += "\n"
		}
	}
	m.syncKindLog(msg.name)
}

func (m *model) syncKindLog(name string) {
	if m.stage != "kindlog" || m.vs.kindLog != name {
		return
	}
	if j := m.kindJobs[name]; j != nil {
		m.logText = j.log
		m.subject = kindProxyLogSubject(name)
	}
}

func (m model) openKindLogs(name string) (tea.Model, tea.Cmd) {
	if m.kindJobs == nil {
		m.kindJobs = map[string]*kindJob{}
	}
	j := m.kindJobs[name]
	if j == nil {
		m.status = "no logs for " + name
		return m, m.notify(toneWarn, m.status)
	}
	if m.stage != "kindlog" {
		m.rememberView()
	}
	m.stage = "kindlog"
	m.vs.kindLog = name
	m.vs.vback = "kind"
	m.subject = "kind " + name
	m.logText = j.log
	m.logStick, m.logAt = true, 0
	switch j.status {
	case "deploying":
		m.status = "deploying " + name + " · " + m.cfg.Keys.Back.Label() + " back to tiles"
	case "deleting":
		m.status = "deleting " + name
	case "failed":
		m.status = m.errLine(j.err)
		if m.status == "" {
			m.status = name + " failed"
		}
	default:
		m.status = name + " · " + m.cfg.Keys.Back.Label() + " back"
	}
	return m, nil
}

func (m model) backKindLog() (tea.Model, tea.Cmd, bool) {
	name := m.vs.kindLog
	m.stopKindLiveLog()
	if j := m.kindJobs[name]; j != nil && j.status == "logs" {
		delete(m.kindJobs, name)
	}
	m.stage = "kind"
	m.vs.kindLog = ""
	m.vs.vback = ""
	if name != "" {
		m.selectKind(name)
	}
	m.restoreKindSnap()
	if name == kindProxyLog {
		m.selectKindProxy()
	}
	m.showKind("")
	m.status = m.kindHint()
	cmd := m.kindRefreshCmd()
	return m, cmd, true
}

func (m *model) stopKindLiveLog() {
	if m.kindLogCancel != nil {
		m.kindLogCancel()
		m.kindLogCancel = nil
	}
}

type kindLiveLogDoneMsg struct {
	name, text string
	err        error
}

func (m *model) applyKindLiveLog(msg kindLiveLogDoneMsg) {
	if m.vs.kindLog == msg.name {
		m.kindLogCancel = nil
	}
	if msg.err == nil || errors.Is(msg.err, context.Canceled) {
		return
	}
	if j := m.kindJobs[msg.name]; j != nil && j.status == "logs" {
		j.last = lastNonEmpty(msg.text)
	}
	if m.stage == "kindlog" && m.vs.kindLog == msg.name {
		m.status = m.errLine(msg.err)
		m.syncKindLog(msg.name)
	}
}

func (m model) kindRefreshCmd() tea.Cmd {
	return m.kindResumeCmd(m.logID)
}

func (m model) kindResumeCmd(pane string) tea.Cmd {
	proxy := m.kindProxyCmd()
	bin := m.kindCLI()
	if bin == "" {
		return proxy
	}
	list := kindListCmd(bin, m.dockerCLI(), m.run, pane, 0)
	if proxy == nil {
		return list
	}
	return tea.Batch(list, proxy)
}

func (m model) useKindTile() (tea.Model, tea.Cmd) {
	name, ok := m.selectedKind()
	if !ok {
		return m, nil
	}
	t := m.kindTileFor(name)
	switch t.status {
	case "deploying", "deleting", "failed":
		return m.openKindLogs(name)
	}
	if j := m.kindJobs[name]; j != nil && j.log != "" && !t.kcOK {
		return m.openKindLogs(name)
	}
	return m.useKindCluster(name)
}

func (m model) enterKindTile() (tea.Model, tea.Cmd) {
	name, ok := m.selectedKind()
	if !ok {
		return m, nil
	}
	t := m.kindTileFor(name)
	switch t.status {
	case "deploying", "deleting", "failed":
		return m.openKindLogs(name)
	}
	if j := m.kindJobs[name]; j != nil && j.log != "" && !t.kcOK {
		return m.openKindLogs(name)
	}
	if t.status == "running" && t.kcOK {
		return m.openKindPods(name)
	}
	return m.openKindControlPlaneLogs(name)
}

func (m model) openKindPods(name string) (tea.Model, tea.Cmd) {
	next, cmd := m.useKindCluster(name)
	nm := next.(model)
	if nm.context != kube.KindContext(name) {
		return nm, cmd
	}
	pods, pcmd := nm.openPods()
	return pods, tea.Batch(cmd, pcmd)
}

func (m model) kindJobHidden(name string, j *kindJob) bool {
	return j != nil && j.create && j.status == "failed" && m.vs.kindNodes[name].Total > 0
}

func (m model) kindClusterExists(name string) bool {
	for _, n := range m.vs.kindNames {
		if n != name {
			continue
		}
		j := m.kindJobs[name]
		if j != nil && j.create && j.status == "failed" && m.vs.kindNodes[name].Total == 0 {
			return false
		}
		return true
	}
	return false
}

func (m model) freeKindName(base string) string {
	if !m.kindClusterExists(base) {
		return base
	}
	for i := 2; ; i++ {
		if name := base + "-" + strconv.Itoa(i); !m.kindClusterExists(name) {
			return name
		}
	}
}

func (m *model) clearStaleKindJobs() {
	for name, j := range m.kindJobs {
		if j != nil && (j.status == "failed" || j.status == "running") {
			delete(m.kindJobs, name)
		}
	}
}

func (m model) kindEnterHint() string {
	if m.kindProxySelected() {
		return "logs"
	}
	if name, ok := m.selectedKind(); ok {
		if t := m.kindTileFor(name); t.status == "running" && t.kcOK {
			return "pods"
		}
	}
	return "logs"
}

func (m model) openKindControlPlaneLogs(name string) (tea.Model, tea.Cmd) {
	docker, next, cmd, ok := m.needDockerCLI("cluster logs")
	if !ok {
		return next, cmd
	}
	m.stopKindLiveLog()
	ctx, cancel := context.WithCancel(context.Background())
	m.kindLogCancel = cancel
	j := m.ensureKindJob(name, "logs", "control-plane")
	j.status, j.step, j.log, j.last, j.err, j.started = "logs", "control-plane", "", "", nil, now()
	if m.stage != "kindlog" {
		m.rememberView()
	}
	m.stage = "kindlog"
	m.vs.kindLog = name
	m.vs.vback = "kind"
	m.subject = "kind " + name
	m.logText = ""
	m.logStick, m.logAt = true, 0
	m.status = name + " control-plane · " + m.cfg.Keys.Back.Label() + " back to tiles"
	return m, m.kindStreamCtx(name, m.run, docker, kube.DockerControlPlaneLogsArgs(name), "", ctx, func(text string, err error) tea.Msg {
		return kindLiveLogDoneMsg{name: name, text: text, err: err}
	})
}
