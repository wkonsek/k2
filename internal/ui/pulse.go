package ui

import (
	"fmt"
	"strings"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type pulseMsg struct {
	pane    string
	token   int
	refresh bool
	ns      string
	pulse   kube.Pulse
	at      time.Time
	err     error
}

func (m model) openPulse() (tea.Model, tea.Cmd) {
	if m.kubeconfig == "" || m.context == "" {
		m.status = "select kubeconfig and context first"
		return m, nil
	}
	if m.stage != "pulse" {
		m.rememberView()
	}
	m.vs.vback = ""
	scope := or(m.namespace, "all")
	m.subject = pulseTitle(scope)
	m.logText = ""
	m.logStick, m.logAt = false, 0
	m.stage = "pulse"
	m.status = pulseTitle(scope) + " · refreshed every " + plural(max(1, m.cfg.UI.RefreshEvery), "second", "seconds")
	spin := m.startLoad("reading the cluster", false)
	return m, tea.Batch(spin, pulseCmd(m.k, m.logID, m.load.token, false, m.kubeconfig, m.context, m.namespace))
}

func pulseCmd(k kube.Client, pane string, token int, refresh bool, kc, ctx, ns string) tea.Cmd {
	return func() tea.Msg {
		msg := pulseMsg{pane: pane, token: token, refresh: refresh, ns: ns, at: now()}
		objs, err := k.PulseObjects(kc, ctx, ns)
		if err != nil {
			msg.err = err
			return msg
		}
		if ns == "" {
			if extra, err := k.PulseCluster(kc, ctx); err == nil {
				objs = append(objs, extra...)
			}
		}
		events, _ := k.WarningEvents(kc, ctx, ns)
		usage, err := k.TopPods(kc, ctx, ns)
		if err != nil {
			usage = nil
		}
		msg.pulse = kube.BuildPulse(objs, events, usage)
		return msg
	}
}

func (m *model) applyPulse(msg pulseMsg) tea.Cmd {
	var cmd tea.Cmd
	m.withPane(msg.pane, func() {
		if msg.refresh {
			delete(m.rowBusy, "pu"+msg.pane)
		} else if m.load.token == msg.token {
			m.load = load{}
		} else {
			return
		}
		if m.stage != "pulse" || m.namespace != msg.ns {
			return
		}
		if msg.err != nil {
			m.noteErr(msg.err.Error())
			if !msg.refresh {
				m.status = "could not read pulse"
				cmd = m.notify(toneErr, "could not read pulse")
			}
			return
		}
		m.pulse = msg.pulse
		m.notePulseSample(msg.at, msg.pulse)
		tiles := msg.pulse.Tiles(msg.ns == "")
		if m.vs.pulseSel >= len(tiles) {
			m.vs.pulseSel = max(0, len(tiles)-1)
		}
	})
	return cmd
}

func (m *model) pulseTick() []tea.Cmd {
	if m.rowBusy == nil {
		m.rowBusy = map[string]bool{}
	}
	shown := map[string]bool{}
	for _, id := range m.tabIDs() {
		shown[id] = true
	}
	var cmds []tea.Cmd
	try := func(id, stage, kc, ctx, ns string, l load) {
		if stage != "pulse" || !shown[id] || l.active() || m.rowBusy["pu"+id] {
			return
		}
		m.rowBusy["pu"+id] = true
		cmds = append(cmds, pulseCmd(m.k, id, 0, true, kc, ctx, ns))
	}
	try(m.logID, m.stage, m.kubeconfig, m.context, m.namespace, m.load)
	for i := range m.panes {
		if i != m.focus {
			p := m.panes[i]
			try(p.logID, p.stage, p.kubeconfig, p.context, p.namespace, p.load)
		}
	}
	return cmds
}

func (m model) pulseTiles() []kube.PulseTile {
	return m.pulse.Tiles(m.namespace == "")
}

func (m *model) movePulse(delta int) {
	tiles := m.pulseTiles()
	if len(tiles) == 0 {
		return
	}
	m.vs.pulseSel = (m.vs.pulseSel + delta) % len(tiles)
	if m.vs.pulseSel < 0 {
		m.vs.pulseSel += len(tiles)
	}
}

func (m model) pulseColCount() int {
	w, h := m.paneBox(m.logID)
	_, cols := layoutPulseTiles(m.pulseTiles(), max(8, w-2), max(6, h-3), m.vs.pulseSel)
	return max(1, cols)
}

func (m *model) movePulseRow(dir int) {
	tiles := m.pulseTiles()
	if len(tiles) == 0 {
		return
	}
	cols := m.pulseColCount()
	next := m.vs.pulseSel + dir*cols
	if next < 0 || next >= len(tiles) {
		return
	}
	m.vs.pulseSel = next
}

func (m model) pulseKey(key string) (tea.Model, tea.Cmd, bool) {
	km := m.cfg.Keys
	switch {
	case key == "shift+tab" || km.Left.Has(key):
		m.movePulse(-1)
		return m, nil, true
	case key == "tab" || km.Complete.Has(key) || key == "right" || key == "l":
		m.movePulse(1)
		return m, nil, true
	case km.ScrollUp.Has(key):
		m.movePulseRow(-1)
		return m, nil, true
	case km.ScrollDown.Has(key):
		m.movePulseRow(1)
		return m, nil, true
	case key == "enter" || km.Submit.Has(key):
		next, cmd := m.openPulseTile()
		return next, cmd, true
	}
	return m, nil, false
}

func (m model) openPulseTile() (tea.Model, tea.Cmd) {
	tiles := m.pulseTiles()
	if len(tiles) == 0 {
		return m, nil
	}
	if m.vs.pulseSel < 0 || m.vs.pulseSel >= len(tiles) {
		m.vs.pulseSel = 0
	}
	t := tiles[m.vs.pulseSel]
	if t.Stage == "projects" {
		return m.openNamed("proj")
	}
	next, cmd := m.openList(t.Stage, t.Kind)
	nm, ok := next.(model)
	if !ok {
		return next, cmd
	}
	if t.Fail > 0 && len(t.Names) > 0 {
		nm.vs.failIDs = append([]string{}, t.Names...)
	}
	if t.Needle != "" && (t.Fail > 0 || t.Alert) {
		nm.vs.failText = t.Needle
	}
	return nm, cmd
}

func filterPulseItems(items []list.Item, ids []string, needle string) []list.Item {
	if len(ids) == 0 && needle == "" {
		return items
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
		if i := strings.LastIndex(id, "/"); i >= 0 {
			want[id[i+1:]] = true
		}
	}
	var out []list.Item
	for _, raw := range items {
		it, ok := raw.(item)
		if !ok {
			continue
		}
		if needle != "" && (strings.Contains(it.Title(), needle) || strings.Contains(it.Description(), needle) || itemHasNeedle(it, needle)) {
			out = append(out, it)
			continue
		}
		if len(ids) == 0 {
			continue
		}
		if want[it.id] || want[it.desc+"/"+nameOf(it.id)] || (it.desc != "" && want[it.desc+"/"+it.id]) {
			out = append(out, it)
		}
	}
	return out
}

func itemHasNeedle(it item, needle string) bool {
	for _, c := range it.cells {
		if strings.Contains(c, needle) {
			return true
		}
	}
	return false
}

func nameOf(id string) string {
	if i := strings.LastIndex(id, "/"); i >= 0 {
		return id[i+1:]
	}
	return id
}

func (m *model) applyFailFilter(items []list.Item) []list.Item {
	if len(m.vs.failIDs) == 0 && m.vs.failText == "" {
		return items
	}
	return filterPulseItems(items, m.vs.failIDs, m.vs.failText)
}

func pulseTitle(ns string) string {
	if ns == "" {
		ns = "all"
	}
	return "Pulses(" + ns + ")"
}

type pulseSample struct {
	at             time.Time
	cpuUsed, cpuOf float64
	memUsed, memOf float64
	ok             bool
}

const (
	pulseChartWindow = time.Hour
	pulseAxisEvery   = 10 * time.Minute
)

func (m *model) notePulseSample(at time.Time, p kube.Pulse) {
	if at.IsZero() {
		at = now()
	}
	s := pulseSample{at: at, cpuUsed: p.CPUUsed, cpuOf: p.CPUOf, memUsed: p.MemUsed, memOf: p.MemOf, ok: p.Metrics}
	m.pulseHist = append(m.pulseHist, s)
	cut := at.Add(-pulseChartWindow)
	for len(m.pulseHist) > 0 && m.pulseHist[0].at.Before(cut) {
		m.pulseHist = m.pulseHist[1:]
	}
}

func pulseTileHeight(_ int) int { return 6 }

func pulseColCountFor(width, n int) int {
	if n < 1 {
		return 1
	}
	switch {
	case width >= 40:
		return 4
	case width >= 2*14+1:
		return 2
	default:
		return 1
	}
}

func layoutPulseTiles(tiles []kube.PulseTile, width, height, sel int) (lines []string, cols int) {
	if width < 8 || len(tiles) == 0 {
		return nil, 1
	}
	cols = pulseColCountFor(width, len(tiles))
	if cols > len(tiles) {
		cols = len(tiles)
	}
	gap := 1
	base := (width - (cols-1)*gap) / cols
	extra := (width - (cols-1)*gap) - base*cols
	widths := make([]int, cols)
	for i := 0; i < cols; i++ {
		widths[i] = base
		if i < extra {
			widths[i]++
		}
	}
	tileH := pulseTileHeight(3)
	var grid []string
	for i := 0; i < len(tiles); i += cols {
		end := min(len(tiles), i+cols)
		rowTiles := tiles[i:end]
		var bodies [][]string
		var ws []int
		for j, t := range rowTiles {
			w := widths[j]
			bodies = append(bodies, renderPulseTile(t, w, 3, sel == i+j))
			ws = append(ws, w)
		}
		for r := 0; r < tileH; r++ {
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
			grid = append(grid, padVisual(b.String(), width))
		}
		if i+cols < len(tiles) {
			need := pulseTileHeight(3) * ((len(tiles)-1)/cols + 1)
			if need+((len(tiles)-1)/cols) <= height {
				grid = append(grid, strings.Repeat(" ", width))
			}
		}
	}
	return grid, cols
}

func renderPulseTile(t kube.PulseTile, width, _ int, selected bool) []string {
	inner := max(1, width-2)
	live, ghost := pulseCountGlyphs(t.Main)
	liveW, ghostW := 0, 0
	for r := 0; r < 3; r++ {
		if w := lipgloss.Width(live[r]); w > liveW {
			liveW = w
		}
		if w := lipgloss.Width(ghost[r]); w > ghostW {
			ghostW = w
		}
	}
	focus := liveW
	if t.Main == 0 {
		focus = ghostW
	}
	padL := max(0, (inner-focus)/2)
	border := dimStyle
	top := border.Render("┌") + dimStyle.Render(strings.Repeat("─", inner)) + border.Render("┐")
	bot := border.Render("└") + dimStyle.Render(strings.Repeat("─", inner)) + border.Render("┘")
	out := []string{top}
	for r := 0; r < 3; r++ {
		var painted string
		if t.Main == 0 {
			rest := max(0, inner-padL-ghostW)
			painted = strings.Repeat(" ", padL) + pulseGhostStyle.Render(ghost[r]) + strings.Repeat(" ", rest)
		} else {
			gap := 0
			if padL+liveW < inner {
				gap = 1
			}
			rest := max(0, inner-padL-liveW-gap-ghostW)
			painted = strings.Repeat(" ", padL) + pulseNumStyle.Render(live[r])
			if gap > 0 && padL+liveW+gap+ghostW <= inner {
				painted += strings.Repeat(" ", gap) + pulseGhostStyle.Render(ghost[r])
			}
			painted += strings.Repeat(" ", rest)
		}
		out = append(out, border.Render("│")+painted+border.Render("│"))
	}
	label := centerText(t.Label, inner)
	if selected {
		out = append(out, border.Render("│")+pulseSelStyle.Render(label)+border.Render("│"))
	} else {
		out = append(out, border.Render("│")+dimStyle.Render(label)+border.Render("│"))
	}
	out = append(out, bot)
	for i, line := range out {
		if lipgloss.Width(line) > width {
			line = ansi.Truncate(line, width, "")
		}
		out[i] = padVisual(line, width)
	}
	return out
}

func centerText(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(s) > width {
		s = clipLine(s, width)
	}
	n := width - lipgloss.Width(s)
	if n <= 0 {
		return s
	}
	left := n / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", n-left)
}

func pulseChartHeight(totalH, gridH int) int {
	left := totalH - gridH - 1
	if left < 6 {
		return max(5, left)
	}
	if left > 12 {
		return 10
	}
	return left
}

func (m model) pulseBody(innerW int) string {
	h := m.boxH
	if h <= 0 {
		_, h = m.paneBox(m.logID)
	}
	bodyH := max(6, h)
	tiles := m.pulseTiles()
	chartH := 8
	if bodyH < 30 {
		chartH = max(5, bodyH/4)
	}
	gridH := max(8, bodyH-chartH-1)
	grid, _ := layoutPulseTiles(tiles, innerW, gridH, m.vs.pulseSel)
	var b strings.Builder
	for _, line := range grid {
		b.WriteString(line + "\n")
	}
	if pad := gridH - len(grid); pad > 0 {
		b.WriteString(strings.Repeat("\n", min(1, pad)))
	}
	charts := renderPulseCharts(m.pulseHist, m.pulse, innerW, pulseChartHeight(bodyH, len(grid)))
	for i, line := range charts {
		b.WriteString(line)
		if i < len(charts)-1 {
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func pulseUsageCaption(what string, used, of float64, text func(float64) string) string {
	if of <= 0 {
		if used <= 0 {
			return what
		}
		return fmt.Sprintf("%s %s", what, text(used))
	}
	pct := int(used*100/of + 0.5)
	return fmt.Sprintf("%s %d%%(%s/%s)", what, pct, text(used), text(of))
}

func renderPulseCharts(hist []pulseSample, cur kube.Pulse, width, height int) []string {
	if width < 20 || height < 4 {
		return nil
	}
	gap := 2
	leftW := width / 2
	rightW := width - leftW - gap
	if rightW < 10 {
		leftW, rightW, gap = width, 0, 0
	}
	end := now()
	if cur.Metrics {
		end = time.Now()
	}
	if len(hist) > 0 {
		end = hist[len(hist)-1].at
	}
	start := end.Add(-pulseChartWindow)
	cpuCap := pulseUsageCaption("Cpu", cur.CPUUsed, cur.CPUOf, cpuText)
	memCap := pulseUsageCaption("Memory", cur.MemUsed, cur.MemOf, memText)
	cpu := pulseChartBox(cpuCap, hist, start, end, true, leftW, height, cpuBarStyle)
	if rightW == 0 {
		return cpu
	}
	mem := pulseChartBox(memCap, hist, start, end, false, rightW, height, memBarStyle)
	out := make([]string, len(cpu))
	for i := range cpu {
		out[i] = padVisual(cpu[i], leftW) + strings.Repeat(" ", gap) + padVisual(mem[i], rightW)
		out[i] = padVisual(out[i], width)
	}
	return out
}

func pulseChartBox(caption string, hist []pulseSample, start, end time.Time, cpu bool, width, height int, bar lipgloss.Style) []string {
	inner := max(1, width-2)
	top := dimStyle.Render("┌" + fitChartTitle(caption, inner) + "┐")
	botPad := 1
	axisH := 1
	barH := max(1, height-2-axisH-botPad)
	if height < 5 {
		barH = max(1, height-3)
	}
	bars := pulseChartBars(hist, start, end, cpu, inner, barH, bar)
	axis := pulseChartAxis(start, end, inner)
	out := []string{top}
	for _, line := range bars {
		out = append(out, dimStyle.Render("│")+line+dimStyle.Render("│"))
	}
	out = append(out, dimStyle.Render("│")+dimStyle.Render(axis)+dimStyle.Render("│"))
	out = append(out, dimStyle.Render("└"+strings.Repeat("─", inner)+"┘"))
	for len(out) < height {
		out = append(out, strings.Repeat(" ", width))
	}
	if len(out) > height && height > 0 {
		out = out[:height]
	}
	for i, line := range out {
		out[i] = padVisual(line, width)
	}
	return out
}

func fitChartTitle(title string, inner int) string {
	t := " " + title + " "
	if lipgloss.Width(t) > inner {
		t = " " + clipLine(title, max(1, inner-2)) + " "
	}
	return t + strings.Repeat("─", max(0, inner-lipgloss.Width(t)))
}

func pulseSampleValue(s pulseSample, cpu bool) (used, of float64) {
	if cpu {
		return s.cpuUsed, s.cpuOf
	}
	return s.memUsed, s.memOf
}

func pulseChartBars(hist []pulseSample, start, end time.Time, cpu bool, width, height int, st lipgloss.Style) []string {
	if width < 1 || height < 1 {
		return nil
	}
	span := end.Sub(start)
	if span <= 0 {
		span = pulseChartWindow
	}
	vals := make([]float64, width)
	filled := make([]bool, width)
	maxV := 0.0
	for _, s := range hist {
		if !s.ok {
			continue
		}
		used, of := pulseSampleValue(s, cpu)
		if of > maxV {
			maxV = of
		}
		if used > maxV {
			maxV = used
		}
		off := s.at.Sub(start)
		if off < 0 || off > span {
			continue
		}
		x := int(off * time.Duration(width) / span)
		if x >= width {
			x = width - 1
		}
		if used < 0 {
			used = 0
		}
		if !filled[x] || used > vals[x] {
			vals[x] = used
		}
		filled[x] = true
	}
	if maxV <= 0 {
		maxV = 1
	}
	rows := make([]string, height)
	for y := 0; y < height; y++ {
		var b strings.Builder
		for x := 0; x < width; x++ {
			if !filled[x] {
				b.WriteByte(' ')
				continue
			}
			h := int((vals[x]/maxV)*float64(height) + 0.5)
			if vals[x] > 0 && h < 1 {
				h = 1
			}
			if height-y <= h {
				b.WriteString(st.Render("│"))
			} else {
				b.WriteByte(' ')
			}
		}
		rows[y] = b.String()
	}
	return rows
}

func pulseChartAxis(start, end time.Time, width int) string {
	if width < 5 {
		return strings.Repeat(" ", width)
	}
	span := end.Sub(start)
	if span <= 0 {
		span = pulseChartWindow
	}
	buf := []rune(strings.Repeat(" ", width))
	t0 := start.Truncate(pulseAxisEvery)
	if t0.Before(start) {
		t0 = t0.Add(pulseAxisEvery)
	}
	for t := t0; !t.After(end); t = t.Add(pulseAxisEvery) {
		label := t.Format("15:04")
		off := t.Sub(start)
		x := int(off * time.Duration(width) / span)
		if x < 0 {
			x = 0
		}
		if x+len(label) > width {
			x = max(0, width-len(label))
		}
		for i, r := range label {
			if x+i < width {
				buf[x+i] = r
			}
		}
	}
	return string(buf)
}

const (
	markOK   = markSquare + " "
	markWarn = "▲ "
	markErr  = "✖ "
	markDim  = "· "
)

func (m model) usageLine(what string, used, of float64, approx bool, text func(float64) string) string {
	return m.usageBar(what, used, of, approx, text, 24+20)
}

func (m model) usageBar(what string, used, of float64, approx bool, text func(float64) string, width int) string {
	barW := 24
	if width > 50 {
		barW = min(40, width-26)
	}
	if of <= 0 {
		return "  " + markDim + fmt.Sprintf("%-7s %s used (no limits or requests to compare with)\n", what, text(used))
	}
	pct := int(used * 100 / of)
	fill := min(barW, max(0, barW*pct/100))
	mark := markOK
	st := okStyle
	switch {
	case pct >= m.cfg.UI.MetricsCrit:
		mark = markErr
		st = errStyle
	case pct >= m.cfg.UI.MetricsWarn:
		mark = markWarn
		st = warnStyle
	}
	basis := "limits"
	if approx {
		basis = "requests ~"
	}
	bar := st.Render(strings.Repeat("━", fill)) + dimStyle.Render(strings.Repeat("─", barW-fill))
	return "  " + mark + fmt.Sprintf("%-7s ", what) + bar + fmt.Sprintf(" %3d%%  %s of %s (%s)\n", pct, text(used), text(of), basis)
}

func cpuText(milli float64) string {
	if milli < 1000 {
		return fmt.Sprintf("%.0fm", milli)
	}
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", milli/1000), "0"), ".")
}

func memText(b float64) string {
	const mi = 1024 * 1024
	if b >= 1024*mi {
		return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.2f", b/(1024*mi)), "0"), ".") + "Gi"
	}
	return fmt.Sprintf("%.0fMi", b/mi)
}

func colorPulse(line string) string {
	if strings.Contains(line, "\x1b") {
		return line
	}
	trim := strings.TrimLeft(line, " ")
	indent := line[:len(line)-len(trim)]
	st := lipgloss.Style{}
	switch {
	case strings.HasPrefix(trim, markOK):
		st = okStyle
	case strings.HasPrefix(trim, markWarn):
		st = warnStyle
	case strings.HasPrefix(trim, markErr):
		st = errStyle
	case strings.HasPrefix(trim, markDim):
		st = dimStyle
	case trim != "" && indent == "":
		return titleStyle.Render(line)
	default:
		return line
	}
	return indent + st.Render(trim)
}
