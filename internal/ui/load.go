package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

var now = time.Now

type load struct {
	token  int
	what   string
	from   string
	cancel bool
	start  time.Time
	done   int
	total  int
	lines  []string
	bg     bool
}

func (l load) blocks() bool { return l.active() && !l.bg }

func (l load) active() bool { return l.token != 0 }

func newSpinner() spinner.Model {
	s := spinner.MiniDot
	s.FPS = 250 * time.Millisecond
	return spinner.New(spinner.WithSpinner(s), spinner.WithStyle(lipgloss.NewStyle().Foreground(th.Accent)))
}

func (m *model) startLoad(what string, cancel bool) tea.Cmd {
	m.loadSeq++
	m.load = load{token: m.loadSeq, what: what, from: m.stage, cancel: cancel, start: now()}
	if m.spinning || !m.cfg.UI.Animations {
		return nil
	}
	m.spinning = true
	return m.spin.Tick
}

func (m model) anyLoading() bool {
	if m.load.active() || m.kindBusy() {
		return true
	}
	for i, p := range m.panes {
		if i != m.focus && p.load.active() {
			return true
		}
	}
	return false
}

func (m *model) spinTick(msg spinner.TickMsg) tea.Cmd {
	if !m.anyLoading() || !m.cfg.UI.Animations {
		m.spinning = false
		return nil
	}
	var cmd tea.Cmd
	m.spin, cmd = m.spin.Update(msg)
	return cmd
}

func elapsed(d time.Duration) string {
	switch {
	case d < 0:
		d = 0
	case d >= time.Minute:
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	case d >= 10*time.Second:
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%.1fs", d.Seconds())
}

func (m model) spinGlyph() string {
	if !m.cfg.UI.Animations {
		return "•"
	}
	return m.spin.View()
}

func loadText(l load) string {
	took := elapsed(now().Sub(l.start))
	if l.total > 0 {
		return fmt.Sprintf("%s %d/%d · %s", l.what, min(l.done, l.total), l.total, took)
	}
	return l.what + "… " + took
}

func (m model) loadLabel(l load) string {
	if !l.active() {
		return ""
	}
	return m.spinGlyph() + " " + loadText(l)
}

func (m model) loadingBlock(width int) string {
	lines := []string{"", " " + m.spinGlyph() + " " + itemStyle.Render(loadText(m.load))}
	if m.load.total > 0 {
		pct := 100 * min(m.load.done, m.load.total) / m.load.total
		lines = append(lines, " "+progressBar(m.load.done, m.load.total, min(64, width-8))+dimStyle.Render(fmt.Sprintf(" %3d%%", pct)))
	}
	if len(m.load.lines) == 0 {
		return strings.Join(lines, "\n")
	}
	var out []string
	for _, l := range m.load.lines {
		out = append(out, wrapLine(" "+colorResult(l), width)...)
	}
	room := max(1, m.textRows()-len(lines))
	if len(out) > room {
		out = out[len(out)-room:]
	}
	lines = append(lines, "")
	return strings.Join(append(lines, out...), "\n")
}

func progressBar(done, total, width int) string {
	if width < 4 || total <= 0 {
		return ""
	}
	done = max(0, min(done, total))
	fill := width * done / total
	return lipgloss.NewStyle().Foreground(th.Accent).Render(strings.Repeat("█", fill)) +
		dimStyle.Render(strings.Repeat("░", width-fill))
}

func (m *model) withPane(id string, fn func()) bool {
	if m.logID == id {
		fn()
		return true
	}
	for i := range m.panes {
		if i != m.focus && m.panes[i].logID == id {
			back := m.focus
			m.focusPane(i)
			fn()
			m.focusPane(back)
			m.syncLastErr()
			return true
		}
	}
	return false
}

type openedMsg struct {
	pane, stage, kind, header string
	token                     int
	items                     []list.Item
	names                     []string
	also                      []string
	toggled                   bool
	err                       error
}

func (m *model) beginList(stage, kind string) {
	m.vs.listed = false
	toList := stage == "workpods" || stage == "res"
	fromList := m.stage == "workpods" || m.stage == "res"
	if m.stage == stage && m.kind == kind && toList {
		return
	}
	if !toList || (!fromList && m.stage != "pulse") {
		return
	}
	m.stage = stage
	m.kind = kind
	m.vs.sortCol, m.vs.sortDesc = "", false
	m.vs.marks = nil
	m.vs.pick = ""
	m.content.ResetFilter()
	m.content.SetShowTitle(false)
	m.content.Title = ""
	m.content.SetItems(nil)
	m.content.Select(0)
}

func (m model) openList(stage, kind string) (tea.Model, tea.Cmd) {
	return m.openListAs(stage, kind, false)
}

func (m model) openListToggled(stage, kind string) (tea.Model, tea.Cmd) {
	return m.openListAs(stage, kind, true)
}

func (m model) openListAs(stage, kind string, toggled bool) (tea.Model, tea.Cmd) {
	m.clearFailFilter(false)
	if !m.histSkip && m.inContainers() && stage == "workpods" {
		m.rememberView()
		ns, pod, _ := parseContainerSel(m.vs.podSel)
		m.vs.podSel, m.vs.podTitle = m.vs.podSelBack, m.vs.podTitleBack
		m.vs.podSelBack, m.vs.podTitleBack = "", ""
		m.vs.sortCol, m.vs.sortDesc, m.vs.marks = m.vs.sortBack.col, m.vs.sortBack.desc, m.vs.sortBack.marks
		m.vs.sortBack = podSort{}
		m.vs.pick = pod
		if m.namespace == "" {
			m.vs.pick = ns + "/" + pod
		}
	} else if !m.histSkip && (m.stage != stage || m.kind != kind) {
		m.rememberView()
	}
	if m.kubeconfig == "" || m.context == "" {
		m.status = "select kubeconfig and context first"
		return m, nil
	}
	m.beginList(stage, kind)
	what := "loading " + kind
	if stage == "projects" {
		what = "loading namespaces"
	}
	spin := m.startLoad(what, true)
	k, kc, ctx, ns, sel, width, metrics := m.k, m.kubeconfig, m.context, m.namespace, m.vs.podSel, m.tableWidth(), m.cfg.UI.PodMetrics
	alts := m.kindAlts
	m.kindAlts = nil
	msg := openedMsg{pane: m.logID, stage: stage, kind: kind, token: m.load.token, toggled: toggled}
	fetch := func() tea.Msg {
		switch stage {
		case "workpods":
			msg.header, msg.items, msg.err = getPodItems(k, kc, ctx, ns, sel, width, metrics)
		case "res":
			msg.kind, msg.header, msg.items, msg.also, msg.err = firstListing(append([]string{kind}, alts...), func(kind string) (string, []list.Item, error) {
				return getResourceItems(k, kc, ctx, ns, kind, width)
			})
		case "projects":
			msg.header, msg.items, msg.err = getNamespaceItems(k, kc, ctx, width)
		}
		return msg
	}
	return m, tea.Batch(spin, fetch)
}

func firstListing(kinds []string, get func(string) (string, []list.Item, error)) (string, string, []list.Item, []string, error) {
	type got struct {
		kind, header string
		items        []list.Item
		err          error
	}
	var first, empty *got
	for _, kind := range kinds {
		h, items, err := get(kind)
		g := &got{kind, h, items, err}
		if first == nil {
			first = g
		}
		if err == nil && len(items) > 0 {
			first, empty = g, nil
			break
		}
		if err == nil && empty == nil {
			empty = g
		}
	}
	pick := first
	if empty != nil {
		pick = empty
	}
	var also []string
	for _, kind := range kinds {
		if kind != pick.kind {
			also = append(also, kind)
		}
	}
	return pick.kind, pick.header, pick.items, also, pick.err
}

func (m *model) applyOpened(msg openedMsg) tea.Cmd {
	var cmd tea.Cmd
	m.withPane(msg.pane, func() {
		if m.load.token != msg.token || m.stage != m.load.from {
			return
		}
		m.load = load{}
		switch msg.stage {
		case "projects":
			cmd = m.showProjectList(msg.header, msg.items, msg.err)
		default:
			cmd = m.showRows(msg)
		}
	})
	return cmd
}

func (m *model) showRows(msg openedMsg) tea.Cmd {
	m.vs.listed = true
	label := m.namespace
	if label == "" {
		label = "all namespaces"
	}
	if msg.err != nil {
		if _, _, ok := parseContainerSel(m.vs.podSel); ok && msg.stage == "workpods" {
			m.vs.podSel, m.vs.podTitle = m.vs.podSelBack, m.vs.podTitleBack
			m.vs.podSelBack, m.vs.podTitleBack = "", ""
		}
		m.status = m.errLine(msg.err)
		if text, ok := m.listFailure(msg.err.Error()); ok {
			m.status = text
			return m.notify(toneErr, text)
		}
		return m.notify(toneErr, "could not list "+msg.kind)
	}
	if len(msg.items) == 0 {
		if msg.stage == "workpods" {
			m.status = "no pods in " + label
		} else {
			m.status = "no " + msg.kind
			if m.namespace != "" {
				m.status += " in " + label
			}
		}
		if m.namespace != "" && m.vs.podSel == "" {

			m.status += " — press " + m.cfg.Keys.AllNamespaces.Label() + " for all namespaces"
		}
		m.content.ResetFilter()
		m.content.SetShowTitle(false)
		m.content.Title = msg.header
		m.content.SetItems(nil)
		m.vs.pick = ""
		m.vs.marks = nil
		m.kind = msg.kind
		m.stage = msg.stage
		m.status += alsoNote(msg.also)
		return m.notify(toneWarn, m.status)
	}
	m.content.ResetFilter()
	m.content.SetShowTitle(false)
	if msg.kind != m.kind || msg.stage != m.stage {
		m.vs.sortCol, m.vs.sortDesc = "", false
		m.vs.marks = nil
		m.content.SetItems(nil)
	}
	m.content.Select(0)
	m.kind = msg.kind
	m.stage = msg.stage
	header, items := m.withMetrics(msg.header, msg.items, m.kubeconfig, m.context, m.namespace, m.tableWidth())
	items = m.storeAndApplyFail(&m.content, &m.vs, header, items, m.vs.pick)
	m.vs.pick = ""
	m.applyHistRest()
	if msg.stage == "workpods" {
		m.status = m.podsHint()
		if m.inContainers() {
			m.status = m.containersHint()
		}
	} else {
		m.status = msg.kind + alsoNote(msg.also)
	}
	if hint := m.failFilterStatus(len(m.content.Items())); hint != "" {
		m.status = hint
	}
	return nil
}

func alsoNote(also []string) string {
	if len(also) == 0 {
		return ""
	}
	return " · also :" + strings.Join(also, " :")
}

func (m *model) cancelLoad() bool {
	if !m.load.active() || !m.load.cancel {
		return false
	}
	m.status = m.load.what + " cancelled"
	m.load = load{}
	return true
}

func (m *model) applyEditDone(msg editDoneMsg) {
	if msg.token != 0 && m.load.token == msg.token {
		m.load = load{}
	}
	if msg.err != nil {
		m.status = m.errLine(msg.err)
		if msg.helmName != "" {
			m.applyHelmDone(msg)
		}
		return
	}
	m.status = or(msg.status, "done")
	if msg.helmName != "" {
		m.applyHelmDone(msg)
		return
	}
	if m.stage == "helm" {
		m.helmRefreshNow()
		return
	}
	if m.stage == "helmhist" {
		m.histRefreshNow()
		return
	}
	if m.stage != "workpods" && m.stage != "res" {
		return
	}
	var items []list.Item
	var header string
	var err error
	label := m.namespace
	if label == "" {
		label = "all namespaces"
	}
	if m.stage == "workpods" {
		header, items, err = getPodItems(m.k, m.kubeconfig, m.context, m.namespace, m.vs.podSel, m.tableWidth(), m.cfg.UI.PodMetrics)
	} else {
		header, items, err = getResourceItems(m.k, m.kubeconfig, m.context, m.namespace, m.kind, m.tableWidth())
		label = m.kind
	}
	if err != nil {
		m.status = m.errLine(err)
		return
	}
	if len(items) == 0 {
		m.content.Title = header
		m.content.SetItems(nil)
		m.status = "none in " + label
		return
	}
	header, items = m.withMetrics(header, items, m.kubeconfig, m.context, m.namespace, m.tableWidth())
	m.storeAndApplyFail(&m.content, &m.vs, header, items, "")
	if hint := m.failFilterStatus(len(m.content.Items())); hint != "" {
		m.status = hint
	}
}
