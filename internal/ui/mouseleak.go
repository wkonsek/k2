package ui

import (
	"regexp"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

const mouseLeakWait = 80 * time.Millisecond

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

func (m model) replayPending() (model, tea.Cmd) {
	pend := m.mouseIn.pend
	m.mouseIn.pend, m.mouseIn.esc = "", false
	if pend == "" || sgrMouseTail.MatchString(pend) || strings.ContainsAny(pend, "<") {
		return m, nil
	}
	if pend == "\x1b" {
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
		return next.(model), cmd
	}
	next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(pend)})
	return next.(model), cmd
}

func (m model) filterMouseLeak(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if tick, ok := msg.(mouseLeakMsg); ok {
		if tick.n != m.mouseIn.n || m.mouseIn.pend == "" {
			return m, nil, true
		}
		next, cmd := m.replayPending()
		return next, cmd, true
	}
	key, ok := msg.(tea.KeyMsg)
	if !ok {
		if _, isMouse := msg.(tea.MouseMsg); isMouse && m.mouseIn.pend != "" {
			m.mouseIn.pend, m.mouseIn.esc = "", false
			m.mouseIn.n++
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
		case raw == "\x1b":
			m.mouseIn.esc = true
			return m, nil, false
		case strings.HasPrefix(raw, "\x1b[<") || strings.HasPrefix(raw, "[<"):
			m.mouseIn.esc = false
			return m.consumeMouseText(strings.TrimPrefix(raw, "\x1b"))
		case m.mouseIn.esc && raw == "[":
			m.mouseIn.pend, m.mouseIn.esc = "\x1b[", false
			m.mouseIn.n++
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
			return m, m.mouseLeakTick(), true
		}
		m.mouseIn.esc = false
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
		m = next.(model)
		n2, c2, handled := m.filterMouseLeak(msg)
		if !handled {
			n2, c2 = n2.(model).Update(msg)
		}
		return n2, tea.Batch(cmd, c2), true
	}
	if pend == "\x1b[" {
		if raw == "\x1b" {
			m.mouseIn.esc = true
			next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
			m = next.(model)
			n2, c2 := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[")})
			return n2, tea.Batch(cmd, c2), true
		}
		if strings.HasPrefix(raw, "<") {
			return m.consumeMouseText("[" + raw)
		}
		next, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEscape})
		m = next.(model)
		n2, c2 := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("[")})
		m = n2.(model)
		n3, c3, handled := m.filterMouseLeak(msg)
		if !handled {
			n3, c3 = n3.(model).Update(msg)
		}
		return n3, tea.Batch(cmd, c2, c3), true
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
	for s != "" {
		if loc := sgrMouseFull.FindStringSubmatchIndex(s); loc != nil {
			mm := parseSGRMouse(s[loc[2]:loc[3]], s[loc[4]:loc[5]], s[loc[6]:loc[7]], s[loc[8]:loc[9]])
			s = s[loc[1]:]
			next, cmd := m.handleMouse(mm)
			m = next.(model)
			cmds = append(cmds, cmd)
			continue
		}
		if sgrMousePart.MatchString(s) {
			m.mouseIn.pend = s
			m.mouseIn.n++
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
