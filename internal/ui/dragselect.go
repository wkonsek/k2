package ui

import (
	imgcolor "image/color"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type dragSel struct {
	drag      bool
	pane      string
	ax, ay    int
	bx, by    int
	mx, my    int
	n         int
	ticking   bool
	header    int
	listStart int
}

func (s dragSel) empty() bool {
	return s.ax == s.bx && s.ay == s.by
}

func (s dragSel) ordered() (x0, y0, x1, y1 int) {
	x0, y0, x1, y1 = s.ax, s.ay, s.bx, s.by
	if y0 > y1 || (y0 == y1 && x0 > x1) {
		return x1, y1, x0, y0
	}
	return x0, y0, x1, y1
}

func dragSelStyle() lipgloss.Style {
	fg, bg := th.SelectionColors()
	return lipgloss.NewStyle().Foreground(fg).Background(bg)
}

func lipColor(c lipgloss.Color) imgcolor.Color {
	r, g, b, ok := parseHex(string(c))
	if !ok {
		return nil
	}
	return imgcolor.RGBA{R: uint8(r), G: uint8(g), B: uint8(b), A: 255}
}

func (m model) contentOrigin(id string) (x, y, w, h int) {
	if id == m.logID && m.ed != nil && m.ed.live() && m.ed.kind == "shell" {
		return m.shellOrigin()
	}
	bw, bh := m.paneBox(id)
	w, h = max(bw-4, 1), max(bh-2, 1)
	if m.zoom && id == m.logID {
		return 2, m.tabBarRows() + 1, w, h
	}
	px, py := m.mainOrigin()
	x, y = px+2, m.tabBarRows()+py+1
	if r, ok := m.rects(m.tab)[id]; ok {
		x, y = px+r.X+2, m.tabBarRows()+py+r.Y+1
	}
	return x, y, w, h
}

func (m model) contentInside(id string, px, py int) bool {
	ox, oy, w, h := m.contentOrigin(id)
	x, y := px-ox, py-oy
	return x >= 0 && y >= 0 && x < w && y < h
}

func (m model) contentClamp(id string, px, py int) (x, y, edge, past int) {
	ox, oy, w, h := m.contentOrigin(id)
	x, y = px-ox, py-oy
	if h < 1 {
		h = 1
	}
	if w < 1 {
		w = 1
	}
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

func (m model) textWheel(msg tea.MouseMsg) (model, tea.Cmd) {
	if m.sel.drag {
		return m.textDrag(msg)
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		m.scrollContent(-3)
		return m, nil
	case tea.MouseButtonWheelDown:
		m.scrollContent(3)
		return m, nil
	case tea.MouseButtonLeft:
		return m.textDrag(msg)
	default:
		return m, nil
	}
}

func (m model) textDrag(msg tea.MouseMsg) (model, tea.Cmd) {
	id := m.logID
	switch {
	case msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft:
		if m.dialogActive() || m.pfOn {
			return m, nil
		}
		if !m.contentInside(id, msg.X, msg.Y) {
			return m, nil
		}
		x, y, ok := m.contentCell(id, msg.X, msg.Y)
		if !ok {
			return m, nil
		}
		m.sel = dragSel{
			drag: true,
			pane: id,
			ax:   x,
			ay:   y,
			bx:   x,
			by:   y,
			mx:   msg.X,
			my:   msg.Y,
			n:    int(time.Now().UnixNano()),
		}
		return m, nil
	case m.sel.drag && (msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown):
		delta := 3
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -3
		}
		m.sel.mx, m.sel.my = msg.X, msg.Y
		m.shiftSel(m.scrollContent(delta))
		return m, nil
	case m.sel.drag && msg.Action == tea.MouseActionMotion:
		m.sel.mx, m.sel.my = msg.X, msg.Y
		cmd := m.textDragPoint(msg.X, msg.Y, false)
		return m, cmd
	case m.sel.drag && msg.Action == tea.MouseActionRelease:
		x, y, _, _ := m.contentClamp(m.sel.pane, msg.X, msg.Y)
		m.sel.bx, m.sel.by = x, y
		m.sel.drag = false
		if m.sel.empty() {
			m.clickContent(m.sel.by)
			m.sel = dragSel{}
			return m, nil
		}
		text := strings.TrimSpace(m.selText())
		if raw, ok := m.selLogText(); ok {
			text = strings.TrimSpace(raw)
		}
		m.sel = dragSel{}
		if text == "" {
			return m, nil
		}
		return m, m.copyCmdAs(text, "selection")
	default:
		return m, nil
	}
}

func (m model) contentCell(id string, px, py int) (x, y int, ok bool) {
	x, y, edge, _ := m.contentClamp(id, px, py)
	return x, y, edge == 0 && m.contentInside(id, px, py)
}

func (m *model) textDragPoint(px, py int, tick bool) tea.Cmd {
	if !m.sel.drag {
		return nil
	}
	x, y, edge, past := m.contentClamp(m.sel.pane, px, py)
	if edge != 0 && tick {
		m.shiftSel(m.scrollContent(edge * dragLines(past)))
	}
	m.sel.bx, m.sel.by = x, y
	if edge == 0 {
		m.sel.ticking = false
		return nil
	}
	if !tick && m.sel.ticking {
		return nil
	}
	m.sel.ticking = true
	n := m.sel.n
	return tea.Tick(shellDragTick, func(time.Time) tea.Msg { return textDragTickMsg{n: n} })
}

type textDragTickMsg struct{ n int }

func (m model) textDragTick(msg textDragTickMsg) (model, tea.Cmd) {
	if !m.sel.drag || msg.n != m.sel.n {
		return m, nil
	}
	cmd := m.textDragPoint(m.sel.mx, m.sel.my, true)
	return m, cmd
}

func (m *model) shiftSel(delta int) {
	if delta == 0 {
		return
	}
	m.sel.ay -= delta
	m.sel.by -= delta
}

func (m model) listHeaderRows() int {
	switch m.stage {
	case "workpods", "res", "rbac", "xray", "helm", "helmhist", "projects":
		return 1
	case "fwds":
		if len(m.forwards) > 0 {
			return 1
		}
	}
	return 0
}

func (m model) listPageStart() int {
	if !m.usesList() {
		return 0
	}
	p := m.content.Paginator
	return p.Page * p.PerPage
}

func (m model) usesList() bool {
	switch m.stage {
	case "workpods", "res", "rbac", "xray", "helm", "helmhist", "projects", "fwds", "files", "contexts", "kind", "kdir", "kust":
		return true
	}
	return false
}

func (m model) listOffset() int {
	off := m.listHeaderRows()
	if !m.usesList() {
		return off
	}
	if m.content.ShowTitle() || m.content.FilterState() == list.Filtering {
		return off + 2
	}
	v := m.content.View()
	first := v
	if i := strings.IndexByte(v, '\n'); i >= 0 {
		first = v[:i]
	}
	if strings.TrimSpace(ansi.Strip(first)) == "" {
		off++
	}
	return off
}

func (m *model) clickContent(y int) {
	if !m.usesList() {
		return
	}
	idx := m.listPageStart() + y - m.listOffset()
	if idx < 0 || idx >= len(m.content.Items()) {
		return
	}
	m.content.Select(idx)
}

func (m *model) scrollContent(delta int) int {
	if delta == 0 {
		return 0
	}
	if m.usesList() {
		before := m.listPageStart() + m.content.Index()
		for i := 0; i < absInt(delta); i++ {
			if delta > 0 {
				m.content.CursorDown()
			} else {
				m.content.CursorUp()
			}
		}
		after := m.listPageStart() + m.content.Index()
		return after - before
	}
	if m.viewing() {
		before := m.viewportTop()
		m.scroll(delta)
		return m.viewportTop() - before
	}
	return 0
}

func (m model) viewportTop() int {
	w := m.viewerWidth()
	rows := m.textRows()
	if m.paintsViewport() {
		return m.viewTop(m.visualCount(w), rows)
	}
	return m.shownTop(m.visualLines(w), rows)
}

func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func (m model) selText() string {
	_, _, w, h := m.contentOrigin(m.sel.pane)
	body := m.selBody(w, h)
	lines := strings.Split(padBlock(body, w, h), "\n")
	x0, y0, x1, y1 := m.sel.ordered()
	if y0 < 0 {
		x0, y0 = 0, 0
	}
	if y1 >= len(lines) {
		y1 = len(lines) - 1
		x1 = w
	}
	if y1 < y0 {
		return ""
	}
	var out []string
	for y := y0; y <= y1 && y < len(lines); y++ {
		plain := ansi.Strip(lines[y])
		start, end := 0, visWidth(plain)
		if y == y0 {
			start = x0
		}
		if y == y1 {
			end = x1 + 1
		}
		out = append(out, strings.TrimRight(visSlice(plain, start, end), " "))
	}
	return strings.Join(out, "\n")
}

func (m model) selBody(w, h int) string {
	if m.sel.pane != m.logID {
		return ""
	}
	if m.ed != nil {
		return m.ed.body(false, w, h, m.cfg.Keys.Back.Label())
	}
	m.boxH = h
	return m.rightBody(w)
}

func (m model) paintSel(body string, w, h int) string {
	if !m.sel.drag || m.sel.pane != m.logID || m.sel.empty() {
		return body
	}
	lines := strings.Split(padBlock(body, w, h), "\n")
	x0, y0, x1, y1 := m.sel.ordered()
	st := dragSelStyle()
	logRows, logFrom := m.logSelRows(w)
	for y := range lines {
		if y < y0 || y > y1 {
			continue
		}
		plain := padPlain(ansi.Strip(lines[y]), w)
		start, end := 0, visWidth(plain)
		if logRows != nil {
			if !logRows[y] {
				continue
			}
			start = logFrom
			end = len(strings.TrimRight(plain, " "))
		} else {
			if y == y0 {
				start = x0
			}
			if y == y1 {
				end = x1 + 1
			}
		}
		left := visSlice(plain, 0, start)
		mid := visSlice(plain, start, end)
		right := visSlice(plain, end, visWidth(plain))
		lines[y] = left + st.Render(mid) + right
	}
	return strings.Join(lines, "\n")
}

func visWidth(s string) int {
	return textWidth(s)
}

func visSlice(s string, start, end int) string {
	if start < 0 {
		start = 0
	}
	if end <= start {
		return ""
	}
	var b strings.Builder
	col := 0
	for _, r := range s {
		w := 1
		if r == utf8.RuneError {
			w = 1
		} else if n := runeWidth(r); n > 0 {
			w = n
		}
		next := col + w
		if col >= start && next <= end {
			b.WriteRune(r)
		}
		col = next
		if col >= end {
			break
		}
	}
	return b.String()
}

func runeWidth(r rune) int {
	if r >= 0x20 && r < 0x7f {
		return 1
	}
	w := ansi.StringWidth(string(r))
	if w < 1 {
		return 1
	}
	return w
}

func (m model) logSelView() bool {
	return m.sel.pane == m.logID && (m.stage == "logs" || m.stage == "mlogs") && m.ed == nil
}

func (m model) logSelRows(w int) (map[int]bool, int) {
	if !m.logSelView() {
		return nil, 0
	}
	lines := m.visualLines(w)
	top := m.shownTop(lines, m.textRows())
	_, y0, _, y1 := m.sel.ordered()
	rows := map[int]bool{}
	for y := y0; y <= y1; y++ {
		i := top + y - 1
		if y >= 1 && i >= 0 && i < len(lines) && lines[i].num != logMarkNum {
			rows[y] = true
		}
	}
	return rows, logGutter(m.logicalLines(w)) + 1
}

func (m model) selLogText() (string, bool) {
	if m.sel.pane != m.logID || (m.stage != "logs" && m.stage != "mlogs") || (m.ed != nil && m.ed.live()) {
		return "", false
	}
	w := m.viewerWidth()
	lines := m.visualLines(w)
	top := m.shownTop(lines, m.textRows())
	logical := m.textLines()
	_, y0, _, y1 := m.sel.ordered()
	first, last := -1, -1
	for y := y0; y <= y1; y++ {
		i := top + y - 1
		if y < 1 || i < 0 || i >= len(lines) {
			continue
		}
		n := lines[i].num
		for j := i; n < 0 && n != logMarkNum && j > 0; j-- {
			n = lines[j-1].num
		}
		if n < 0 || n >= len(logical) {
			continue
		}
		if first < 0 {
			first = n
		}
		last = n
	}
	if first < 0 {
		return "", true
	}
	text, _ := m.copyText(first, last)
	return text, true
}
