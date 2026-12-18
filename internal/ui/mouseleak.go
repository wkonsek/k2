package ui

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	mouseLeakWait  = 80 * time.Millisecond
	mouseBurstSpan = 300 * time.Millisecond
)

var (
	sgrMouseFull = regexp.MustCompile(`^\[?<(\d+);(\d+);(\d+)([Mm])`)
	sgrMousePart = regexp.MustCompile(`^\[?<?\d*(?:;\d*(?:;\d*)?)?$`)
	sgrMouseTail = regexp.MustCompile(`^\d+;\d+;\d+[Mm]`)
)

type mouseLeakMsg struct{ n int }

type mouseLeak struct {
	pend string
	esc  bool
	n    int
	pass bool
	last time.Time
}

func keyRaw(msg tea.KeyMsg) (string, bool) {
	if msg.Paste {
		return "", false
	}
	switch msg.Type {
	case tea.KeyEscape:
		if msg.Alt {
			return "", false
		}
		return "\x1b", true
	case tea.KeyRunes:
		s := string(msg.Runes)
		if msg.Alt {
			s = "\x1b" + s
		}
		return s, true
	}
	return "", false
}

func parseSGRMouse(b, x, y, end string) tea.MouseMsg {
	btn, _ := strconv.Atoi(b)
	cx, _ := strconv.Atoi(x)
	cy, _ := strconv.Atoi(y)
	m := tea.MouseMsg{X: cx - 1, Y: cy - 1, Shift: btn&4 != 0, Alt: btn&8 != 0, Ctrl: btn&16 != 0}
	switch {
	case btn&64 != 0:
		m.Action = tea.MouseActionPress
		m.Button = tea.MouseButtonWheelUp
		if btn&1 != 0 {
			m.Button = tea.MouseButtonWheelDown
		}
	default:
		m.Action = tea.MouseActionPress
		switch btn & 3 {
		case 0:
			m.Button = tea.MouseButtonLeft
		case 1:
			m.Button = tea.MouseButtonMiddle
		case 2:
			m.Button = tea.MouseButtonRight
		default:
			m.Button = tea.MouseButtonNone
		}
	}
	if btn&32 != 0 {
		m.Action = tea.MouseActionMotion
	}
	if end == "m" || (btn&3 == 3 && btn&64 == 0) {
		m.Action = tea.MouseActionRelease
	}
	return m
}

func (m model) mouseLeakTick() tea.Cmd {
	n := m.mouseIn.n
	return tea.Tick(mouseLeakWait, func(time.Time) tea.Msg { return mouseLeakMsg{n} })
}

func (m model) replay(msgs ...tea.Msg) (model, tea.Cmd) {
	var cmds []tea.Cmd
	for _, msg := range msgs {
		m.mouseIn.pass = true
		next, cmd := m.Update(msg)
		m = next.(model)
		m.mouseIn.pass = false
		cmds = append(cmds, cmd)
	}
	return m, tea.Batch(cmds...)
}

var escKey = tea.KeyMsg{Type: tea.KeyEscape}

func (m model) replayPending() (model, tea.Cmd) {
	pend := m.mouseIn.pend
	m.mouseIn.pend, m.mouseIn.esc = "", false
	if pend == "" || sgrMouseTail.MatchString(pend) || strings.ContainsAny(pend, "<") {
		return m, nil
	}
	switch pend {
	case "\x1b":
		return m.replay(escKey)
	case "\x1b[":
		return m.replay(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
	}
	return m.replay(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pend)})
}

func (m model) filterMouseLeak(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if tick, ok := msg.(mouseLeakMsg); ok {
		if tick.n != m.mouseIn.n || m.mouseIn.pend == "" {
			m.skipView = true
			return m, nil, true
		}
		next, cmd := m.replayPending()
		return next, cmd, true
	}
	key, ok := msg.(tea.KeyMsg)
	if ok && m.mouseIn.pass {
		return m, nil, false
	}
	if !ok {
		if mm, isMouse := msg.(tea.MouseMsg); isMouse {
			if mm.Action == tea.MouseActionMotion {
				m.mouseIn.last = time.Now()
			}
			if m.mouseIn.pend != "" {
				m.mouseIn.pend, m.mouseIn.esc = "", false
				m.mouseIn.n++
			}
		}
		return m, nil, false
	}
	raw, ok := keyRaw(key)
	if !ok {
		if m.mouseIn.pend != "" {
			next, cmd := m.replayPending()
			n2, c2 := next.Update(msg)
			return n2, tea.Batch(cmd, c2), true
		}
		return m, nil, false
	}
	if m.mouseIn.pend == "" {
		switch {
		case raw == "\x1b" && (m.dragging() || time.Since(m.mouseIn.last) < mouseBurstSpan):
			m.mouseIn.pend, m.mouseIn.esc = "\x1b", false
			m.mouseIn.n++
			m.skipView = true
			return m, m.mouseLeakTick(), true
		case raw == "\x1b":
			m.mouseIn.esc = true
			return m, nil, false
		case strings.HasPrefix(raw, "\x1b[<") || strings.HasPrefix(raw, "[<"):
			m.mouseIn.esc = false
			return m.consumeMouseText(strings.TrimPrefix(raw, "\x1b"))
		case raw == "\x1b[" || m.mouseIn.esc && raw == "[":
			m.mouseIn.pend, m.mouseIn.esc = "\x1b[", false
			m.mouseIn.n++
			m.skipView = true
			return m, m.mouseLeakTick(), true
		case m.mouseIn.esc && sgrMouseTail.MatchString(raw):
			m.mouseIn.esc = false
			loc := sgrMouseTail.FindStringIndex(raw)
			if rest := raw[loc[1]:]; rest != "" {
				return m.consumeMouseText("[<" + raw)
			}
			return m, nil, true
		}
		m.mouseIn.esc = false
		return m, nil, false
	}
	pend := m.mouseIn.pend
	m.mouseIn.pend = ""
	if pend == "\x1b" {
		if strings.HasPrefix(raw, "[<") {
			return m.consumeMouseText(raw)
		}
		if raw == "[" {
			m.mouseIn.pend = "\x1b["
			m.mouseIn.n++
			m.skipView = true
			return m, m.mouseLeakTick(), true
		}
		m.mouseIn.esc = false
		m, cmd := m.replay(escKey)
		n2, c2, handled := m.filterMouseLeak(msg)
		if !handled {
			n2, c2 = n2.(model).Update(msg)
		}
		return n2, tea.Batch(cmd, c2), true
	}
	if pend == "\x1b[" {
		if raw == "\x1b" {
			m, cmd := m.replay(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
			m.mouseIn.esc = true
			n2, c2, handled := m.filterMouseLeak(msg)
			if !handled {
				n2, c2 = n2.(model).replay(msg)
			}
			return n2, tea.Batch(cmd, c2), true
		}
		if strings.HasPrefix(raw, "<") {
			return m.consumeMouseText("[" + raw)
		}
		m, cmd := m.replay(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
		n3, c3, handled := m.filterMouseLeak(msg)
		if !handled {
			n3, c3 = n3.(model).replay(msg)
		}
		return n3, tea.Batch(cmd, c3), true
	}
	joined := pend + raw
	if sgrMouseTail.MatchString(joined) && !strings.Contains(pend, "<") {
		loc := sgrMouseTail.FindStringIndex(joined)
		rest := joined[loc[1]:]
		m.mouseIn.esc = true
		if rest == "" {
			return m, nil, true
		}
		n2, c2, handled := m.filterMouseLeak(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(rest)})
		if !handled {
			n2, c2 = n2.(model).Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(rest)})
		}
		return n2, c2, true
	}
	return m.consumeMouseText(joined)
}

func (m model) consumeMouseText(s string) (tea.Model, tea.Cmd, bool) {
	var cmds []tea.Cmd
	drew := false
	for s != "" {
		if loc := sgrMouseFull.FindStringSubmatchIndex(s); loc != nil {
			mm := parseSGRMouse(s[loc[2]:loc[3]], s[loc[4]:loc[5]], s[loc[6]:loc[7]], s[loc[8]:loc[9]])
			s = s[loc[1]:]
			var cmdP tea.Cmd
			var skip bool
			m, _, cmdP, skip = m.paceDrag(mm)
			if skip {
				cmds = append(cmds, cmdP)
				continue
			}
			next, cmd := m.handleMouse(mm)
			m = next.(model)
			drew = true
			cmds = append(cmds, cmd)
			continue
		}
		if sgrMousePart.MatchString(s) {
			m.mouseIn.pend = s
			m.mouseIn.n++
			if !drew {
				m.skipView = true
			}
			cmds = append(cmds, m.mouseLeakTick())
			return m, tea.Batch(cmds...), true
		}
		if loc := sgrMouseTail.FindStringIndex(s); loc != nil && loc[0] == 0 {
			s = s[loc[1]:]
			continue
		}
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
		m = next.(model)
		cmds = append(cmds, cmd)
		break
	}
	return m, tea.Batch(cmds...), true
}
