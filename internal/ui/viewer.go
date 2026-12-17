package ui

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) fetchYAML(id, ns string) tea.Cmd {
	kind := m.kind
	pane := m.logID
	kc, ctx := m.kubeconfig, m.context
	ns, name := kube.SplitRef(id, ns)
	if ns == "" {
		ns = m.namespace
	}
	return func() tea.Msg {
		text, err := m.k.YAML(kc, ctx, kind, name, ns)
		if err != nil {
			return yamlMsg{id: pane, err: err}
		}
		return yamlMsg{id: pane, text: text}
	}
}

func helmOwnedYAML(vs viewState) bool {
	return vs.vback == "helm" || vs.vback == "helmhist" || vs.vback == "helminstall"
}

func (m *model) applyYAML(msg yamlMsg) {
	set := func(stage, vback, text, status, kind *string, l *load, vs *viewState) {
		*l = load{}
		if *stage != "yaml" || helmOwnedYAML(*vs) {
			return
		}
		if msg.err != nil {
			*stage = or(*vback, "res")
			*vback = ""
			*status = m.errLine(msg.err)
			return
		}
		*text = msg.text
		*status = *kind
	}
	if m.logID == msg.id {
		set(&m.stage, &m.vs.vback, &m.logText, &m.status, &m.kind, &m.load, &m.vs)
		return
	}
	for i := range m.panes {
		p := &m.panes[i]
		if p.logID != msg.id {
			continue
		}
		set(&p.stage, &p.vs.vback, &p.logText, &p.status, &p.kind, &p.load, &p.vs)
		return
	}
}

func (m model) viewing() bool {
	return m.stage == "logs" || m.stage == "yaml" || m.stage == "view" || m.stage == "kout" || m.stage == "describe" ||
		m.stage == "mlogs" || m.stage == "hdiff" || m.stage == "htpl" || m.stage == "kindlog"
}

func (m model) textRows() int {
	_, h := m.paneBox(m.logID)
	rows := h - 4
	if rows < 4 {
		rows = 4
	}
	return rows
}

func (m model) textLines() []string {
	if m.copy != nil && m.shellYank != nil {
		return m.shellYank
	}
	if m.logFilterOn() && strings.TrimSpace(m.logText) != "" {
		lines := m.filteredLogLines()
		if len(lines) == 0 {
			return []string{"no line matches the filter " + m.vs.logFilter}
		}
		return lines
	}
	text := strings.TrimRight(m.logText, "\n")
	if text == "" {
		if m.stage == "logs" {
			return []string{"waiting for logs…"}
		}
		if m.stage == "mlogs" {
			if v := m.vs.ml; v != nil && v.filter != "" && len(v.lines) > 0 {
				return []string{"no line matches the filter " + v.filter}
			}
			return []string{"waiting for logs…"}
		}
		return []string{"empty"}
	}

	return strings.Split(sanitizeText(text), "\n")
}

func (m *model) scroll(delta int) {
	w := m.viewerWidth()
	if m.paintsViewport() {
		m.scrollOffset(delta, m.visualCount(w))
		return
	}
	vis := m.visualLines(w)
	total := len(vis)
	rows := m.textRows()
	maxTop := total - rows
	if maxTop < 1 {
		if m.canFollow() {
			m.logStick = true
			m.clearLogHold()
			m.flushPending()
		} else {
			m.logStick = false
		}
		m.logAt = 0
		return
	}
	top := m.shownTop(vis, rows)
	top += delta
	if top < 0 {
		top = 0
	}
	if top >= maxTop {
		top = maxTop
		if m.canFollow() {
			m.logStick = true
			m.logAt = 0
			m.clearLogHold()
			m.flushPending()
			return
		}
		m.logStick = false
		m.logAt = top
		return
	}
	m.logStick = false
	m.logAt = top
	m.pinLog(vis, top)
}

func (m *model) scrollOffset(delta, total int) {
	rows := m.textRows()
	maxTop := total - rows
	if maxTop < 1 {
		m.logStick = false
		m.logAt = 0
		return
	}
	top := m.viewTop(total, rows)
	top += delta
	if top < 0 {
		top = 0
	}
	if top > maxTop {
		top = maxTop
	}
	m.logStick = false
	m.logAt = top
}

func (m model) viewTop(total, rows int) int {
	if total <= rows {
		return 0
	}
	top := m.logAt
	if m.logStick && m.canFollow() {
		top = total - rows
	}
	return max(0, min(top, total-rows))
}

func (m model) shownTop(lines []vline, rows int) int {
	total := len(lines)
	if total <= rows {
		return 0
	}
	if m.logStick && m.canFollow() {
		return total - rows
	}
	if m.vs.logHold && (m.stage == "logs" || m.stage == "mlogs") {
		if at := findVisual(lines, m.vs.logLine, m.vs.logSub); at >= 0 {
			return max(0, min(at, total-rows))
		}
	}
	return max(0, min(m.logAt, total-rows))
}

func (m *model) clearLogHold() {
	m.vs.logHold = false
	m.vs.logLine = 0
	m.vs.logSub = 0
}

func (m *model) pinLog(vis []vline, top int) {
	if m.stage != "logs" && m.stage != "mlogs" {
		return
	}
	line, sub := anchorAt(vis, top)
	m.vs.logHold = true
	m.vs.logLine = line
	m.vs.logSub = sub
}

func anchorAt(vis []vline, top int) (int, int) {
	if len(vis) == 0 {
		return 0, 0
	}
	if top < 0 {
		top = 0
	}
	if top >= len(vis) {
		top = len(vis) - 1
	}
	sub := 0
	i := top
	for i > 0 && vis[i].num < 0 {
		i--
		sub++
	}
	if vis[i].num >= 0 {
		return vis[i].num, sub
	}
	return 0, 0
}

func findVisual(vis []vline, line, sub int) int {
	if line < 0 {
		return 0
	}
	for i, row := range vis {
		if row.num != line {
			continue
		}
		at := i + sub
		for k := i + 1; k < len(vis) && k <= at; k++ {
			if vis[k].num >= 0 {
				return k - 1
			}
		}
		if at >= len(vis) {
			return len(vis) - 1
		}
		return at
	}
	return -1
}

func (m model) logsBody(innerW int) string {
	if m.load.blocks() {
		return m.loadingBlock(innerW)
	}
	if m.stage == "logs" && !m.vs.logPrev && strings.TrimSpace(m.logText) == "" && !m.vs.logErr {
		return dimStyle.Render("follow    "+m.scrollKeys()) + "\n\n" + itemStyle.Render("no log lines yet, waiting\u2026") + "\n"
	}
	rows := m.textRows()
	var shown []vline
	var top, total int
	if m.paintsViewport() {
		total = m.visualCount(innerW)
		top = m.viewTop(total, rows)
		shown = m.visualWindow(innerW, top, rows)
	} else {
		lines := m.visualLines(innerW)
		total = len(lines)
		top = m.shownTop(lines, rows)
		end := min(total, top+rows)
		shown = lines[top:end]
	}
	logical := m.logicalLines(innerW)
	wrapNote := m.wrapNote()
	var b strings.Builder
	if m.stage == "mlogs" {
		b.WriteString(padPlain(dimStyle.Render(m.mlogHeader(lineSpan(shown, logical))), innerW) + "\n")
		gutter := logGutter(logical)
		room := logRoom(innerW, logical)
		for _, l := range shown {
			if l.num == logMarkNum {
				b.WriteString(logMarkBar(innerW) + "\n")
				continue
			}
			num := strings.Repeat(" ", gutter)
			if l.num >= 0 {
				num = fmt.Sprintf("%*d", gutter, l.num+1)
			}
			b.WriteString(padPlain(dimStyle.Render(num)+" "+clipLine(l.text, room), innerW) + "\n")
		}
		return b.String()
	}
	if m.stage == "yaml" || m.stage == "view" || m.stage == "kout" || m.stage == "describe" || m.stage == "hdiff" || m.stage == "htpl" || m.stage == "kindlog" {
		mark := m.scrollKeys()
		if total > rows {
			mark = fmt.Sprintf("%s  %d-%d", m.scrollKeys(), top+1, top+len(shown))
		}
		mark += "    " + wrapNote
		if src := m.sealSource(); src != "" {
			mark += "    sealed with " + src
		}
		if m.stage == "htpl" {
			back := "esc"
			if !m.cfg.Keys.Back.Has("esc") {
				back = m.cfg.Keys.Back.Label()
			}
			mark += "    " + m.cfg.Keys.Select.Label() + " confirm    " + back + " back"
		}
		if m.stage == "kout" && m.ran.set {
			b.WriteString(padPlain(m.ran.header()+dimStyle.Render("    "+mark), innerW) + "\n")
		} else {
			b.WriteString(padPlain(dimStyle.Render(mark), innerW) + "\n")
		}
		for _, l := range shown {
			b.WriteString(padPlain(clipLine(l.text, innerW), innerW) + "\n")
		}
		return b.String()
	}
	mode := "follow"
	if !m.logStick {
		mode = "paused"
		if m.vs.logNew > 0 {
			mode += fmt.Sprintf(" +%d new", m.vs.logNew)
		}
	}
	if m.vs.logPrev {
		mode = "previous"
	}
	filterNote := ""
	if m.logFilterOn() {
		filterNote = "    " + m.cfg.Keys.Search.Short() + m.vs.logFilter
	}
	b.WriteString(padPlain(dimStyle.Render(fmt.Sprintf("%s  %s    %s    %s"+filterNote+"    %s copy mode    %s mark    %s %s    %s previous    %s 30m    %s 60m", mode, lineSpan(shown, logical), m.scrollKeys(), wrapNote, m.cfg.Keys.CopyMode.Short(), m.cfg.Keys.LogMark.Short(), m.cfg.Keys.Vim.Short(), m.editorTool(), m.cfg.Keys.Previous.Short(), m.cfg.Keys.Log30.Short(), m.cfg.Keys.Log60.Short())), innerW) + "\n")
	gutter := logGutter(logical)
	room := logRoom(innerW, logical)
	for _, l := range shown {
		if l.num == logMarkNum {
			b.WriteString(logMarkBar(innerW) + "\n")
			continue
		}
		num := strings.Repeat(" ", gutter)
		if l.num >= 0 {
			num = fmt.Sprintf("%*d", gutter, l.num+1)
		}
		b.WriteString(padPlain(dimStyle.Render(num)+" "+clipLine(l.text, room), innerW) + "\n")
	}
	return b.String()
}

func (m model) fetchLogs() tea.Cmd {
	return fetchLogs(m.k, m.cfg.Logs.Tail, m.logID, m.logPod, m.namespace, m.kubeconfig, m.context, m.logSince, m.vs.logOpts())
}

func (m model) openLogRange(hour bool) (tea.Model, tea.Cmd) {
	label := "30m"
	if hour {
		label = "60m"
	}
	m.status = "loading last " + label + "…"
	m.vs.logPager = true
	id := m.logID
	ns, name := kube.SplitRef(m.logPod, m.namespace)
	kc, ctx, opt := m.kubeconfig, m.context, m.vs.logOpts()
	spin := m.startLoad("loading last "+label, true)
	return m, tea.Batch(spin, func() tea.Msg {
		out, err := m.k.SinceLogs(name, ns, kc, ctx, label, opt)
		if err != nil {
			return logRangeMsg{pane: id, err: err}
		}
		f, err := os.CreateTemp("", "k2-*.log")
		if err != nil {
			return logRangeMsg{pane: id, err: err}
		}
		if len(out) == 0 {
			out = []byte("(no logs in the last " + label + ")\n")
		}
		if _, err := f.Write(out); err != nil {
			f.Close()
			os.Remove(f.Name())
			return logRangeMsg{pane: id, err: err}
		}
		f.Close()
		return logRangeMsg{pane: id, path: f.Name(), label: label}
	})
}

func (v viewState) logOpts() kube.LogOpts {
	return kube.LogOpts{Container: v.logCont, Previous: v.logPrev}
}

func logKey(podRef string, opt kube.LogOpts) string {
	return fmt.Sprintf("%s|%s|%v", podRef, opt.Container, opt.Previous)
}

func fetchLogs(k kube.Client, tail int, id, podRef, namespace, kubeconfig, context string, since time.Time, opt kube.LogOpts) tea.Cmd {
	ns, name := kube.SplitRef(podRef, namespace)
	partial := !since.IsZero()
	key := logKey(podRef, opt)
	return func() tea.Msg {
		text, err := k.Logs(name, ns, kubeconfig, context, since, tail, opt)
		if err != nil {
			return logsMsg{id: id, pod: key, err: err, partial: partial}
		}
		return logsMsg{id: id, pod: key, text: text, partial: partial}
	}
}

func (m *model) applyLogs(msg logsMsg) {
	apply := func(text *string, marks *[]int, busy *bool, since *time.Time, at *int, stick *bool, vs *viewState, key, stage, id string) {
		*busy = false
		if msg.pod != key || stage != "logs" {
			return
		}
		if msg.err != nil {
			if !msg.partial || *text == "" {
				*text = m.errLine(msg.err)
				vs.logErr = msg.stream
			}
			return
		}
		if msg.partial {
			if vs.logErr && msg.text != "" {
				*text, vs.logErr = "", false
			}
			prev := *text
			base := joinLogs(*text, vs.logPend)
			merged := kube.AppendLogs(base, msg.text)
			if msg.stream && !msg.dedupe {
				merged = joinLogs(base, msg.text)
			}
			if msg.stream && msg.text == "" {
				vs.logNew += msg.lost
				return
			}
			n := splitLineCount(merged)
			if hard := m.cfg.Logs.MaxLines * 2; !*stick && m.cfg.Logs.MaxLines > 0 && n > hard {
				vs.logNew += n - splitCount(base) + msg.lost
				from := hard + max(0, n-hard-m.cfg.Logs.MaxLines)
				vs.logPend = dropHeadLines(merged, from)
				*text = headLines(merged, hard)
				*since = time.Now().Add(-2 * time.Second)
				m.dropVis(id)
				return
			}
			pending := vs.logPend
			vs.logPend, vs.logNew = "", 0
			dropped := 0
			if *stick {
				dropped = ringDropN(n, m.cfg.Logs.MaxLines)
			}
			trimmed := merged
			if dropped > 0 {
				trimmed = dropHeadLines(merged, dropped)
			}
			m.holdLogMatches(vs, merged, dropped)
			*text = trimmed
			more := joinLogs(pending, msg.text)
			if dropped > 0 && marks != nil {
				*marks = holdMarks(*marks, dropped, vs.logFilter)
			}
			m.patchLogVis(id, prev, trimmed, dropped, more)
		} else if msg.text != "" {
			vs.logPend, vs.logNew = "", 0
			*text = msg.text
			vs.logHeld, vs.logHeldMarks = nil, nil
			if marks != nil {
				*marks = nil
			}
			m.dropVis(id)
		}
		*since = time.Now().Add(-2 * time.Second)
	}
	if m.logID == msg.id {
		if m.load.what == "loading logs" {
			m.load = load{}
		}
		apply(&m.logText, &m.vs.logMarks, &m.logBusy, &m.logSince, &m.logAt, &m.logStick, &m.vs, logKey(m.logPod, m.vs.logOpts()), m.stage, m.logID)
		return
	}
	for i := range m.panes {
		if m.panes[i].logID != msg.id {
			continue
		}
		if m.panes[i].load.what == "loading logs" {
			m.panes[i].load = load{}
		}
		p := m.panes[i]
		apply(&m.panes[i].logText, &m.panes[i].vs.logMarks, &m.panes[i].logBusy, &m.panes[i].logSince, &m.panes[i].logAt, &m.panes[i].logStick, &m.panes[i].vs, logKey(p.logPod, p.vs.logOpts()), p.stage, p.logID)
		return
	}
}

func (m model) vimView() tea.Cmd {
	id := m.logID
	if m.stage != "logs" {
		text := m.logText
		return func() tea.Msg {
			f, err := os.CreateTemp("", "k2-*.txt")
			if err != nil {
				return vimReadyMsg{pane: id, err: err}
			}
			if _, err := f.WriteString(text); err != nil {
				f.Close()
				os.Remove(f.Name())
				return vimReadyMsg{pane: id, err: err}
			}
			f.Close()
			return vimReadyMsg{pane: id, path: f.Name()}
		}
	}
	ns, name := kube.SplitRef(m.logPod, m.namespace)
	kc, ctx, opt := m.kubeconfig, m.context, m.vs.logOpts()
	return func() tea.Msg {
		out, err := m.k.AllLogs(name, ns, kc, ctx, opt)
		if err != nil {
			return vimReadyMsg{pane: id, err: err}
		}
		f, err := os.CreateTemp("", "k2-*.log")
		if err != nil {
			return vimReadyMsg{pane: id, err: err}
		}
		if _, err := f.Write(out); err != nil {
			f.Close()
			os.Remove(f.Name())
			return vimReadyMsg{pane: id, err: err}
		}
		f.Close()
		return vimReadyMsg{pane: id, path: f.Name()}
	}
}

func (m model) editSelected() (tea.Model, tea.Cmd) {
	if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
		return next, cmd
	}
	sel := m.content.SelectedItem()
	if sel == nil {
		return m, nil
	}
	it := sel.(item)
	kind := "pod"
	ns, name := kube.SplitRef(it.id, m.namespace)
	if m.stage == "res" {
		kind = m.kind
		ns, name = kube.SplitRef(it.id, it.desc)
		if ns == "" {
			ns = m.namespace
		}
	}
	if m.stage == "projects" {
		if it.id == "*" {
			return m, nil
		}
		kind, ns, name = "namespaces", "", it.id
	}
	pane, kc, ctx := m.logID, m.kubeconfig, m.context
	k := m.k
	spin := m.startLoad("loading yaml", false)
	return m, tea.Batch(spin, func() tea.Msg {
		text, err := k.YAMLForEdit(kc, ctx, kind, name, ns)
		if err != nil {
			return editReadyMsg{pane: pane, kind: kind, name: name, err: err}
		}
		f, err := os.CreateTemp("", "k2-edit-*.yaml")
		if err != nil {
			return editReadyMsg{pane: pane, kind: kind, name: name, err: err}
		}
		if _, err := f.WriteString(text); err != nil {
			f.Close()
			os.Remove(f.Name())
			return editReadyMsg{pane: pane, kind: kind, name: name, err: err}
		}
		f.Close()
		return editReadyMsg{pane: pane, path: f.Name(), orig: text, kind: kind, name: name}
	})
}

func submitClusterEdit(k kube.Client, kc, ctx, path, orig, name string) tea.Msg {
	after, err := os.ReadFile(path)
	if err != nil {
		return editDoneMsg{what: "edited " + name, err: err}
	}
	if len(bytes.TrimSpace(after)) == 0 {
		return editDoneMsg{what: "edit cancelled"}
	}
	same, err := kube.YAMLEqual(orig, string(after))
	if err != nil {
		return editDoneMsg{what: "edited " + name, err: err}
	}
	if same {
		return editDoneMsg{what: "unchanged " + name}
	}
	return editDoneMsg{what: "edited " + name, err: k.ReplaceYAML(kc, ctx, path)}
}

func (m model) openClusterEdit(msg editReadyMsg) (tea.Model, tea.Cmd) {
	if m.load.active() {
		m.load = load{}
	}
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		return m, m.notify(toneErr, "edit "+msg.name+" failed")
	}
	path, orig, kind, name := msg.path, msg.orig, msg.kind, msg.name
	kc, ctx, k := m.kubeconfig, m.context, m.k
	next, cmd := m.openFileEditor("edit", "edit "+kind+"/"+name, name, path, path,
		func(err error) tea.Msg {
			defer os.Remove(path)
			if err != nil {
				return editDoneMsg{what: "edited " + name, err: err}
			}
			return submitClusterEdit(k, kc, ctx, path, orig, name)
		})
	if mm, ok := next.(model); ok && mm.ed != nil {
		mm.ed.save = func(p string, _ int, _ error) tea.Msg {
			return submitClusterEdit(k, kc, ctx, p, orig, name)
		}
		next = mm
	}
	return next, cmd
}

func (m *model) applyView(msg viewMsg) {
	text := msg.text
	if msg.err != nil {

		m.noteErr(msg.err.Error())
		text = strings.TrimSpace(msg.err.Error())
		if !isAlert(text) {
			text = "error: " + text
		}
	}
	if m.logID == msg.id {
		m.load = load{}
		m.stage = "view"
		m.logText = text
		m.status = "decoded secret"
		m.vs.takeSecret(msg)
		return
	}
	for i := range m.panes {
		if m.panes[i].logID != msg.id {
			continue
		}
		m.panes[i].load = load{}
		m.panes[i].stage = "view"
		m.panes[i].logText = text
		m.panes[i].status = "decoded secret"
		m.panes[i].vs.takeSecret(msg)
		return
	}
}

const logMarkNum = -2

func insertLogMarks(rows []vline, marks []int) []vline {
	want := map[int]bool{}
	for _, n := range marks {
		if n >= 0 {
			want[n] = true
		}
	}
	if len(want) == 0 {
		return rows
	}
	out := make([]vline, 0, len(rows)+len(want))
	cur := -1
	flush := func() {
		if cur >= 0 && want[cur] {
			out = append(out, vline{num: logMarkNum})
		}
	}
	for _, row := range rows {
		if row.num >= 0 && row.num != cur {
			flush()
			cur = row.num
		}
		out = append(out, row)
	}
	flush()
	return out
}

func logMarkBar(width int) string {
	const label = " mark "
	width = max(width, 1)
	if width <= len(label) {
		return warnStyle.Render(clipLine(label, width))
	}
	left := (width - len(label)) / 2
	bar := strings.Repeat("─", left) + label + strings.Repeat("─", width-left-len(label))
	return warnStyle.Render(bar)
}

func (m *model) toggleLogMark() {
	if m.stage == "mlogs" {
		m.toggleMlogMark()
		return
	}
	if strings.TrimSpace(m.logText) == "" {
		m.status = "nothing to mark"
		return
	}
	idx := len(strings.Split(strings.TrimRight(m.logText, "\n"), "\n")) - 1
	filtered := m.logFilterOn()
	if filtered {
		idx = m.logLastShown()
	}
	if !m.logStick {
		vis := m.visualLines(m.viewerWidth())
		end := min(len(vis), m.viewTop(len(vis), m.textRows())+m.textRows()) - 1
		for end >= 0 && vis[end].num < 0 {
			end--
		}
		if end >= 0 {
			idx = vis[end].num
			if filtered {
				idx = m.logShownIndex(idx)
			}
		}
	}
	if filtered && idx == -1 {
		m.status = "nothing to mark"
		return
	}
	if filtered && idx <= -2 {
		m.toggleHeldMark(heldMark(idx))
		return
	}
	if filtered {
		m.vs.logHeldMarks = clearHeldFlags(m.vs.logHeldMarks)
	}
	next := make([]int, 0, len(m.vs.logMarks)+1)
	found := false
	for _, n := range m.vs.logMarks {
		if n == idx {
			found = true
			continue
		}
		next = append(next, n)
	}
	if found {
		m.vs.logMarks = next
		m.status = "mark cleared"
		return
	}
	m.vs.logMarks = append(next, idx)
	m.status = "mark"
}

func (m *model) toggleMlogMark() {
	v := m.vs.ml
	if v == nil || len(v.lines) == 0 {
		m.status = "nothing to mark"
		return
	}
	idx := -1
	if m.logStick {
		idx = v.lastShown()
	} else {
		vis := m.visualLines(m.viewerWidth())
		end := min(len(vis), m.viewTop(len(vis), m.textRows())+m.textRows()) - 1
		for end >= 0 && vis[end].num < 0 {
			end--
		}
		if end >= 0 {
			idx = v.bufferIndex(vis[end].num)
		}
	}
	if idx == -1 {
		m.status = "nothing to mark"
		return
	}
	marks := make([]int, 0, len(v.marks)+1)
	found := false
	for _, n := range v.marks {
		if n == idx {
			found = true
			continue
		}
		marks = append(marks, n)
	}
	next := *v
	next.marks = marks
	m.vs.ml = &next
	if found {
		m.status = "mark cleared"
		return
	}
	next.marks = append(marks, idx)
	m.vs.ml = &next
	m.status = "mark"
}

func lineSpan(shown []vline, total int) string {
	first, last := -1, -1
	for _, l := range shown {
		if l.num < 0 {
			continue
		}
		if first < 0 {
			first = l.num
		}
		last = l.num
	}
	if first < 0 || total <= 0 {
		return fmt.Sprintf("%d lines", total)
	}
	return fmt.Sprintf("%d-%d/%d", first+1, last+1, total)
}

func ringDropN(n, limit int) int {
	if limit <= 0 || n <= limit {
		return 0
	}
	return n - limit
}

func splitLineCount(s string) int {
	s = strings.TrimRight(s, "\n")
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func dropHeadLines(s string, n int) string {
	for i := 0; i < n; i++ {
		j := strings.IndexByte(s, '\n')
		if j < 0 {
			return ""
		}
		s = s[j+1:]
	}
	return s
}

func headLines(s string, n int) string {
	if n <= 0 {
		return ""
	}
	count := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			count++
			if count == n {
				return s[:i]
			}
		}
	}
	return s
}

func trimLogDrop(s string, max int) (string, int) {
	if max <= 0 {
		return s, 0
	}
	total := splitLineCount(s)
	if total <= max {
		return s, 0
	}
	drop := total - max
	return dropHeadLines(s, drop), drop
}

func joinLogs(text, more string) string {
	if more == "" {
		return text
	}
	if text == "" {
		return more
	}
	if strings.HasSuffix(text, "\n") {
		return text + more
	}
	return text + "\n" + more
}

func splitCount(s string) int {
	return strings.Count(s, "\n") + 1
}

func shiftMarks(marks []int, dropped int) []int {
	kept := make([]int, 0, len(marks))
	for _, n := range marks {
		if n -= dropped; n >= 0 {
			kept = append(kept, n)
		}
	}
	return kept
}

func (m *model) flushPending() {
	if !m.logStick {
		return
	}
	switch m.stage {
	case "logs":
		if m.vs.logPend == "" {
			return
		}
		added := m.vs.logPend
		prev := m.logText
		merged := joinLogs(m.logText, added)
		dropped := ringDropN(splitLineCount(merged), m.cfg.Logs.MaxLines)
		m.holdLogMatches(&m.vs, merged, dropped)
		m.logText = dropHeadLines(merged, dropped)
		if dropped > 0 {
			m.vs.logMarks = holdMarks(m.vs.logMarks, dropped, m.vs.logFilter)
		}
		m.vs.logPend, m.vs.logNew = "", 0
		m.patchLogVis(m.logID, prev, m.logText, dropped, added)
	case "mlogs":
		v := m.vs.ml
		if v == nil || len(v.pend) == 0 {
			return
		}
		next := *v
		next.lines = append(v.lines[:len(v.lines):len(v.lines)], v.pend...)
		next.pend, next.fresh = nil, 0
		if over := ringDropN(len(next.lines), m.cfg.Logs.MultiMaxLines); over > 0 {
			if limit := m.cfg.Logs.MultiMaxLines; next.filter != "" {
				next.held = append(append([]kube.LogLine(nil), v.held...), matchingLines(next.lines[:over], &next)...)
				if extra := len(next.held) - limit; extra > 0 {
					next.held = next.held[extra:]
				}
			}
			next.lines = next.lines[over:]
			next.dropped += over
			next.marks = shiftMarks(next.marks, over)
		}
		m.vs.ml = &next
		m.logText = next.render()
	}
}
