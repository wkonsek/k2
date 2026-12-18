package ui

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const dragFrame = 33 * time.Millisecond

type dragPace struct {
	last   time.Time
	frame  string
	pend   *tea.MouseMsg
	queued bool
}

type dragFlushMsg struct{}

func (m model) dragging() bool {
	return m.sel.drag || (m.ed != nil && m.ed.drag)
}

func (m model) paceDrag(msg tea.Msg) (model, tea.Msg, tea.Cmd, bool) {
	if m.pace == nil {
		m.pace = &dragPace{}
	}
	p := m.pace
	switch msg := msg.(type) {
	case dragFlushMsg:
		p.queued = false
		if p.pend == nil {
			m.skipView = true
			return m, nil, nil, true
		}
		next := *p.pend
		p.pend = nil
		p.last = time.Now()
		return m, next, nil, false
	case tea.MouseMsg:
		if msg.Action != tea.MouseActionMotion || !m.dragging() {
			p.pend = nil
			p.last = time.Time{}
			return m, msg, nil, false
		}
		now := time.Now()
		if wait := dragFrame - now.Sub(p.last); wait > 0 && p.frame != "" {
			p.pend = &msg
			m.skipView = true
			if p.queued {
				return m, nil, nil, true
			}
			p.queued = true
			return m, nil, tea.Tick(wait, func(time.Time) tea.Msg { return dragFlushMsg{} }), true
		}
		p.pend = nil
		p.last = now
	}
	return m, msg, nil, false
}
