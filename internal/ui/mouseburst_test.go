package ui

import (
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type chunkReader struct {
	parts [][]byte
	empty chan struct{}
	done  chan struct{}
}

func (c *chunkReader) Read(p []byte) (int, error) {
	if len(c.parts) == 0 {
		close(c.empty)
		<-c.done
		return 0, io.EOF
	}
	n := copy(p, c.parts[0])
	c.parts[0] = c.parts[0][n:]
	if len(c.parts[0]) == 0 {
		c.parts = c.parts[1:]
	}
	return n, nil
}

type inputRecorder struct{ msgs *[]tea.Msg }

type stopRecorder struct{}

func (r inputRecorder) Init() tea.Cmd { return nil }

func (r inputRecorder) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		*r.msgs = append(*r.msgs, msg)
	case stopRecorder:
		return r, tea.Quit
	}
	return r, nil
}

func (r inputRecorder) View() string { return "" }

func terminalInput(t *testing.T, parts ...string) []tea.Msg {
	t.Helper()
	var bs [][]byte
	for _, p := range parts {
		bs = append(bs, []byte(p))
	}
	var got []tea.Msg
	in := &chunkReader{parts: bs, empty: make(chan struct{}), done: make(chan struct{})}
	p := tea.NewProgram(inputRecorder{&got}, tea.WithInput(in), tea.WithOutput(io.Discard), tea.WithoutRenderer(), tea.WithoutSignalHandler())
	go func() {
		<-in.empty
		time.Sleep(30 * time.Millisecond)
		p.Send(stopRecorder{})
	}()
	if _, err := p.Run(); err != nil {
		t.Fatal(err)
	}
	close(in.done)
	return got
}

func TestWideMouseBurstSplitsNeverReachTheShell(t *testing.T) {
	burst := "\x1b[<32;204;28M\x1b[<32;185;26M\x1b[<32;181;27M"
	var feeds [][]tea.Msg
	for i := 1; i < len(burst); i++ {
		feeds = append(feeds, terminalInput(t, burst[:i], burst[i:]))
	}
	long := strings.Repeat("\x1b[<32;204;128M\x1b[<32;231;99M", 40)
	feeds = append(feeds, terminalInput(t, long), terminalInput(t, long[:7], long[7:300], long[300:]))
	altSplit := false
	for _, f := range feeds {
		for _, msg := range f {
			if k, ok := msg.(tea.KeyMsg); ok && k.Alt && string(k.Runes) == "[" {
				altSplit = true
			}
		}
	}
	if !altSplit {
		t.Fatal("bubbletea no longer splits a report into alt+[; the burst test needs a new shape")
	}

	h := startSelectShell(t, nil)
	shellCopies(t)
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	for _, f := range feeds {
		for _, msg := range f {
			h.send(msg)
		}
		if h.m.mouseIn.pend != "" {
			t.Fatalf("left pending %q", h.m.mouseIn.pend)
		}
	}
	if !h.m.ed.drag {
		t.Fatal("drag was interrupted by a split burst")
	}
	h.send(tea.MouseMsg{X: x + 4, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.typeText("END")
	h.pump(func() bool { return strings.Contains(h.screen(), "END") }, "typed END")
	out := h.screen()
	for _, bad := range []string{"32;", "204", ";28M", "<", "["} {
		if strings.Contains(out, bad) {
			t.Fatalf("mouse report text %q reached the shell:\n%q", bad, strings.TrimSpace(out))
		}
	}
}

func TestAltBracketSplitIsParsedWithWideX(t *testing.T) {
	h := startSelectShell(t, nil)
	h.m.width = 260
	h.m.refit()
	before := h.m.mouseIn.n
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
	if h.m.mouseIn.pend != "\x1b[" {
		t.Fatalf("alt+[ not held: %q", h.m.mouseIn.pend)
	}
	h.send(runes("<"))
	h.send(runes("32;204;28M"))
	if h.m.mouseIn.pend != "" || h.m.mouseIn.n == before {
		t.Fatalf("pending %q", h.m.mouseIn.pend)
	}
	if mm := parseSGRMouse("32", "204", "28", "M"); mm.X != 203 || mm.Y != 27 || mm.Action != tea.MouseActionMotion {
		t.Fatalf("%+v", mm)
	}
}

func TestLoneAltBracketStillReachesTheShell(t *testing.T) {
	h := startSelectShell(t, nil)
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
	next, cmd, handled := h.m.filterMouseLeak(mouseLeakMsg{h.m.mouseIn.n})
	if !handled {
		t.Fatal("timeout not handled")
	}
	h.m = next.(model)
	h.run(cmd)
	if h.m.mouseIn.pend != "" {
		t.Fatalf("alt+[ still pending %q", h.m.mouseIn.pend)
	}
}

func TestEscRightAfterMouseWaitsForTheRestOfAReport(t *testing.T) {
	m := actionModel(t, actionCluster())
	next, _, handled := m.filterMouseLeak(tea.KeyMsg{Type: tea.KeyEscape})
	if handled {
		t.Fatal("esc without mouse activity was held")
	}
	m = next.(model)
	m.mouseIn.esc = false
	n, _ := m.Update(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	m = n.(model)
	if next, _, handled = m.filterMouseLeak(tea.KeyMsg{Type: tea.KeyEscape}); handled {
		t.Fatal("esc after a wheel was held")
	}
	m = next.(model)
	m.mouseIn.esc = false
	n, _ = m.Update(tea.MouseMsg{X: 3, Y: 3, Action: tea.MouseActionMotion})
	m = n.(model)
	next, _, handled = m.filterMouseLeak(tea.KeyMsg{Type: tea.KeyEscape})
	m = next.(model)
	if !handled || m.mouseIn.pend != "\x1b" {
		t.Fatalf("esc after mouse not held: %v %q", handled, m.mouseIn.pend)
	}
	n, _ = m.Update(runes("[<32;204;28M"))
	if mm := n.(model); mm.mouseIn.pend != "" {
		t.Fatalf("report after esc left %q", mm.mouseIn.pend)
	}
	n, _ = m.Update(mouseLeakMsg{m.mouseIn.n})
	if mm := n.(model); mm.mouseIn.pend != "" || mm.mouseIn.pass {
		t.Fatalf("lone esc not replayed: %q", mm.mouseIn.pend)
	}
}
