package paneterm

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func waitExit(t *testing.T, term *Term) ExitMsg {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		ch := make(chan tea.Msg, 1)
		go func() { ch <- term.Next()() }()
		select {
		case msg := <-ch:
			if e, ok := msg.(ExitMsg); ok {
				return e
			}
		case <-deadline:
			t.Fatal("no exit")
		}
	}
}

func TestExitCodeAndLastScreen(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `printf 'error: bad yaml\r\n'; exit 3`), 40, 5)
	if err != nil {
		t.Fatal(err)
	}
	e := waitExit(t, term)
	if e.T != term || e.Code != 3 || e.Err != nil || !term.Exited() {
		t.Fatalf("exit %+v", e)
	}
	if !strings.Contains(term.Plain(), "error: bad yaml") {
		t.Fatalf("screen %q", term.Plain())
	}
	if lines := strings.Split(term.View(false), "\n"); len(lines) != 5 {
		t.Fatalf("view has %d lines", len(lines))
	}
}

func TestResizeReachesChild(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `read x; stty size; sleep 0.2`), 30, 6)
	if err != nil {
		t.Fatal(err)
	}
	term.Resize(50, 9)
	if w, h := term.Size(); w != 50 || h != 9 {
		t.Fatalf("size %dx%d", w, h)
	}
	term.Key(tea.KeyMsg{Type: tea.KeyEnter})
	waitExit(t, term)
	if !strings.Contains(term.Plain(), "9 50") {
		t.Fatalf("screen %q", term.Plain())
	}
}

func TestScrollbackMovesTheView(t *testing.T) {
	var script strings.Builder
	script.WriteString("i=1; while [ $i -le 40 ]; do printf 'line-%02d\\n' $i; i=$((i+1)); done\n")
	term, err := Start("p1", exec.Command("sh", "-c", script.String()), 20, 6)
	if err != nil {
		t.Fatal(err)
	}
	waitExit(t, term)
	live := term.View(false)
	if !strings.Contains(live, "line-40") || strings.Contains(live, "line-01") {
		t.Fatalf("live screen:\n%s", live)
	}
	if term.ScrollbackLen() < 10 {
		t.Fatalf("scrollback %d", term.ScrollbackLen())
	}
	older := term.ViewOffset(false, term.ScrollbackLen())
	if !strings.Contains(older, "line-01") {
		t.Fatalf("top of scrollback:\n%s", older)
	}
	if older == live {
		t.Fatal("scroll did not change the view")
	}
}

func TestKill(t *testing.T) {
	term, err := Start("p1", exec.Command("sleep", "30"), 20, 3)
	if err != nil {
		t.Fatal(err)
	}
	term.Kill()
	waitExit(t, term)
}

func TestCtrlBAndCtrlFPassThrough(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `stty raw -echo; v=$(dd bs=1 count=2 2>/dev/null | od -An -tx1); printf 'got%s\r\n' "$v"; sleep 1`), 40, 5)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if !term.Key(tea.KeyMsg{Type: tea.KeyCtrlB}) || !term.Key(tea.KeyMsg{Type: tea.KeyCtrlF}) {
		t.Fatal("keys not encoded")
	}
	go func() {
		for !term.Exited() {
			term.Next()()
		}
	}()
	deadline := time.Now().Add(3 * time.Second)
	for !strings.Contains(term.Plain(), "got 02 06") && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if !strings.Contains(term.Plain(), "got 02 06") {
		t.Fatalf("screen %q", term.Plain())
	}
}

func waitMouse(t *testing.T, term *Term, on bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if term.MouseOn() == on {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("MouseOn=%v, want %v", term.MouseOn(), on)
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("no file %s", path)
}

func startMouseChild(t *testing.T, modes string) (term *Term, out string) {
	t.Helper()
	dir := t.TempDir()
	out, ready, sh := filepath.Join(dir, "in"), filepath.Join(dir, "ready"), filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\nstty raw -echo\nprintf '" + modes + "'\necho >'" + ready + `'
python3 -c 'import sys; p=sys.argv[1]; b=b""
while not b.endswith(b"#"):
    c=sys.stdin.buffer.read(1)
    if not c:
        break
    b+=c
open(p,"wb").write(b)' '` + out + "'\n"
	if err := os.WriteFile(sh, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	term, err = Start("p1", exec.Command("sh", sh), 40, 16)
	if err != nil {
		t.Fatal(err)
	}
	waitMouse(t, term, true)
	waitFile(t, ready)
	time.Sleep(20 * time.Millisecond)
	return term, out
}

func TestMouseSGRForward(t *testing.T) {
	term, out := startMouseChild(t, "\033[?1000h\033[?1002h\033[?1006h")
	if !term.SendMouse(4, 7, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) {
		t.Fatal("press not sent")
	}
	if !term.SendMouse(6, 8, tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}) {
		t.Fatal("drag not sent")
	}
	if !term.SendMouse(9, 11, tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft}) {
		t.Fatal("release not sent")
	}
	if !term.SendMouse(2, 2, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp}) {
		t.Fatal("wheel not sent")
	}
	term.Text("#")
	waitExit(t, term)
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "\x1b[<0;5;8M\x1b[<32;7;9M\x1b[<0;10;12m\x1b[<64;3;3M#"
	if string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMouseX10Forward(t *testing.T) {
	term, out := startMouseChild(t, "\033[?1000h")
	if !term.SendMouse(4, 7, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) {
		t.Fatal("press not sent")
	}
	if term.SendMouse(6, 8, tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}) {
		t.Fatal("motion forwarded in 1000 mode")
	}
	term.Text("#")
	waitExit(t, term)
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "\x1b[M" + string([]byte{32, 4 + 33, 7 + 33}) + "#"
	if string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestMouseOffNoSend(t *testing.T) {
	term, err := Start("p1", exec.Command("sleep", "2"), 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	defer term.Kill()
	if term.MouseOn() {
		t.Fatal("mouse on before any mode")
	}
	if term.SendMouse(1, 1, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) {
		t.Fatal("sent while mouse off")
	}
}

func TestMouseModeDisable(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `printf '\033[?1000h\033[?1002h\033[?1006h'; sleep 0.2; printf '\033[?1000l\033[?1002l\033[?1006l'; sleep 0.4`), 20, 5)
	if err != nil {
		t.Fatal(err)
	}
	waitMouse(t, term, true)
	waitMouse(t, term, false)
	waitExit(t, term)
	if term.SendMouse(1, 1, tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}) {
		t.Fatal("sent after modes off")
	}
}

func startInputChild(t *testing.T, seq string) (term *Term, out string) {
	t.Helper()
	dir := t.TempDir()
	out, ready, sh := filepath.Join(dir, "in"), filepath.Join(dir, "ready"), filepath.Join(dir, "run.sh")
	body := "#!/bin/sh\nstty raw -echo\nprintf '" + seq + "'\necho >'" + ready + `'
python3 -c 'import sys; p=sys.argv[1]; b=b""
while not b.endswith(b"#"):
    c=sys.stdin.buffer.read(1)
    if not c:
        break
    b+=c
open(p,"wb").write(b)' '` + out + "'\n"
	if err := os.WriteFile(sh, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	var err error
	term, err = Start("p1", exec.Command("sh", sh), 40, 16)
	if err != nil {
		t.Fatal(err)
	}
	waitFile(t, ready)
	time.Sleep(20 * time.Millisecond)
	return term, out
}

func TestPasteBracketed(t *testing.T) {
	term, out := startInputChild(t, "\\033[?2004h")
	if !term.Paste("hello\nthere") {
		t.Fatal("paste not sent")
	}
	term.Text("#")
	waitExit(t, term)
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	want := "\x1b[200~hello\nthere\x1b[201~#"
	if string(got) != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestPastePlain(t *testing.T) {
	term, out := startInputChild(t, "")
	if !term.Paste("abc") {
		t.Fatal("paste not sent")
	}
	term.Text("#")
	waitExit(t, term)
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "abc#" {
		t.Fatalf("got %q", got)
	}
}

func TestSelectedTrimsAndSpansLines(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `printf 'alpha   \r\nbeta gamma\r\n\r\ndelta'; sleep 0.3`), 20, 6)
	if err != nil {
		t.Fatal(err)
	}
	waitExit(t, term)
	cases := []struct {
		x0, y0, x1, y1 int
		want           string
	}{
		{0, 0, 4, 0, "alpha"},
		{2, 0, 19, 0, "pha"},
		{0, 0, 3, 1, "alpha\nbeta"},
		{5, 1, 5, 3, "gamma\n\ndelta"},
		{4, 3, 0, 0, "alpha\nbeta gamma\n\ndelta"},
		{0, 2, 19, 2, ""},
	}
	for _, c := range cases {
		if got := term.Selected(c.x0, c.y0, c.x1, c.y1); got != c.want {
			t.Errorf("Selected(%d,%d,%d,%d) = %q, want %q", c.x0, c.y0, c.x1, c.y1, got, c.want)
		}
	}
}

func TestSelectedKeepsWrappedLongLine(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `printf '0123456789ABCDEFGHIJKLMNO\r\n'; sleep 0.3`), 10, 6)
	if err != nil {
		t.Fatal(err)
	}
	waitExit(t, term)
	if got := term.Selected(0, 0, 4, 2); got != "0123456789\nABCDEFGHIJ\nKLMNO" {
		t.Fatalf("wrapped selection %q", got)
	}
}

func TestOnlyOneNextWaits(t *testing.T) {
	term, err := Start("p1", exec.Command("sh", "-c", `sleep 0.6; printf x; sleep 0.3`), 20, 3)
	if err != nil {
		t.Fatal(err)
	}
	first := make(chan tea.Msg, 1)
	go func() { first <- term.Next()() }()
	time.Sleep(100 * time.Millisecond)
	if msg := term.Next()(); msg != nil {
		t.Fatalf("a second waiter got %T", msg)
	}
	select {
	case msg := <-first:
		if _, ok := msg.(OutputMsg); !ok {
			t.Fatalf("first waiter got %T", msg)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("first waiter never returned")
	}
	if msg := term.Next()(); msg == nil {
		t.Fatal("no waiter after the first returned")
	}
}
