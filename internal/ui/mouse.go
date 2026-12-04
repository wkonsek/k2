package ui

import (
	"k2/internal/layout"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) paneHitRects() map[string]layout.Rect {
	if m.zoom {
		h := m.height - m.tabBarRows() - 1
		if h < 1 {
			h = 1
		}
		return map[string]layout.Rect{
			m.logID: {X: 0, Y: m.tabBarRows(), W: max(m.width, 1), H: h},
		}
	}
	ox, oy := m.mainOrigin()
	oy += m.tabBarRows()
	area := m.paneArea()
	out := map[string]layout.Rect{}
	for id, r := range m.rects(m.tab) {
		sr := layout.Rect{X: ox + 1 + r.X, Y: oy + 1 + r.Y, W: r.W, H: r.H}
		if r.X == 0 {
			sr.X--
			sr.W++
		}
		if r.X+r.W >= area.W {
			sr.W++
		}
		if r.Y == 0 {
			sr.Y--
			sr.H++
		}
		if r.Y+r.H >= area.H {
			sr.H++
		}
		out[id] = sr
	}
	return out
}

func (m model) paneAt(x, y int) (id string, ok bool) {
	for id, r := range m.paneHitRects() {
		if r.Contains(x, y) {
			return id, true
		}
	}
	return "", false
}

func (m model) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	if m.dlg != nil && m.dlg.act == "help" {
		return m.helpWheel(msg)
	}
	if m.ed != nil && m.ed.drag {
		return m.shellWheel(msg)
	}
	if m.cfg.Mouse.FocusOnClick && msg.Button == tea.MouseButtonLeft && msg.Action == tea.MouseActionPress && !m.dialogActive() && !m.pfOn && m.copy == nil {
		if id, ok := m.paneAt(msg.X, msg.Y); ok && id != m.logID {
			m.focusID(id)
			return m, nil
		}
	}
	return m.shellWheel(msg)
}
