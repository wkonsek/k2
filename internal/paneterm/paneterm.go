package paneterm

import (
	"errors"
	"image/color"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/vt"
	"github.com/creack/pty"
)

var Frame = 12 * time.Millisecond

type Term struct {
	ID  string
	emu *vt.Emulator

	ptmx *os.File
	cmd  *exec.Cmd

	dirty chan struct{}
	done  chan struct{}

	mu      sync.Mutex
	w, h    int
	code    int
	err     error
	closed  bool
	stopped atomic.Bool
	mouse   atomic.Uint32
	waiting atomic.Bool
}

type OutputMsg struct{ T *Term }

type ExitMsg struct {
	T    *Term
	Code int
	Err  error
}

func Start(id string, cmd *exec.Cmd, w, h int) (*Term, error) {
	w, h = max(w, 2), max(h, 1)
	if cmd.Env == nil {
		cmd.Env = os.Environ()
	}
	if !hasEnv(cmd.Env, "TERM") || envIs(cmd.Env, "TERM", "") || envIs(cmd.Env, "TERM", "dumb") {
		cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	}
	cmd.Env = append(cmd.Env, "COLUMNS=", "LINES=")
	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
	if err != nil {
		return nil, err
	}
	t := &Term{
		ID: id, emu: vt.NewEmulator(w, h), ptmx: ptmx, cmd: cmd, w: w, h: h,
		dirty: make(chan struct{}, 1), done: make(chan struct{}),
	}
	t.emu.SetCallbacks(vt.Callbacks{
		EnableMode:  func(mode ansi.Mode) { t.noteMouse(mode, true) },
		DisableMode: func(mode ansi.Mode) { t.noteMouse(mode, false) },
	})
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		buf := make([]byte, 32*1024)
		for {
			n, err := ptmx.Read(buf)
			if n > 0 {
				t.mu.Lock()
				_, _ = t.emu.Write(buf[:n])
				t.mu.Unlock()
				select {
				case t.dirty <- struct{}{}:
				default:
				}
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, 4096)
		for {
			n, err := t.emu.Read(buf)
			if t.stopped.Load() || err != nil {
				return
			}
			_, _ = ptmx.Write(buf[:n])
		}
	}()
	go func() {
		werr := cmd.Wait()
		select {
		case <-readDone:
		case <-time.After(200 * time.Millisecond):
		}
		t.mu.Lock()
		t.code = cmd.ProcessState.ExitCode()
		var ee *exec.ExitError
		if werr != nil && !errors.As(werr, &ee) {
			t.err = werr
		}
		t.mu.Unlock()
		t.shutdown()
		close(t.done)
	}()
	return t, nil
}

func (t *Term) shutdown() {
	_ = t.ptmx.Close()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.closed = true
	t.stopped.Store(true)
	_, _ = io.WriteString(t.emu.InputPipe(), "")
}

func (t *Term) Next() tea.Cmd {
	return func() tea.Msg {
		if !t.waiting.CompareAndSwap(false, true) {
			return nil
		}
		defer t.waiting.Store(false)
		select {
		case <-t.done:
			return t.exitMsg()
		case <-t.dirty:
		}

		select {
		case <-t.done:
			return t.exitMsg()
		case <-time.After(Frame):
		}
		return OutputMsg{T: t}
	}
}

func (t *Term) exitMsg() tea.Msg {
	t.mu.Lock()
	defer t.mu.Unlock()
	return ExitMsg{T: t, Code: t.code, Err: t.err}
}

func (t *Term) Done() <-chan struct{} { return t.done }

func (t *Term) Exited() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *Term) Kill() {
	if t.cmd.Process != nil {
		_ = t.cmd.Process.Signal(sighup)
		go func() {
			select {
			case <-t.done:
			case <-time.After(2 * time.Second):
				_ = t.cmd.Process.Kill()
			}
		}()
	}
}

func (t *Term) Size() (w, h int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.w, t.h
}

func (t *Term) Resize(w, h int) {
	w, h = max(w, 2), max(h, 1)
	t.mu.Lock()
	if (w == t.w && h == t.h) || t.closed {
		t.mu.Unlock()
		return
	}
	t.w, t.h = w, h
	t.emu.Resize(w, h)
	t.mu.Unlock()
	_ = pty.Setsize(t.ptmx, &pty.Winsize{Cols: uint16(w), Rows: uint16(h)})
}

func (t *Term) Key(k tea.KeyMsg) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return false
	}
	if k.Paste {
		t.emu.Paste(string(k.Runes))
		return true
	}
	if ev, ok := uvKey(k); ok {
		t.emu.SendKey(ev)
		return true
	}
	s, ok := keyBytes(k)
	if !ok {
		return false
	}
	t.emu.SendText(s)
	return true
}

func (t *Term) Text(s string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.closed {
		t.emu.SendText(s)
	}
}

func (t *Term) Paste(s string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || s == "" {
		return false
	}
	t.emu.Paste(s)
	return true
}

const (
	mouseX10 uint32 = 1 << iota
	mouse1000
	mouse1001
	mouse1002
	mouse1003
	mouse1006
	mouseReport = mouseX10 | mouse1000 | mouse1001 | mouse1002 | mouse1003
	mouseDrag   = mouse1002 | mouse1003
)

func (t *Term) noteMouse(mode ansi.Mode, on bool) {
	var bit uint32
	switch mode {
	case ansi.ModeMouseX10:
		bit = mouseX10
	case ansi.ModeMouseNormal:
		bit = mouse1000
	case ansi.ModeMouseHighlight:
		bit = mouse1001
	case ansi.ModeMouseButtonEvent:
		bit = mouse1002
	case ansi.ModeMouseAnyEvent:
		bit = mouse1003
	case ansi.ModeMouseExtSgr:
		bit = mouse1006
	default:
		return
	}
	cur := t.mouse.Load()
	switch {
	case bit&mouseReport != 0 && on:
		cur = cur&^mouseReport | bit
	case bit&mouseReport != 0:
		cur &^= mouseReport
	case on:
		cur |= bit
	default:
		cur &^= bit
	}
	t.mouse.Store(cur)
}

func (t *Term) MouseOn() bool {
	return t.mouse.Load()&mouseReport != 0
}

func (t *Term) SendMouse(x, y int, msg tea.MouseMsg) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.mouse.Load()&mouseReport == 0 {
		return false
	}
	if msg.Action == tea.MouseActionMotion && !tea.MouseEvent(msg).IsWheel() && t.mouse.Load()&mouseDrag == 0 {
		return false
	}
	m := uv.Mouse{X: x, Y: y, Button: uv.MouseButton(msg.Button)}
	if msg.Shift {
		m.Mod |= uv.ModShift
	}
	if msg.Alt {
		m.Mod |= uv.ModAlt
	}
	if msg.Ctrl {
		m.Mod |= uv.ModCtrl
	}
	var ev vt.Mouse
	switch {
	case tea.MouseEvent(msg).IsWheel():
		ev = uv.MouseWheelEvent(m)
	case msg.Action == tea.MouseActionRelease:
		ev = uv.MouseReleaseEvent(m)
	case msg.Action == tea.MouseActionMotion:
		ev = uv.MouseMotionEvent(m)
	default:
		ev = uv.MouseClickEvent(m)
	}
	t.emu.SendMouse(ev)
	return true
}

func (t *Term) ScrollbackLen() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.emu.ScrollbackLen()
}

func (t *Term) AltScreen() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.emu.IsAltScreen()
}

func (t *Term) Plain() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, h := t.w, t.h
	lines := make([]string, h)
	for y := range h {
		var b strings.Builder
		for x := 0; x < w; x++ {
			c := t.emu.CellAt(x, y)
			if c == nil || c.IsZero() {
				continue
			}
			b.WriteString(c.String())
		}
		lines[y] = strings.TrimRight(b.String(), " ")
	}
	return strings.Join(lines, "\n")
}

func (t *Term) View(cursor bool) string {
	return t.viewAt(cursor, 0, -1, -1, -1, -1, nil, nil)
}

func (t *Term) ViewOffset(cursor bool, up int) string {
	return t.viewAt(cursor, up, -1, -1, -1, -1, nil, nil)
}

func (t *Term) ViewSelected(cursor bool, up, x0, y0, x1, y1 int, fg, bg color.Color) string {
	return t.viewAt(cursor, up, x0, y0, x1, y1, fg, bg)
}

func (t *Term) viewAt(cursor bool, up, x0, y0, x1, y1 int, selFg, selBg color.Color) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, h := t.w, t.h
	sb := t.emu.ScrollbackLen()
	if t.emu.IsAltScreen() {
		up = 0
	}
	up = max(0, min(up, sb))
	cur := t.emu.CursorPosition()
	showCur := cursor && up == 0 && !t.emu.CursorHidden()
	mark := x0 >= 0
	var out strings.Builder
	line := make(uv.Line, w)
	for y := range h {
		idx := sb - up + y
		for x := range w {
			c := t.cellAt(idx, sb, x)
			if c == nil {
				line[x] = uv.EmptyCell
				continue
			}
			line[x] = *c
		}
		if mark {
			for x := range w {
				if !cellSelected(x, idx, x0, y0, x1, y1) {
					continue
				}
				c := &line[x]
				if c.Content == "" {
					c.Content, c.Width = " ", 1
				}
				if selFg != nil || selBg != nil {
					c.Style.Fg = selFg
					c.Style.Bg = selBg
					c.Style.Attrs &^= uv.AttrReverse
				} else {
					c.Style.Attrs |= uv.AttrReverse
				}
			}
		}
		if showCur && y == cur.Y && cur.X >= 0 && cur.X < w {
			c := &line[cur.X]
			if c.IsZero() && cur.X > 0 {
				c = &line[cur.X-1]
			}
			if c.Content == "" {
				c.Content, c.Width = " ", 1
			}
			c.Style.Attrs ^= uv.AttrReverse
		}
		s := line.Render()
		if pad := w - ansi.StringWidth(s); pad > 0 {
			s += strings.Repeat(" ", pad)
		}
		if y > 0 {
			out.WriteByte('\n')
		}
		out.WriteString(s)
	}
	return out.String()
}

func (t *Term) cellAt(idx, sb, x int) *uv.Cell {
	if idx < sb {
		return t.emu.ScrollbackCellAt(x, idx)
	}
	return t.emu.CellAt(x, idx-sb)
}

func cellSelected(x, y, x0, y0, x1, y1 int) bool {
	if y0 > y1 || (y0 == y1 && x0 > x1) {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	if y < y0 || y > y1 {
		return false
	}
	if y == y0 && x < x0 {
		return false
	}
	if y == y1 && x > x1 {
		return false
	}
	return true
}

func (t *Term) Transcript() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, h := t.w, t.h
	sb := t.emu.ScrollbackLen()
	lines := make([]string, 0, sb+h)
	for idx := 0; idx < sb+h; idx++ {
		lines = append(lines, t.rowString(idx, sb, w))
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

func (t *Term) Selected(x0, y0, x1, y1 int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	w, h := t.w, t.h
	sb := t.emu.ScrollbackLen()
	if y0 > y1 || (y0 == y1 && x0 > x1) {
		x0, y0, x1, y1 = x1, y1, x0, y0
	}
	last := sb + h - 1
	y0, y1 = max(0, y0), min(last, y1)
	var rows []string
	for y := y0; y <= y1; y++ {
		row := []rune(t.rowString(y, sb, w))
		a, b := 0, len(row)
		if y == y0 {
			a = min(x0, len(row))
		}
		if y == y1 {
			b = min(x1+1, len(row))
		}
		if a > b {
			a = b
		}
		rows = append(rows, strings.TrimRight(string(row[a:b]), " "))
	}
	return strings.Join(rows, "\n")
}

func (t *Term) Row(row int) string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.rowString(row, t.emu.ScrollbackLen(), t.w)
}

func (t *Term) DocRow(up, y int) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	sb := t.emu.ScrollbackLen()
	if t.emu.IsAltScreen() {
		up = 0
	}
	up = max(0, min(up, sb))
	return sb - up + y
}

func (t *Term) rowString(idx, sb, w int) string {
	var b strings.Builder
	for x := 0; x < w; x++ {
		c := t.cellAt(idx, sb, x)
		if c == nil || c.IsZero() || c.Content == "" {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(c.Content)
		if c.Width > 1 {
			x += c.Width - 1
		}
	}
	return strings.TrimRight(b.String(), " ")
}

func hasEnv(env []string, k string) bool {
	for _, e := range env {
		if strings.HasPrefix(e, k+"=") {
			return true
		}
	}
	return false
}

func envIs(env []string, k, v string) bool {
	val, found := "", false
	for _, e := range env {
		if strings.HasPrefix(e, k+"=") {
			val, found = strings.TrimPrefix(e, k+"="), true
		}
	}
	return found && val == v
}
