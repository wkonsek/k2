package ui

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/config"
	"k2/internal/paneterm"
)

type editor struct {
	t       *paneterm.Term
	kind    string
	label   string
	name    string
	cleanup string
	dir     string
	local   bool

	scroll   int
	mark     bool
	drag     bool
	ax, ay   int
	bx, by   int
	mx, my   int
	dragN    int
	clicks   int
	moved    bool
	ticking  bool
	keepKey  string
	uid      string
	done     bool
	code     int
	screen   string
	toolName string
	save     func(path string, code int, runErr error) tea.Msg
}

func (e *editor) live() bool { return e != nil && !e.done }

func (m model) editorBare() bool {
	return m.editorBareFor(m.logID)
}

func (m model) editorWouldBeBare(kind string) bool {
	if !m.cfg.UI.EditorInline || kind == "" || kind == "shell" {
		return false
	}
	return m.zoom || len(m.tabIDs()) <= 1
}

func (m model) editorBareFor(id string) bool {
	if !m.cfg.UI.EditorInline || id == "" {
		return false
	}
	ed := m.ed
	if id != m.logID {
		ed = m.paneEditor(id)
	}
	if !ed.live() {
		return false
	}
	return m.editorWouldBeBare(ed.kind)
}

func (m model) editorSize(id string) (w, h int) {
	if m.editorBareFor(id) {
		return max(m.width, 2), max(m.height, 1)
	}
	if m.zoom && id == m.logID && m.ed.live() && m.ed.kind == "shell" {
		h = m.height - m.tabBarRows() - 1
		if h < 1 {
			h = 1
		}
		w = max(m.width, 2)
		return w, h
	}
	bw, bh := m.paneBox(id)
	return max(bw-4, 2), max(bh-2, 1)
}

func (m model) runEditor(kind, label, name, cleanup string, mk func() *exec.Cmd, done func(error) tea.Msg) (tea.Model, tea.Cmd) {
	if m.ed.live() {
		m.status = "an editor already runs in this pane"
		return m, nil
	}
	if !m.cfg.UI.EditorInline {
		return m, tea.ExecProcess(mk(), wrapExecDone(done))
	}
	w, h := m.editorSize(m.logID)
	if m.editorWouldBeBare(kind) {
		w, h = max(m.width, 2), max(m.height, 1)
	}
	t, err := paneterm.Start(m.logID, mk(), w, h)
	if err != nil {
		m.status = "inline editor unavailable (" + err.Error() + "); using the full terminal"
		return m, tea.ExecProcess(mk(), wrapExecDone(done))
	}
	m.ed = &editor{t: t, kind: kind, label: label, name: name, cleanup: cleanup}
	m.prefixOn = false
	m.status = m.ed.tool() + " · " + m.cfg.Keys.Prefix.Label() + " then a k2 key"
	if kind == "shell" {
		m.status = "shell · " + m.shellHint()
	}
	return m, tea.Batch(t.Next(), m.mouseForShells())
}

func lessPagerEnv(env []string) []string {
	out := make([]string, 0, len(env)+3)
	for _, e := range env {
		i := strings.IndexByte(e, '=')
		if i <= 0 {
			out = append(out, e)
			continue
		}
		switch e[:i] {
		case "LESS", "LESSOPEN", "LESSCLOSE", "LESSKEY", "LESSKEYIN":
			continue
		}
		out = append(out, e)
	}
	return append(out, "LESS=", "LESSOPEN=", "LESSCLOSE=")
}

func defaultLessCommand(path string) *exec.Cmd {
	cmd := exec.Command("less", "-R", "-L", "+G", "--", path)
	cmd.Env = lessPagerEnv(os.Environ())
	return cmd
}

var lessCommand = defaultLessCommand

var vimCommand func(path string) *exec.Cmd

func resolveEditor(spec, path string) (cmd *exec.Cmd, tool, note string) {
	var tried []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		first := strings.Fields(s)[0]
		for _, prev := range tried {
			if strings.Fields(prev)[0] == first {
				return
			}
		}
		tried = append(tried, s)
	}
	add(spec)
	add("vi")
	add("vim")
	add("nano")
	first := ""
	if len(tried) > 0 {
		first = strings.Fields(tried[0])[0]
	}
	for _, s := range tried {
		args := strings.Fields(s)
		bin, err := lookPath(args[0])
		if err != nil {
			continue
		}
		cmd = exec.Command(bin, append(append([]string{}, args[1:]...), path)...)
		tool = filepath.Base(args[0])
		if first != "" && args[0] != first {
			note = first + " not found, using " + tool
		}
		return cmd, tool, note
	}
	note = "no editor found"
	if first != "" && first != "vi" {
		note = first + " not found, using vi"
	}
	return exec.Command("vi", path), "vi", note
}

func (m model) editorTool() string {
	if vimCommand != nil {
		return "vim"
	}
	_, tool, _ := resolveEditor(m.cfg.Editor.Command, "")
	return tool
}

func (m model) fileEditor(path string) (mk func() *exec.Cmd, tool, note string) {
	if vimCommand != nil {
		return func() *exec.Cmd { return vimCommand(path) }, "vim", ""
	}
	cmd, tool, note := resolveEditor(m.cfg.Editor.Command, path)
	return func() *exec.Cmd { return cmd }, tool, note
}

func (m model) openFileEditor(kind, label, name, cleanup, path string, done func(error) tea.Msg) (tea.Model, tea.Cmd) {
	mk, tool, note := m.fileEditor(path)
	if label == "" {
		label = tool + " " + name
	}
	next, cmd := m.runEditor(kind, label, name, cleanup, mk, done)
	mm, ok := next.(model)
	if !ok {
		return next, cmd
	}
	if mm.ed != nil {
		mm.ed.toolName = tool
	}
	if note != "" {
		if mm.ed.live() {
			mm.status = note + " · " + mm.cfg.Keys.Prefix.Label() + " then a k2 key"
		} else {
			mm.status = note
		}
	}
	return mm, cmd
}

func (m model) editorOutput(msg paneterm.OutputMsg) tea.Cmd {
	if m.ownsTerm(msg.T) {
		return msg.T.Next()
	}
	return nil
}

func (m model) ownsTerm(t *paneterm.Term) bool {
	if m.ed != nil && m.ed.t == t {
		return true
	}
	for i, p := range m.panes {
		if i != m.focus && p.ed != nil && p.ed.t == t {
			return true
		}
	}
	return false
}

func (m model) editorExited(msg paneterm.ExitMsg) (tea.Model, tea.Cmd) {
	if msg.T == nil {
		return m, nil
	}
	focused := msg.T.ID == m.logID
	var cmd tea.Cmd
	m.withPane(msg.T.ID, func() { cmd = m.finishEditor(msg, focused) })
	return m, tea.Batch(cmd, m.mouseForShells())
}

func shellLeaveStatus(msg paneterm.ExitMsg) (string, bool) {
	if msg.Err != nil {
		return "shell: " + msg.Err.Error(), true
	}
	text := ""
	if msg.T != nil {
		text = msg.T.Plain()
	}
	if line := shellExecError(text); line != "" {
		return "shell: " + line, true
	}
	if msg.Code != 0 {
		return fmt.Sprintf("shell closed (exit %d)", msg.Code), false
	}
	return "shell closed", false
}

func shellExecError(text string) string {
	low := strings.ToLower(text)
	needles := []string{
		"executable file not found",
		"unable to upgrade connection",
		"oci runtime",
		"error: pod",
		"error: container",
		"error: unable to",
	}
	found := false
	for _, n := range needles {
		if strings.Contains(low, n) {
			found = true
			break
		}
	}
	if !found {
		return ""
	}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			return line
		}
	}
	return "exec failed"
}

func (m *model) finishEditor(msg paneterm.ExitMsg, focused bool) tea.Cmd {
	ed := m.ed
	if ed == nil || ed.t != msg.T || ed.done {
		return nil
	}
	var follow tea.Msg
	if ed.save != nil && ed.cleanup != "" && msg.Code == 0 && msg.Err == nil {
		follow = ed.save(ed.cleanup, msg.Code, msg.Err)
	}
	if ed.cleanup != "" {
		_ = os.Remove(ed.cleanup)
		ed.cleanup = ""
	}
	m.prefixOn = false
	if follow != nil {
		if done, ok := follow.(editDoneMsg); ok && done.err != nil {
			ed.done, ed.code, ed.screen = true, 1, done.err.Error()
			m.status = fmt.Sprintf("edit failed · %s closes", m.cfg.Keys.Back.Label())
			if focused {
				return m.notify(toneErr, "edit "+ed.name+" failed")
			}
			return nil
		}
		m.ed = nil
		if done, ok := follow.(editDoneMsg); ok {
			if focused {
				return func() tea.Msg { return done }
			}
			m.status = done.what
			return nil
		}
		if focused {
			return func() tea.Msg { return follow }
		}
		return nil
	}
	failed := msg.Code != 0 || msg.Err != nil
	if ed.kind == "shell" {
		m.ed = nil
		status, alert := shellLeaveStatus(msg)
		m.status = status
		if alert && focused {
			return m.notify(toneErr, status)
		}
		return nil
	}
	if ed.kind == "edit" && failed {
		ed.done, ed.code, ed.screen = true, msg.Code, msg.T.Plain()
		m.status = fmt.Sprintf("kubectl edit failed (exit %d) · %s closes", msg.Code, m.cfg.Keys.Back.Label())
		if msg.Err != nil {
			m.status = "kubectl edit: " + msg.Err.Error()
		}
		if focused {
			return m.notify(toneErr, "edit "+ed.name+" failed")
		}
		return nil
	}
	m.ed = nil
	if msg.Err != nil {
		m.status = "editor: " + msg.Err.Error()
		return nil
	}
	m.status = ""
	switch ed.kind {
	case "edit":
		what := "edited " + ed.name
		if focused {
			return func() tea.Msg { return editDoneMsg{what: what} }
		}
		m.status = what
	case "vim":
		if focused {
			return func() tea.Msg { return vimDoneMsg{} }
		}
	case "shell":
		m.status = "shell closed"
	case "helmvalues":
		if m.vs.hop != nil {
			m.reopenHelmForm()
			m.status = "values " + m.vs.hop.values
		}
	case "kindconfig":
		if m.vs.kop != nil {
			m.applyKindConfigEdit()
			m.reopenKindForm()
			m.status = "config " + config.HomePath(m.vs.kop.config)
		}
	case "kindvalues":
		m.reopenKindForm()
		if m.vs.kop != nil && m.vs.kop.valuesChart != "" {
			m.status = "values " + m.vs.kop.valuesChart
		}
	}
	return nil
}

func (m model) editorKey(msg tea.KeyMsg) (model, bool) {
	km := m.cfg.Keys
	key := msg.String()
	if m.ed.done {
		if m.doneEditorScrollKey(key) {
			return m, true
		}
		switch {
		case km.Back.Has(key) || km.ViewBack.Has(key):
			m.ed = nil
			m.status = ""
			return m, true
		case m.globalKey(key):
			return m, false
		}
		return m, true
	}

	if m.ed.kind == "shell" && km.ViewBack.Has(key) {
		if m.ed.t != nil {
			m.ed.t.Kill()
		}
		return m, true
	}
	if m.paneMoveKey(key) || (km.Fullscreen.Has(key) && !m.typedInShell(msg)) {
		return m, false
	}
	if m.shellScrollKey(key) {
		return m, true
	}
	if m.ed.kind == "shell" && m.ed.scroll > 0 && !m.ed.t.AltScreen() && key == "esc" {
		m.noteShellScroll(0)
		return m, true
	}
	if m.ed.scroll > 0 {
		m.noteShellScroll(0)
	}
	m.ed.mark = false
	m.ed.t.Key(msg)
	return m, true
}

func (m model) typedInShell(msg tea.KeyMsg) bool {
	if m.ed == nil || m.ed.kind != "shell" || m.cfg.UI.ShellBareZoom {
		return false
	}
	return msg.Type == tea.KeyRunes && !msg.Alt
}

func (m model) shellScrollKey(key string) bool {
	if m.ed == nil || m.ed.kind != "shell" || m.ed.t == nil || m.ed.t.AltScreen() {
		return false
	}
	_, rows := m.editorSize(m.logID)
	page := max(rows-1, 1)
	km := m.cfg.Keys
	switch {
	case key == "pgup" || key == "shift+pgup":
		m.noteShellScroll(m.ed.scroll + page)
		return true
	case key == "pgdown" || key == "shift+pgdown":
		m.noteShellScroll(m.ed.scroll - page)
		return true
	case m.ed.scroll > 0 && km.ScrollUp.Has(key):
		m.noteShellScroll(m.ed.scroll + 1)
		return true
	case m.ed.scroll > 0 && km.ScrollDown.Has(key):
		m.noteShellScroll(m.ed.scroll - 1)
		return true
	case m.ed.scroll > 0 && km.Top.Has(key):
		m.noteShellScroll(m.ed.t.ScrollbackLen())
		return true
	case m.ed.scroll > 0 && km.Bottom.Has(key):
		m.noteShellScroll(0)
		return true
	}
	return false
}

func (m model) noteShellScroll(n int) {
	if m.ed == nil || m.ed.t == nil {
		return
	}
	if n < 0 {
		n = 0
	}
	if maxN := m.ed.t.ScrollbackLen(); n > maxN {
		n = maxN
	}
	m.ed.scroll = n
	if m.ed.drag {
		return
	}
	m.ed.mark = false
	if n == 0 {
		m.status = "shell · " + m.shellHint()
		return
	}
	m.status = "scrollback · " + m.cfg.Keys.ScrollUp.Short() + "/" + m.cfg.Keys.ScrollDown.Short() + " line · pgup/pgdown page · esc live"
}

func (m model) shellLive() bool {
	if m.ed.live() && m.ed.kind == "shell" {
		return true
	}
	for i, p := range m.panes {
		if i != m.focus && p.ed.live() && p.ed.kind == "shell" {
			return true
		}
	}
	return false
}

type execResumeMsg struct{ next tea.Msg }

func wrapExecDone(done func(error) tea.Msg) func(error) tea.Msg {
	return func(err error) tea.Msg {
		var next tea.Msg
		if done != nil {
			next = done(err)
		}
		return execResumeMsg{next: next}
	}
}

func (m model) restoreMouse() tea.Cmd {
	if m.copy != nil {
		return tea.DisableMouse
	}
	return tea.EnableMouseCellMotion
}

func (m model) mouseForShells() tea.Cmd {
	return m.restoreMouse()
}

type shellDragTickMsg struct{ n int }

const shellDragTick = 50 * time.Millisecond

func (m model) shellWheel(msg tea.MouseMsg) (model, tea.Cmd) {
	if m.ed == nil || !m.ed.live() || m.ed.kind != "shell" || m.ed.t.AltScreen() {
		return m, nil
	}
	if m.ed.drag {
		return m.shellDrag(msg)
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.noteShellScroll(m.ed.scroll + 3)
	case tea.MouseButtonWheelDown:
		m.noteShellScroll(m.ed.scroll - 3)
	case tea.MouseButtonLeft:
		return m.shellDrag(msg)
	default:
		return m, nil
	}
	return m, nil
}

func (m model) shellDrag(msg tea.MouseMsg) (model, tea.Cmd) {
	switch {
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		x, y, ok := m.shellCell(msg.X, msg.Y)
		if !ok {
			return m, nil
		}
		count := m.shellClickCount(msg)
		m.clicks = clickTrack{at: time.Now(), x: msg.X, y: msg.Y, count: count}
		m.ed.clicks = count
		m.ed.moved = false
		m.ed.drag = true
		m.ed.mark = true
		if count > 1 {
			row := m.ed.t.DocRow(m.ed.scroll, y)
			if count == 2 {
				if a, b, ok := wordSpan(m.shellRow(row), x); ok {
					m.ed.ax, m.ed.ay, m.ed.bx, m.ed.by = a, row, b, row
					return m, nil
				}
			} else {
				m.ed.ax, m.ed.ay, m.ed.bx, m.ed.by = 0, row, m.shellWidth()-1, row
				return m, nil
			}
		}
		m.ed.dragN++
		m.ed.ticking = false
		m.ed.mx, m.ed.my = msg.X, msg.Y
		row := m.ed.t.DocRow(m.ed.scroll, y)
		m.ed.ax, m.ed.ay, m.ed.bx, m.ed.by = x, row, x, row
		return m, nil
	case m.ed.drag && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown):
		delta := 3
		if msg.Button == tea.MouseButtonWheelDown {
			delta = -3
		}
		m.ed.mx, m.ed.my = msg.X, msg.Y
		m.noteShellScroll(m.ed.scroll + delta)
		return m, m.shellDragPoint(msg.X, msg.Y, false)
	case m.ed.drag && msg.Action == tea.MouseActionMotion:
		m.ed.moved = true
		m.ed.mx, m.ed.my = msg.X, msg.Y
		return m, m.shellDragPoint(msg.X, msg.Y, false)
	case m.ed.drag && msg.Action == tea.MouseActionRelease:
		m.ed.dragN++
		m.ed.ticking = false
		if m.ed.clicks < 2 || m.ed.moved {
			x, y, _, _ := m.shellClamp(msg.X, msg.Y)
			m.ed.bx, m.ed.by = x, m.ed.t.DocRow(m.ed.scroll, y)
		}
		m.ed.drag = false
		if m.ed.clicks < 2 && m.ed.ax == m.ed.bx && m.ed.ay == m.ed.by {
			m.ed.mark = false
			return m, nil
		}
		text := strings.TrimSpace(m.ed.t.Selected(m.ed.ax, m.ed.ay, m.ed.bx, m.ed.by))
		target := m.cfg.Mouse.ShellSelect
		if text == "" || target == "off" {
			m.ed.mark = false
			return m, nil
		}
		return m, m.copySelectionTo(text, selectionLabel(target), target)
	default:
		return m, nil
	}
}

func selectionLabel(target string) string {
	switch target {
	case "primary":
		return "selection to primary"
	case "both":
		return "selection to primary and clipboard"
	}
	return "selection"
}

func (m model) shellDragTick(msg shellDragTickMsg) (model, tea.Cmd) {
	if m.ed == nil || !m.ed.drag || msg.n != m.ed.dragN {
		return m, nil
	}
	return m, m.shellDragPoint(m.ed.mx, m.ed.my, true)
}

func (m model) shellDragPoint(px, py int, tick bool) tea.Cmd {
	if m.ed == nil || !m.ed.drag {
		return nil
	}
	x, y, edge, past := m.shellClamp(px, py)
	if edge != 0 && tick {
		before := m.ed.scroll
		m.noteShellScroll(m.ed.scroll - edge*dragLines(past))
		if m.ed.scroll == before {
			edge = 0
		}
	}
	m.ed.bx, m.ed.by = x, m.ed.t.DocRow(m.ed.scroll, y)
	if edge == 0 {
		m.ed.ticking = false
		return nil
	}
	if !tick && m.ed.ticking {
		return nil
	}
	m.ed.ticking = true
	n := m.ed.dragN
	return tea.Tick(shellDragTick, func(time.Time) tea.Msg { return shellDragTickMsg{n: n} })
}

func dragLines(past int) int {
	return min(1+past/8, 3)
}

func (m model) shellCell(px, py int) (x, y int, ok bool) {
	x, y, edge, _ := m.shellClamp(px, py)
	return x, y, edge == 0 && m.shellInside(px, py)
}

func (m model) shellInside(px, py int) bool {
	ox, oy, w, h := m.shellOrigin()
	x, y := px-ox, py-oy
	return x >= 0 && y >= 0 && x < w && y < h
}

func (m model) shellClamp(px, py int) (x, y, edge, past int) {
	ox, oy, w, h := m.shellOrigin()
	x, y = px-ox, py-oy
	if y < 0 {
		edge, past, y = -1, -y, 0
	} else if y >= h {
		edge, past, y = 1, y-h+1, h-1
	}
	if x < 0 {
		x = 0
	} else if x >= w {
		x = w - 1
	}
	return x, y, edge, past
}

func (m model) shellOrigin() (x, y, w, h int) {
	w, h = m.editorSize(m.logID)
	if m.zoom {
		return 0, m.tabBarRows(), w, h
	}
	px, py := m.mainOrigin()
	x, y = px+2, m.tabBarRows()+py+1
	if r, ok := m.rects(m.tab)[m.logID]; ok {
		x, y = px+r.X+2, m.tabBarRows()+py+r.Y+1
	}
	return x, y, w, h
}

func (m model) termOrigin() (x, y, w, h int) {
	if m.editorBare() {
		w, h = m.editorSize(m.logID)
		return 0, 0, w, h
	}
	return m.shellOrigin()
}

func (m model) forwardTermMouse(msg tea.MouseMsg) bool {
	if !m.ed.live() || m.ed.t == nil || !m.ed.t.MouseOn() {
		return false
	}
	ox, oy, w, h := m.termOrigin()
	x, y := msg.X-ox, msg.Y-oy
	if x < 0 || y < 0 || x >= w || y >= h {
		return false
	}
	return m.ed.t.SendMouse(x, y, msg)
}

func (m model) enterShellCopy() (model, tea.Cmd) {
	if m.ed == nil || m.ed.t == nil {
		return m, nil
	}
	text := strings.TrimRight(m.ed.t.Transcript(), "\n")
	if strings.TrimSpace(text) == "" {
		m.status = "nothing to copy"
		return m, nil
	}
	m.shellYank = strings.Split(text, "\n")
	m.logStick = true
	m.ed.mark = false
	next, cmd := m.enterCopy()
	n := next.(model)
	return n, cmd
}

func (m model) globalKey(key string) bool {
	k := m.cfg.Keys
	return k.Quit.Has(key) || k.Fullscreen.Has(key) || k.LastError.Has(key) || k.Help.Has(key) || m.paneMoveKey(key) || k.DirectAction(key) != ""
}

func (m *model) resizeEditors() {
	if m.ed.live() {
		m.ed.t.Resize(m.editorSize(m.logID))
	}
	for i, p := range m.panes {
		if i != m.focus && p.ed.live() {
			p.ed.t.Resize(m.editorSize(p.logID))
		}
	}
}

func (m model) editorsIn(t int) []string {
	var ids []string
	for _, id := range m.tabs[t].root.Leaves() {
		if e := m.paneEditor(id); e.live() {
			ids = append(ids, id)
		}
	}
	return ids
}

func (m model) paneEditor(id string) *editor {
	if id == m.logID {
		return m.ed
	}
	for i, p := range m.panes {
		if i != m.focus && p.logID == id {
			return p.ed
		}
	}
	return nil
}

func (m *model) killEditors() {
	m.keep.killAll()
	if m.ed.live() {
		m.ed.t.Kill()
	}
	for i, p := range m.panes {
		if i != m.focus && p.ed.live() {
			p.ed.t.Kill()
		}
	}
}

func (m model) doneEditorViewSize() (w, h int) {
	bw, bh := m.paneBox(m.logID)
	return max(bw-4, 4), max(bh-2, 2)
}

func (m *model) doneEditorScrollKey(key string) bool {
	if m.ed == nil || !m.ed.done {
		return false
	}
	w, h := m.doneEditorViewSize()
	room := max(h-1, 1)
	maxScroll := max(len(m.ed.wrappedScreen(w))-room, 0)
	if maxScroll == 0 {
		return false
	}
	km := m.cfg.Keys
	page := max(room-1, 1)
	switch {
	case key == "pgup" || key == "shift+pgup" || km.PageUp.Has(key):
		m.ed.scroll = min(m.ed.scroll+page, maxScroll)
	case key == "pgdown" || key == "shift+pgdown" || km.PageDown.Has(key):
		m.ed.scroll = max(m.ed.scroll-page, 0)
	case km.ScrollUp.Has(key):
		m.ed.scroll = min(m.ed.scroll+1, maxScroll)
	case km.ScrollDown.Has(key):
		m.ed.scroll = max(m.ed.scroll-1, 0)
	case km.Top.Has(key):
		m.ed.scroll = maxScroll
	case km.Bottom.Has(key):
		m.ed.scroll = 0
	default:
		return false
	}
	return true
}

func (e *editor) wrappedScreen(w int) []string {
	raw := strings.Split(e.screen, "\n")
	for len(raw) > 0 && strings.TrimSpace(raw[len(raw)-1]) == "" {
		raw = raw[:len(raw)-1]
	}
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		out = append(out, wrapLine(l, w)...)
	}
	return out
}

func (e *editor) body(focused bool, w, h int, back string) string {
	if !e.done {
		cursor := focused && e.scroll == 0 && !e.mark
		if e.mark {
			fg, bg := th.SelectionColors()
			return e.t.ViewSelected(cursor, e.scroll, e.ax, e.ay, e.bx, e.by, lipColor(fg), lipColor(bg))
		}
		return e.t.ViewOffset(cursor, e.scroll)
	}
	lines := e.wrappedScreen(w)
	room := max(h-1, 1)
	if len(lines) > room {
		maxScroll := len(lines) - room
		scroll := e.scroll
		if scroll > maxScroll {
			scroll = maxScroll
		}
		if scroll < 0 {
			scroll = 0
		}
		top := len(lines) - room - scroll
		if top < 0 {
			top = 0
		}
		lines = lines[top : top+room]
	}
	foot := errStyle.Render(clipLine(fmt.Sprintf("── exit %d · %s closes ──", e.code, back), w))
	return strings.Join(lines, "\n") + "\n" + foot
}

func (e *editor) title(prefix string) string {
	if e.done {
		return fmt.Sprintf("%s · exit %d", e.label, e.code)
	}
	if e.local {
		return e.label + " · " + prefix + " k2"
	}
	return e.label + " · " + e.tool() + " · " + prefix + " k2"
}

func (e *editor) tool() string {
	if e != nil && e.local {
		return "term"
	}
	if e != nil && e.kind == "shell" {
		return "shell"
	}
	if e != nil && e.toolName != "" {
		return e.toolName
	}
	return "vi"
}
