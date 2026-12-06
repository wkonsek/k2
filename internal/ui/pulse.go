package ui

import (
	"fmt"
	"sort"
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
	m.hydratePulseHist()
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
		cluster, _ := k.PulseCluster(kc, ctx)
		if len(cluster) > 0 {
			objs = append(objs, cluster...)
		}
		events, _ := k.WarningEvents(kc, ctx, ns)
		usage, err := k.TopPods(kc, ctx, ns)
		if err != nil {
			usage = nil
		}
		msg.pulse = kube.BuildPulse(objs, events, usage)
		msg.pulse.Cluster = k.PulseHealth(kc, ctx, ns, objs, events, cluster, usage, msg.at)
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
		m.noteClusterSince(m.kubeconfig, m.context, msg.pulse.Cluster.Since)
		m.notePulseSample(msg.at, msg.pulse)
		tiles := append(msg.pulse.Cluster.Tiles(), msg.pulse.Tiles(msg.ns == "")...)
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
	return append(m.pulse.Cluster.Tiles(), m.pulse.Tiles(m.namespace == "")...)
}

func (m model) clusterPulseTiles() []kube.PulseTile {
	return m.pulse.Cluster.Tiles()
}

func (m model) resourcePulseTiles() []kube.PulseTile {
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
	innerW, innerH := max(8, w-2), max(6, h-3)
	cluster := m.clusterPulseTiles()
	if m.vs.pulseSel < len(cluster) {
		return max(1, pulseClusterColCount(innerW, len(cluster)))
	}
	_, cols := layoutPulseTiles(m.resourcePulseTiles(), innerW, innerH, 0)
	return max(1, cols)
}

func (m *model) movePulseRow(dir int) {
	cluster := m.clusterPulseTiles()
	res := m.resourcePulseTiles()
	nC, nR := len(cluster), len(res)
	if nC+nR == 0 {
		return
	}
	w, h := m.paneBox(m.logID)
	innerW, innerH := max(8, w-2), max(6, h-3)
	cCols := max(1, pulseClusterColCount(innerW, nC))
	_, rCols := layoutPulseTiles(res, innerW, innerH, 0)
	rCols = max(1, rCols)
	sel := m.vs.pulseSel
	if sel < nC {
		next := sel + dir*cCols
		if next < 0 {
			return
		}
		if next >= nC {
			if dir < 0 || nR == 0 {
				return
			}
			col := sel % cCols
			if col >= rCols {
				col = rCols - 1
			}
			m.vs.pulseSel = nC + col
			return
		}
		m.vs.pulseSel = next
		return
	}
	idx := sel - nC
	next := idx + dir*rCols
	if next >= nR {
		return
	}
	if next < 0 {
		if dir > 0 || nC == 0 {
			return
		}
		col := idx % rCols
		if col >= cCols {
			col = cCols - 1
		}
		row := (nC - 1) / cCols
		dest := row*cCols + col
		if dest >= nC {
			dest = nC - 1
		}
		m.vs.pulseSel = dest
		return
	}
	m.vs.pulseSel = nC + next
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
	if t.Stage == "" {
		return m, nil
	}
	if t.Stage == "projects" {
		return m.openNamed("proj")
	}
	if t.ID == "tls" {
		m.namespace = ""
		if len(t.Names) == 1 {
			if !m.histSkip {
				m.rememberView()
			}
			ns, name := splitObjRef(t.Names[0])
			return m.openSecret(ns, name, false)
		}
	}
	next, cmd := m.openList(t.Stage, t.Kind)
	nm, ok := next.(model)
	if !ok {
		return next, cmd
	}
	if t.ID == "tls" {
		nm.namespace = ""
	}
	if len(t.Names) > 0 && (t.Fail > 0 || t.Alert) {
		nm.vs.failIDs = append([]string{}, t.Names...)
		nm.vs.failText = ""
		nm.vs.failLabel = t.Label
		if t.ID == "restarts" {
			nm.vs.sortCol, nm.vs.sortDesc = "RESTARTS", true
		}
		if t.ID == "events" {
			nm.vs.sortCol, nm.vs.sortDesc = "LAST SEEN", true
		}
		pick := t.Names[0]
		if nm.namespace != "" {
			pick = nameOf(pick)
		}
		nm.vs.pick = pick
	}
	return nm, cmd
}

func splitObjRef(ref string) (ns, name string) {
	if i := strings.LastIndex(ref, "/"); i >= 0 {
		return ref[:i], ref[i+1:]
	}
	return "", ref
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

func (m *model) hasFailFilter() bool {
	return len(m.vs.failIDs) > 0 || m.vs.failText != "" || m.vs.failLabel != ""
}

func (m *model) clearFailFilter(restore bool) bool {
	if !m.hasFailFilter() {
		m.vs.failIDs, m.vs.failText, m.vs.failLabel, m.vs.failSrc = nil, "", "", nil
		return false
	}
	src := m.vs.failSrc
	m.vs.failIDs, m.vs.failText, m.vs.failLabel, m.vs.failSrc = nil, "", "", nil
	if restore && len(src) > 0 && m.content.FilterState() == list.Unfiltered {
		setRows(&m.content, m.content.Title, src, m.vs, "")
	}
	return true
}

func (m *model) storeAndApplyFail(lst *list.Model, vs *viewState, header string, items []list.Item, pick string) []list.Item {
	vs.failSrc = append([]list.Item(nil), items...)
	if len(vs.failIDs) > 0 || vs.failText != "" {
		items = filterPulseItems(items, vs.failIDs, vs.failText)
	}
	setRows(lst, header, items, *vs, pick)
	return items
}

func (m model) failFilterStatus(n int) string {
	return failFilterMark(m.vs, m.kind, n)
}

func failFilterMark(vs viewState, kind string, n int) string {
	if vs.failLabel == "" {
		return ""
	}
	word := failKindWord(kind)
	return vs.failLabel + " · " + plural(n, word, word+"s") + " · esc clears"
}

func failKindWord(kind string) string {
	switch kube.BaseKind(kind) {
	case "pods":
		return "pod"
	case "events":
		return "event"
	case "secrets":
		return "secret"
	case "nodes":
		return "node"
	case "clusteroperators":
		return "operator"
	case "persistentvolumeclaims":
		return "pvc"
	case "deployments":
		return "deployment"
	case "statefulsets":
		return "statefulset"
	case "daemonsets":
		return "daemonset"
	case "jobs":
		return "job"
	case "cronjobs":
		return "cronjob"
	default:
		if kind == "" {
			return "item"
		}
		return kind
	}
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
	counts         map[string]int
}

type pulseTileExtra struct {
	delta int
	spark []int
}

const (
	pulseChartWindow = 2 * time.Hour
	pulseSparkWindow = 30 * time.Minute
	pulseAxisEvery   = 10 * time.Minute
)

func pulseScopeKey(kc, ctx, ns string) string {
	return kc + "\x00" + ctx + "\x00" + ns
}

func pulseCounts(p kube.Pulse) map[string]int {
	out := map[string]int{}
	for _, t := range p.Tiles(false) {
		out[t.ID] = t.Main
	}
	return out
}

func (m *model) notePulseSample(at time.Time, p kube.Pulse) {
	m.notePulseSampleAt(pulseScopeKey(m.kubeconfig, m.context, m.namespace), at, p)
}

func (m *model) notePulseSampleAt(key string, at time.Time, p kube.Pulse) {
	if at.IsZero() {
		at = now()
	}
	s := pulseSample{at: at, cpuUsed: p.CPUUsed, cpuOf: p.CPUOf, memUsed: p.MemUsed, memOf: p.MemOf, ok: p.Metrics, counts: pulseCounts(p)}
	if m.pulseLog == nil {
		m.pulseLog = map[string][]pulseSample{}
	}
	hist := append([]pulseSample{}, m.pulseLog[key]...)
	hist = sortPulseHist(append(hist, s))
	hist = trimPulseHist(hist, at, m.histRetain())
	m.pulseLog[key] = hist
	if pulseScopeKey(m.kubeconfig, m.context, m.namespace) == key {
		m.pulseHist = hist
	}
	m.persistMetricHistSoon()
}

func pulseCountSeries(hist []pulseSample, id string, since time.Time) []int {
	var out []int
	for _, s := range hist {
		if s.at.Before(since) {
			continue
		}
		if s.counts != nil {
			out = append(out, s.counts[id])
		}
	}
	return out
}

func pulseCountDelta(hist []pulseSample, id string) int {
	var vals []int
	for i := len(hist) - 1; i >= 0 && len(vals) < 2; i-- {
		if hist[i].counts != nil {
			vals = append(vals, hist[i].counts[id])
		}
	}
	if len(vals) < 2 {
		return 0
	}
	return vals[0] - vals[1]
}

func pulseTileTone(t kube.PulseTile) tone {
	if t.Unknown {
		return toneMuted
	}
	if t.Alert && t.Fail > 0 && (t.Healthy <= 0 || t.Fail*2 >= max(t.Total, 1)) {
		return toneErr
	}
	if t.Alert {
		return toneWarn
	}
	if t.Total <= 0 {
		return toneMuted
	}
	if t.Healthy >= t.Total {
		return toneOK
	}
	if t.Healthy <= 0 || t.Fail*2 >= t.Total {
		return toneErr
	}
	return toneWarn
}

func pulseTileParts(width int) (spark, bar bool, h int) {
	h = 4
	if width >= 12 {
		bar = true
		h++
	}
	if width >= 16 {
		spark = true
		h++
	}
	return
}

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

func pulseClusterColCount(width, n int) int {
	if n < 1 {
		return 1
	}
	maxCols := max(1, (width+1)/13)
	if maxCols > 10 {
		maxCols = 10
	}
	if n <= maxCols {
		if n == 10 && maxCols >= 5 {
			return 5
		}
		return n
	}
	if n == 10 && maxCols >= 5 {
		return 5
	}
	half := (n + 1) / 2
	if maxCols >= half && half > 1 {
		return half
	}
	if n%maxCols == 1 && maxCols > 1 {
		return maxCols - 1
	}
	return maxCols
}

func pulseClusterParts(width int) (bar bool, h int) {
	h = 5
	if width >= 10 {
		bar = true
		h++
	}
	return
}

func pulseTextBlock(s string, rows int) []string {
	if rows < 1 {
		rows = 1
	}
	out := make([]string, rows)
	if s != "" {
		s = " " + s + " "
	}
	out[rows/2] = s
	return out
}

func layoutClusterTiles(tiles []kube.PulseTile, width, height, sel int, extras []pulseTileExtra) (lines []string, cols int) {
	if width < 8 || len(tiles) == 0 {
		return nil, 1
	}
	cols = pulseClusterColCount(width, len(tiles))
	if cols > len(tiles) {
		cols = len(tiles)
	}
	gap := 1
	base := (width - (cols-1)*gap) / cols
	extraW := (width - (cols-1)*gap) - base*cols
	widths := make([]int, cols)
	for i := 0; i < cols; i++ {
		widths[i] = base
		if i < extraW {
			widths[i]++
		}
	}
	_, baseH := pulseClusterParts(widths[0])
	rowsN := (len(tiles)-1)/cols + 1
	pad := 0
	if (baseH+2)*rowsN+(rowsN-1) <= height {
		pad = 1
	}
	tileH := baseH + 2*pad
	var grid []string
	for i := 0; i < len(tiles); i += cols {
		end := min(len(tiles), i+cols)
		rowTiles := tiles[i:end]
		var bodies [][]string
		var ws []int
		for j, t := range rowTiles {
			w := widths[j]
			bar, _ := pulseClusterParts(w)
			var ex pulseTileExtra
			if i+j < len(extras) {
				ex = extras[i+j]
			}
			bodies = append(bodies, renderPulseTile(t, ex, w, sel == i+j, false, bar, true, pad))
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
			rows := (len(tiles)-1)/cols + 1
			if tileH*rows+(rows-1) <= height {
				grid = append(grid, strings.Repeat(" ", width))
			}
		}
	}
	return grid, cols
}

func layoutPulseTiles(tiles []kube.PulseTile, width, height, sel int, extras ...[]pulseTileExtra) (lines []string, cols int) {
	if width < 8 || len(tiles) == 0 {
		return nil, 1
	}
	cols = pulseColCountFor(width, len(tiles))
	if cols > len(tiles) {
		cols = len(tiles)
	}
	gap := 1
	base := (width - (cols-1)*gap) / cols
	extraW := (width - (cols-1)*gap) - base*cols
	widths := make([]int, cols)
	for i := 0; i < cols; i++ {
		widths[i] = base
		if i < extraW {
			widths[i]++
		}
	}
	var extra []pulseTileExtra
	if len(extras) > 0 {
		extra = extras[0]
	}
	_, _, baseH := pulseTileParts(widths[0])
	rowsN := (len(tiles)-1)/cols + 1
	pad := 0
	if (baseH+2)*rowsN+(rowsN-1) <= height {
		pad = 1
	}
	tileH := baseH + 2*pad
	var grid []string
	for i := 0; i < len(tiles); i += cols {
		end := min(len(tiles), i+cols)
		rowTiles := tiles[i:end]
		var bodies [][]string
		var ws []int
		for j, t := range rowTiles {
			w := widths[j]
			spark, bar, _ := pulseTileParts(w)
			var ex pulseTileExtra
			if i+j < len(extra) {
				ex = extra[i+j]
			}
			bodies = append(bodies, renderPulseTile(t, ex, w, sel == i+j, spark, bar, false, pad))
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
			rows := (len(tiles)-1)/cols + 1
			if tileH*rows+(rows-1) <= height {
				grid = append(grid, strings.Repeat(" ", width))
			}
		}
	}
	return grid, cols
}

func pulseSpark(vals []int, width int) string {
	if width < 2 || len(vals) == 0 {
		return ""
	}
	blocks := []rune("▁▂▃▄▅")
	minV, maxV := vals[0], vals[0]
	for _, v := range vals {
		if v < minV {
			minV = v
		}
		if v > maxV {
			maxV = v
		}
	}
	var b strings.Builder
	n := len(vals)
	lo, hi, flat := sparkScale(minV, maxV)
	span := hi - lo
	for i := 0; i < width; i++ {
		idx := 0
		if n > 1 {
			idx = i * (n - 1) / max(1, width-1)
		}
		if flat || span <= 0 {
			b.WriteRune('▁')
			continue
		}
		level := (vals[idx] - lo) * (len(blocks) - 1) / span
		if vals[idx] > lo && level < 1 {
			level = 1
		}
		if level < 0 {
			level = 0
		}
		if level > len(blocks)-1 {
			level = len(blocks) - 1
		}
		b.WriteRune(blocks[level])
	}
	return b.String()
}

func pulseSparkStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(mixHex(th.Bg, th.Accent, 2, 5))
}

func pulseHealthBar(t kube.PulseTile, width int, tn tone) string {
	if width < 3 {
		return ""
	}
	if t.Total <= 0 {
		return dimStyle.Render(strings.Repeat("─", width))
	}
	fill := int(float64(width)*float64(t.Healthy)/float64(t.Total) + 0.5)
	if fill < 0 {
		fill = 0
	}
	if fill > width {
		fill = width
	}
	st := okStyle
	switch tn {
	case toneWarn:
		st = warnStyle
	case toneErr:
		st = errStyle
	}
	return st.Render(strings.Repeat("━", fill)) + dimStyle.Render(strings.Repeat("─", width-fill))
}

func pulseFillStyle(tn tone, selected bool) lipgloss.Style {
	bg, fg := mixHex(th.Bg, th.Accent, 1, 8), th.OK
	switch tn {
	case toneWarn:
		bg, fg = mixHex(th.Bg, th.Warn, 1, 5), th.Warn
	case toneErr:
		bg, fg = mixHex(th.Bg, th.Danger, 1, 5), th.Danger
	case toneMuted:
		fg = th.Muted
	}
	if selected {
		bg, fg = th.Accent, th.Bg
		switch tn {
		case toneWarn:
			bg = th.Warn
		case toneErr:
			bg = th.Danger
		}
	}
	return lipgloss.NewStyle().Foreground(fg).Background(bg).Bold(true)
}

func renderPulseTile(t kube.PulseTile, ex pulseTileExtra, width int, selected, spark, bar, caption bool, pad int) []string {
	if width < 1 {
		return nil
	}
	tn := pulseTileTone(t)
	delta := ""
	if t.Text == "" && ex.delta > 0 {
		delta = "▲" + fmt.Sprintf("%d", ex.delta)
	} else if t.Text == "" && ex.delta < 0 {
		delta = "▼" + fmt.Sprintf("%d", -ex.delta)
	}
	deltaSt := okStyle
	if ex.delta < 0 {
		deltaSt = errStyle
	}
	num := pulseDigitRows(t, selected)
	numW := pulseDigitWidth(num)
	dW := lipgloss.Width(delta)
	gap := 0
	if delta != "" {
		gap = 1
	}
	blockW := numW
	if dW > 0 {
		blockW = numW + gap + dW
	}
	if blockW > width {
		delta, dW, gap = "", 0, 0
		blockW = numW
		if blockW > width {
			blockW = width
		}
	}
	padL := max(0, (width-blockW)/2)
	var out []string
	for i := 0; i < pad; i++ {
		out = append(out, strings.Repeat(" ", width))
	}
	for r := 0; r < 3; r++ {
		plain := num[r]
		if dW > 0 {
			tail := strings.Repeat(" ", dW)
			if r == 1 {
				plain = num[r] + strings.Repeat(" ", gap) + deltaSt.Render(padVisual(delta, dW))
			} else {
				plain = num[r] + strings.Repeat(" ", gap) + tail
			}
		}
		line := strings.Repeat(" ", padL) + plain
		out = append(out, padVisual(line, width))
	}
	for i := 0; i < pad; i++ {
		out = append(out, strings.Repeat(" ", width))
	}
	if spark {
		line := pulseSpark(ex.spark, width)
		if line == "" {
			line = strings.Repeat(" ", width)
		} else {
			line = pulseSparkStyle().Render(line)
		}
		out = append(out, padVisual(line, width))
	}
	if bar {
		out = append(out, padVisual(pulseHealthBar(t, width, tn), width))
	}
	label := centerText(t.Label, width)
	if selected {
		out = append(out, pulseSelStyle.Render(label))
	} else {
		st := dimStyle
		switch tn {
		case toneWarn:
			st = warnStyle
		case toneErr:
			st = errStyle
		}
		out = append(out, st.Render(label))
	}
	if caption {
		out = append(out, dimStyle.Render(centerText(t.Caption, width)))
	}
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
	cap := max(7, totalH/3)
	if cap > 9 {
		cap = 9
	}
	if left > cap {
		return cap
	}
	return left
}

func (m model) pulseTileExtras() []pulseTileExtra {
	tiles := m.pulseTiles()
	out := make([]pulseTileExtra, len(tiles))
	cut := now().Add(-pulseSparkWindow)
	for i, t := range tiles {
		out[i] = pulseTileExtra{
			delta: pulseCountDelta(m.pulseHist, t.ID),
			spark: pulseCountSeries(m.pulseHist, t.ID, cut),
		}
	}
	return out
}

func (m model) pulseBody(innerW int) string {
	h := m.boxH
	if h <= 0 {
		_, h = m.paneBox(m.logID)
	}
	bodyH := max(6, h)
	cluster := m.clusterPulseTiles()
	res := m.resourcePulseTiles()
	extras := m.pulseTileExtras()
	chartH := 8
	if bodyH < 30 {
		chartH = max(5, bodyH/4)
	}
	gridH := max(8, bodyH-chartH-1)
	var b strings.Builder
	used := 0
	if len(cluster) > 0 {
		ch := max(6, gridH/3)
		if len(res) == 0 {
			ch = gridH
		}
		cgrid, _ := layoutClusterTiles(cluster, innerW, ch, m.vs.pulseSel, extras)
		for _, line := range cgrid {
			b.WriteString(line + "\n")
		}
		used += len(cgrid)
		if len(res) > 0 && len(cgrid) > 0 {
			b.WriteString(strings.Repeat(" ", innerW) + "\n")
			used++
		}
	}
	rSel := m.vs.pulseSel - len(cluster)
	var rex []pulseTileExtra
	if len(extras) > len(cluster) {
		rex = extras[len(cluster):]
	}
	rgrid, _ := layoutPulseTiles(res, innerW, max(0, gridH-used), rSel, rex)
	for _, line := range rgrid {
		b.WriteString(line + "\n")
	}
	used += len(rgrid)
	if pad := gridH - used; pad > 0 {
		b.WriteString(strings.Repeat("\n", min(1, pad)))
	}
	charts := renderPulseCharts(m.pulseHist, m.pulse, innerW, pulseChartHeight(bodyH, used))
	for i, line := range charts {
		b.WriteString(line)
		if i < len(charts)-1 {
			b.WriteString("\n")
		}
	}
	return padLines(strings.TrimRight(b.String(), "\n"), bodyH)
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
	hist = sortPulseHist(hist)
	end := now()
	if len(hist) > 0 && hist[len(hist)-1].at.After(end) {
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

func chartScale(minV, maxV, of float64) (lo, hi float64) {
	if maxV < minV {
		minV, maxV = maxV, minV
	}
	if minV < 0 {
		minV = 0
	}
	obs := maxV - minV
	minSpan := 0.0
	if of > 0 {
		minSpan = of * 0.1
	}
	if minSpan <= 0 {
		minSpan = max(maxV, 1) * 0.1
	}
	if minSpan <= 0 {
		minSpan = 1
	}
	span := obs
	if span > 0 {
		span *= 1.4
	}
	if span < minSpan {
		span = minSpan
	}
	if of > 0 && (obs <= minSpan || minV <= of*0.15) {
		hi = of
		if maxV > hi {
			hi = maxV
		}
		return 0, hi
	}
	lo = minV - (span-obs)/2
	hi = lo + span
	if lo < 0 {
		lo = 0
		hi = max(span, maxV)
	}
	if hi <= lo {
		hi = lo + minSpan
	}
	return lo, hi
}

func sparkScale(minV, maxV int) (lo, hi int, flat bool) {
	if maxV < minV {
		minV, maxV = maxV, minV
	}
	if minV == maxV {
		return minV, maxV, true
	}
	obs := maxV - minV
	minSpan := max(obs, max(2, (maxV+9)/10))
	lo = maxV - minSpan
	if minV < lo {
		lo = minV
	}
	if lo < 0 {
		lo = 0
	}
	hi = lo + minSpan
	if maxV > hi {
		hi = maxV
	}
	return lo, hi, false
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
	minV, maxV, of := 0.0, 0.0, 0.0
	n := 0
	for _, s := range hist {
		if !s.ok {
			continue
		}
		used, cap := pulseSampleValue(s, cpu)
		if used < 0 {
			used = 0
		}
		off := s.at.Sub(start)
		if off < 0 || off > span {
			continue
		}
		x := chartColumn(off, span, width)
		if !filled[x] || used > vals[x] {
			vals[x] = used
		}
		filled[x] = true
		if n == 0 || used < minV {
			minV = used
		}
		if n == 0 || used > maxV {
			maxV = used
		}
		if cap > of {
			of = cap
		}
		n++
	}
	lo, hi := chartScale(minV, maxV, of)
	blocks := []rune(" ▁▂▃▄▅▆▇█")
	rows := make([]string, height)
	steps := height * 8
	for y := 0; y < height; y++ {
		var b strings.Builder
		bandLo, bandHi := (height-y-1)*8, (height-y)*8
		for x := 0; x < width; x++ {
			if !filled[x] {
				b.WriteByte(' ')
				continue
			}
			var h int
			if hi > lo {
				h = int((vals[x]-lo)/(hi-lo)*float64(steps) + 0.5)
				if vals[x] > lo && h < 1 {
					h = 1
				}
			}
			if h < 0 {
				h = 0
			}
			if h > steps {
				h = steps
			}
			var ch rune
			switch {
			case h >= bandHi:
				ch = '█'
			case h <= bandLo:
				ch = ' '
			default:
				ch = blocks[h-bandLo]
			}
			if ch == ' ' {
				b.WriteByte(' ')
			} else if ch == '█' {
				b.WriteString(st.Background(st.GetForeground()).Render(string(ch)))
			} else {
				b.WriteString(st.Render(string(ch)))
			}
		}
		rows[y] = b.String()
	}
	return rows
}

func chartColumn(off, span time.Duration, width int) int {
	if width <= 1 || span <= 0 {
		return 0
	}
	x := int(float64(off) / float64(span) * float64(width))
	return min(max(x, 0), width-1)
}

func sortPulseHist(hist []pulseSample) []pulseSample {
	if sort.SliceIsSorted(hist, func(i, j int) bool { return hist[i].at.Before(hist[j].at) }) {
		return hist
	}
	out := append([]pulseSample{}, hist...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].at.Before(out[j].at) })
	return out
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
	type mark struct {
		x     int
		label string
	}
	var marks []mark
	for t := t0; !t.After(end); t = t.Add(pulseAxisEvery) {
		label := t.Format("15:04")
		x := chartColumn(t.Sub(start), span, width)
		if x < 0 {
			x = 0
		}
		if x+len(label) > width {
			x = max(0, width-len(label))
		}
		marks = append(marks, mark{x, label})
	}
	kept := marks[:0]
	for i, m := range marks {
		last := i == len(marks)-1
		if last && len(kept) > 0 && m.x <= kept[len(kept)-1].x+len(kept[len(kept)-1].label) {
			kept = kept[:len(kept)-1]
		}
		if len(kept) > 0 && m.x <= kept[len(kept)-1].x+len(kept[len(kept)-1].label) {
			if !last {
				continue
			}
		}
		kept = append(kept, m)
	}
	for _, m := range kept {
		for i, r := range m.label {
			if m.x+i < width {
				buf[m.x+i] = r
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
