package ui

import (
	"fmt"
	"strings"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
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
	scope := or(m.namespace, "all namespaces")
	m.subject = "pulse " + scope
	m.logText = ""
	m.logStick, m.logAt = false, 0
	m.stage = "pulse"
	m.status = "pulse of " + scope + " · refreshed every " + plural(max(1, m.cfg.UI.RefreshEvery), "second", "seconds")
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

const (
	markOK   = markSquare + " "
	markWarn = "▲ "
	markErr  = "✖ "
	markDim  = "· "
)

func pulseCompact(width, height int) bool {
	return width < 60 || height < 16
}

func pulseDigitRows(width, height int) int {
	if pulseCompact(width, height) {
		if height < 10 {
			return 1
		}
		return 3
	}
	return 5
}

func pulseTileHeight(rows int) int {
	if rows == 1 {
		return 4
	}
	return rows + 3
}

func fitPulseDigitRows(n, cols, width, height int) int {
	if cols < 1 {
		cols = 1
	}
	start := pulseDigitRows(width, height)
	for _, rows := range []int{start, 5, 3, 1} {
		if rows > start {
			continue
		}
		r := (n + cols - 1) / cols
		total := r*pulseTileHeight(rows) + max(0, r-1) + 4
		if total <= height || rows == 1 {
			return rows
		}
	}
	return 1
}

func pulseMinTile(digitW, rows int) int {
	minW := digitW + 6
	if rows == 1 {
		minW = max(12, digitW+8)
	}
	return max(12, minW)
}

func layoutPulseTiles(tiles []kube.PulseTile, width, height, sel int) (lines []string, cols int) {
	if width < 8 || len(tiles) == 0 {
		return nil, 1
	}
	rows := pulseDigitRows(width, height)
	maxDigits := 1
	for _, t := range tiles {
		n := len(fmt.Sprintf("%d", t.Main))
		if n > maxDigits {
			maxDigits = n
		}
	}
	digitW := pulseNumberWidth(pow10(maxDigits)-1, max(rows, 3))
	if rows == 1 {
		digitW = maxDigits
	}
	gap := 1
	minW := pulseMinTile(digitW, rows)
	for _, t := range tiles {
		if n := lipgloss.Width(t.Label) + 2; n > minW {
			minW = n
		}
	}
	if minW > width {
		minW = width
	}
	cols = max(1, (width+gap)/(minW+gap))
	if cols > len(tiles) {
		cols = len(tiles)
	}
	rows = fitPulseDigitRows(len(tiles), cols, width, height)
	base := (width - (cols-1)*gap) / cols
	extra := (width - (cols-1)*gap) - base*cols
	widths := make([]int, cols)
	for i := 0; i < cols; i++ {
		widths[i] = base
		if i < extra {
			widths[i]++
		}
	}
	tileH := rows + 3
	if rows == 1 {
		tileH = 4
	}
	var grid []string
	for i := 0; i < len(tiles); i += cols {
		end := min(len(tiles), i+cols)
		rowTiles := tiles[i:end]
		var bodies [][]string
		var ws []int
		for j, t := range rowTiles {
			w := widths[j]
			bodies = append(bodies, renderPulseTile(t, w, rows, sel == i+j))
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
			grid = append(grid, strings.Repeat(" ", width))
		}
	}
	return grid, cols
}

func pow10(n int) int {
	v := 1
	for i := 0; i < n; i++ {
		v *= 10
	}
	return v
}

func renderPulseTile(t kube.PulseTile, width, rows int, selected bool) []string {
	inner := max(1, width-2)
	var digits []string
	if rows == 1 {
		digits = []string{fmt.Sprintf("%d", t.Main)}
	} else {
		digits = pulseNumber(t.Main, rows)
	}
	fail := ""
	if t.Fail > 0 {
		fail = fmt.Sprintf("%d", t.Fail)
	}
	failW := lipgloss.Width(fail)
	digitW := 0
	for _, d := range digits {
		if w := lipgloss.Width(d); w > digitW {
			digitW = w
		}
	}
	contentW := digitW
	if failW > 0 {
		contentW += 1 + failW
	}
	padL := max(0, (inner-contentW)/2)
	var innerLines []string
	for i, d := range digits {
		line := strings.Repeat(" ", padL) + d
		if i == 0 && fail != "" {
			line += " " + fail
		}
		innerLines = append(innerLines, padVisual(line, inner))
	}
	innerLines = append(innerLines, padVisual(centerText(t.Label, inner), inner))
	border, title := dimStyle, dimStyle
	numStyle := okStyle
	failStyle := errStyle
	if t.Fail > 0 || t.Alert {
		numStyle = warnStyle
		if t.Fail > 0 || (t.Alert && t.Main > 0) {
			numStyle = okStyle
			if t.Alert && t.Fail == 0 {
				numStyle = warnStyle
			}
		}
	}
	if selected {
		border = selectedItemStyle
		title = selectedItemStyle
	}
	top := border.Render("┌") + strings.Repeat("─", inner) + border.Render("┐")
	bot := border.Render("└") + strings.Repeat("─", inner) + border.Render("┘")
	if selected {
		top = border.Render("┌" + strings.Repeat("─", inner) + "┐")
		bot = border.Render("└" + strings.Repeat("─", inner) + "┘")
	}
	out := []string{top}
	for i, line := range innerLines {
		plain := line
		painted := plain
		if i < len(digits) {
			painted = paintDigitLine(plain, digits[i], fail, i == 0, numStyle, failStyle, selected)
		} else {
			st := title
			if selected {
				painted = st.Render(plain)
			} else {
				painted = dimStyle.Render(plain)
			}
		}
		if selected {
			out = append(out, border.Render("│"+plain+"│"))
			continue
		}
		out = append(out, border.Render("│")+painted+border.Render("│"))
	}
	out = append(out, bot)
	return out
}

func paintDigitLine(plain, digit, fail string, first bool, numStyle, failStyle lipgloss.Style, selected bool) string {
	if selected {
		return selectedItemStyle.Render(plain)
	}
	idx := strings.Index(plain, digit)
	if idx < 0 {
		return numStyle.Render(plain)
	}
	head := plain[:idx]
	rest := plain[idx+len(digit):]
	out := head + numStyle.Render(digit)
	if first && fail != "" && strings.Contains(rest, fail) {
		fi := strings.Index(rest, fail)
		out += rest[:fi] + failStyle.Render(fail) + rest[fi+len(fail):]
		return out
	}
	return out + rest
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

func (m model) pulseBody(innerW int) string {
	h := m.boxH
	if h <= 0 {
		_, h = m.paneBox(m.logID)
	}
	bodyH := max(6, h)
	tiles := m.pulseTiles()
	grid, _ := layoutPulseTiles(tiles, innerW, bodyH, m.vs.pulseSel)
	var b strings.Builder
	for _, line := range grid {
		b.WriteString(line + "\n")
	}
	b.WriteString("\n")
	if !m.pulse.Metrics {
		b.WriteString(dimStyle.Render(clipLine("  no metrics (metrics-server not available)", innerW)) + "\n")
	} else {
		b.WriteString(m.usageBar("cpu", m.pulse.CPUUsed, m.pulse.CPUOf, m.pulse.CPUApprox, cpuText, innerW))
		b.WriteString(m.usageBar("memory", m.pulse.MemUsed, m.pulse.MemOf, m.pulse.MemApprox, memText, innerW))
	}
	return strings.TrimRight(b.String(), "\n")
}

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
