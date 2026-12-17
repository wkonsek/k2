package ui

import (
	"time"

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
	out := map[string]layout.Rect{}
	for id, r := range m.rects(m.tab) {
		out[id] = layout.Rect{X: ox + r.X, Y: oy + r.Y, W: r.W, H: r.H}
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
	if m.copy != nil {
		return m, nil
	}
	if m.dlg != nil && m.dlg.act == "help" {
		return m.helpWheel(msg)
	}
	if m.ed != nil && m.ed.drag {
		return m.shellWheel(msg)
	}
	if m.sel.drag {
		return m.textDrag(msg)
	}
	if msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft && !m.dialogActive() && !m.pfOn {
		if t, ok := m.tabAt(msg.X, msg.Y); ok {
			now := time.Now()
			dbl := !m.tabClicks.at.IsZero() && now.Sub(m.tabClicks.at) <= multiClickGap && m.tabClicks.tab == t
			if dbl {
				m.tabClicks = tabClick{}
				var cmd tea.Cmd
				if t != m.tab {
					m.switchTab(t)
					cmd = m.relayout()
				}
				return m.openRenameTab(), cmd
			}
			m.tabClicks = tabClick{at: now, tab: t}
			if t != m.tab {
				m.switchTab(t)
				return m, m.relayout()
			}
			return m, nil
		}
	}
	if m.cfg.Mouse.FocusOnClick && msg.Action == tea.MouseActionPress && !m.dialogActive() && !m.pfOn {
		if id, ok := m.paneAt(msg.X, msg.Y); ok && id != m.logID {
			if msg.Button == tea.MouseButtonLeft || msg.Button == tea.MouseButtonRight || msg.Button == tea.MouseButtonMiddle {
				m.focusID(id)
				return m, nil
			}
		}
	}
	if m.forwardTermMouse(msg) {
		return m, nil
	}
	if cmd := m.termPasteClick(msg); cmd != nil {
		return m, cmd
	}
	if m.ed != nil && m.ed.live() && m.ed.kind == "shell" && !m.ed.t.AltScreen() {
		return m.shellWheel(msg)
	}
	return m.textWheel(msg)
}
