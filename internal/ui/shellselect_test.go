package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"k2/internal/paneterm"
)

func startSelectShell(t *testing.T, tweak func(*model)) *edHarness {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\nprintf 'HELLO-SEL\\nMARK-ME-NOW\\n'\nread x\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := newEdHarness(t, selectRow(t, actionModel(t, actionCluster()), "db-0"))
	h.m.width, h.m.height = 120, 40
	if tweak != nil {
		tweak(&h.m)
	}
	h.m.refit()
	h.keys("s")
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	h.pump(func() bool { return strings.Contains(h.m.ed.t.Plain(), "HELLO-SEL") }, "output")
	return h
}

func findViewCell(t *testing.T, view, needle string) (x, y int) {
	t.Helper()
	for i, l := range strings.Split(ansi.Strip(view), "\n") {
		if j := strings.Index(l, needle); j >= 0 {
			return ansi.StringWidth(l[:j]), i
		}
	}
	t.Fatalf("%q not on screen:\n%s", needle, ansi.Strip(view))
	return 0, 0
}

func dragCopy(t *testing.T, h *edHarness, x0, y0, x1, y1 int) string {
	t.Helper()
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.m.status = ""
	if h.m.ed != nil {
		h.m.ed.mark = false
	}
	h.send(tea.MouseMsg{X: x0, Y: y0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	return got
}

func TestShellMouseSelectAnchorsAtClick(t *testing.T) {
	for _, tc := range []struct {
		name  string
		tweak func(*model)
		setup func(*edHarness)
	}{
		{name: "single pane"},
		{name: "split right", setup: func(h *edHarness) {
			next, cmd := h.m.split(true)
			h.m = next.(model)
			if cmd != nil {
				h.run(cmd)
			}
			h.m.lastPane()
		}},
		{name: "split down", setup: func(h *edHarness) {
			next, cmd := h.m.split(false)
			h.m = next.(model)
			if cmd != nil {
				h.run(cmd)
			}
			h.m.lastPane()
		}},
		{name: "zoomed", setup: func(h *edHarness) {
			h.m.zoom = true
			h.m.refit()
		}},
		{name: "tab bar", tweak: func(m *model) { m.cfg.UI.Tabbar = "always" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := startSelectShell(t, tc.tweak)
			if tc.setup != nil {
				tc.setup(h)
			}
			x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
			ox, oy, _, _ := h.m.shellOrigin()
			if x != ox || y != oy {
				t.Fatalf("HELLO-SEL at %d,%d, shell origin %d,%d", x, y, ox, oy)
			}
			if got := dragCopy(t, h, x, y, x+8, y); got != "HELLO-SEL" {
				t.Fatalf("drag of HELLO-SEL copied %q", got)
			}
			x, y = findViewCell(t, h.m.View(), "MARK-ME-NOW")
			if got := dragCopy(t, h, x+5, y, x+10, y); got != "ME-NOW" {
				t.Fatalf("drag from mid-word copied %q", got)
			}
		})
	}
}

func startLogShell(t *testing.T) *edHarness {
	t.Helper()
	bin := t.TempDir()
	script := "#!/bin/sh\ni=1\nwhile [ \"$i\" -le 80 ]; do printf 'line-%02d\\n' \"$i\"; i=$((i+1)); done\nread x\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := newEdHarness(t, selectRow(t, actionModel(t, actionCluster()), "db-0"))
	h.m.width, h.m.height = 80, 16
	h.m.refit()
	h.keys("s")
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	h.pump(func() bool { return strings.Contains(h.m.ed.t.Plain(), "line-80") }, "output")
	return h
}

func TestShellDragPastEdgeScrollsSelection(t *testing.T) {
	h := startLogShell(t)
	if strings.Contains(ansi.Strip(h.m.View()), "line-01") {
		t.Fatal("line-01 already visible")
	}
	x, y := findViewCell(t, h.m.View(), "line-80")
	x += 6
	ox, oy, _, _ := h.m.shellOrigin()
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.m.status = ""
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	if !h.m.ed.drag {
		t.Fatal("press did not start a drag")
	}
	anchor := h.m.ed.ay
	for i := 0; i < 60; i++ {
		h.send(tea.MouseMsg{X: ox, Y: oy - 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	}
	if h.m.ed.scroll != 0 {
		t.Fatalf("mouse motion alone scrolled to %d", h.m.ed.scroll)
	}
	h.send(shellDragTickMsg{n: h.m.ed.dragN})
	if h.m.ed.scroll < 1 || h.m.ed.scroll > 3 {
		t.Fatalf("one tick scrolled %d lines", h.m.ed.scroll)
	}
	for i := 0; i < 40; i++ {
		if h.m.ed.scroll >= 70 {
			break
		}
		h.send(shellDragTickMsg{n: h.m.ed.dragN})
	}
	if h.m.ed.ay != anchor {
		t.Fatalf("anchor moved from %d to %d", anchor, h.m.ed.ay)
	}
	if h.m.ed.scroll == 0 {
		t.Fatal("ticks did not keep scrolling")
	}
	h.send(tea.MouseMsg{X: ox, Y: oy - 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if !strings.Contains(got, "line-80") {
		t.Fatalf("missing the start of the drag:\n%s", got)
	}
	if !strings.Contains(got, "line-40") {
		t.Fatalf("did not copy lines that scrolled on:\n%s", got)
	}
}

func TestShellWheelDuringDragScrollsSelection(t *testing.T) {
	h := startLogShell(t)
	x, y := findViewCell(t, h.m.View(), "line-80")
	x += 6
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.m.status = ""
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	for i := 0; i < 15; i++ {
		h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonWheelUp})
	}
	if h.m.ed.scroll == 0 {
		t.Fatal("wheel during drag did not scroll")
	}
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if !strings.Contains(got, "line-80") || !strings.Contains(got, "line-50") {
		t.Fatalf("wheel drag copied:\n%s", got)
	}
}

func drainMsgs(h *edHarness) {
	deadline := time.After(150 * time.Millisecond)
	for {
		select {
		case msg := <-h.msgs:
			h.send(msg)
		case <-deadline:
			return
		}
	}
}

func dragSelect(t *testing.T, h *edHarness, x0, y0, x1, y1 int) {
	t.Helper()
	h.m.status = ""
	h.send(tea.MouseMsg{X: x0, Y: y0, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	h.send(tea.MouseMsg{X: x1, Y: y1, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
}

func TestShellSelectTargets(t *testing.T) {
	for _, tc := range []struct {
		target             string
		wantClip, wantPrim bool
		wantStatus         string
	}{
		{"both", true, true, "copied selection to primary and clipboard"},
		{"primary", false, true, "copied selection to primary"},
		{"clipboard", true, false, "copied selection (test)"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			h := startSelectShell(t, func(m *model) { m.cfg.Mouse.ShellSelect = tc.target })
			var clip, prim []string
			oldC, oldP := clipboardRun, primaryRun
			t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
			clipboardRun = func(mode, text string) (string, error) { clip = append(clip, text); return "test", nil }
			primaryRun = func(mode, text string) (string, error) { prim = append(prim, text); return "test", nil }
			x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
			dragSelect(t, h, x, y, x+8, y)
			h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
			if tc.wantClip != (len(clip) == 1 && clip[0] == "HELLO-SEL") || (!tc.wantClip && len(clip) != 0) {
				t.Fatalf("clipboard calls %q", clip)
			}
			if tc.wantPrim != (len(prim) == 1 && prim[0] == "HELLO-SEL") || (!tc.wantPrim && len(prim) != 0) {
				t.Fatalf("primary calls %q", prim)
			}
			if !strings.HasPrefix(h.m.status, tc.wantStatus) {
				t.Fatalf("status %q", h.m.status)
			}
		})
	}
}

func TestShellSelectOffDoesNotCopy(t *testing.T) {
	h := startSelectShell(t, func(m *model) { m.cfg.Mouse.ShellSelect = "off" })
	calls := 0
	oldC, oldP := clipboardRun, primaryRun
	t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
	clipboardRun = func(string, string) (string, error) { calls++; return "test", nil }
	primaryRun = func(string, string) (string, error) { calls++; return "test", nil }
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	dragSelect(t, h, x, y, x+8, y)
	drainMsgs(h)
	if calls != 0 || h.m.ed.drag || h.m.ed.mark || strings.HasPrefix(h.m.status, "copied") {
		t.Fatalf("off still copied: calls %d drag %v mark %v status %q", calls, h.m.ed.drag, h.m.ed.mark, h.m.status)
	}
}

func TestShellSelectClickWithoutDragDoesNotCopy(t *testing.T) {
	h := startSelectShell(t, nil)
	calls := 0
	oldC, oldP := clipboardRun, primaryRun
	t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
	clipboardRun = func(string, string) (string, error) { calls++; return "test", nil }
	primaryRun = func(string, string) (string, error) { calls++; return "test", nil }
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	h.send(tea.MouseMsg{X: x + 2, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x + 2, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	drainMsgs(h)
	if calls != 0 || h.m.ed.drag || h.m.ed.mark {
		t.Fatalf("click copied: calls %d drag %v mark %v", calls, h.m.ed.drag, h.m.ed.mark)
	}
}

func TestShellSelectMiddleClickStillPastesPrimary(t *testing.T) {
	h := startSelectShell(t, nil)
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	var sel string
	readClipboard = func(mode, s string) (string, string, error) { sel = s; return "x", "wl-paste", nil }
	ox, oy, _, _ := h.m.termOrigin()
	_, cmd := h.m.handleMouse(tea.MouseMsg{X: ox + 1, Y: oy + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonMiddle})
	if cmd == nil {
		t.Fatal("middle-click did not paste")
	}
	_ = cmd()
	if sel != "primary" {
		t.Fatalf("pasted from %q", sel)
	}
}

func TestShellSelectLeavesMouseAppsAlone(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; printf '\\033[?1000h\\033[?1002h\\033[?1006h'; echo >" + ready + "; dd bs=1 count=18 2>/dev/null >" + out
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	next, cmd := h.m.runEditor("shell", "shell pod", "pod", "", func() *exec.Cmd { return exec.Command("sh", "-c", script) }, nil)
	h.m = next.(model)
	h.run(cmd)
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	h.pump(func() bool {
		_, err := os.Stat(ready)
		return err == nil && h.m.ed.t.MouseOn()
	}, "mouse mode")
	calls := 0
	oldC, oldP := clipboardRun, primaryRun
	t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
	clipboardRun = func(string, string) (string, error) { calls++; return "test", nil }
	primaryRun = func(string, string) (string, error) { calls++; return "test", nil }
	ox, oy, _, _ := h.m.termOrigin()
	h.send(tea.MouseMsg{X: ox + 1, Y: oy + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: ox + 6, Y: oy + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "program to read the mouse")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "\x1b[<0;2;2M\x1b[<0;7;2m" {
		t.Fatalf("forwarded %q", got)
	}
	if calls != 0 {
		t.Fatalf("selection ran under a mouse app: calls %d", calls)
	}
}

func startScriptShell(t *testing.T, tweak func(*model), script string) *edHarness {
	t.Helper()
	m := newTestModel(t, testEnv(t), nil)
	if tweak != nil {
		tweak(&m)
	}
	h := newEdHarness(t, m)
	next, cmd := h.m.runEditor("shell", "shell pod", "pod", "", func() *exec.Cmd { return exec.Command("sh", "-c", script) }, nil)
	h.m = next.(model)
	h.run(cmd)
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	return h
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
	t.Fatalf("%s never appeared", path)
}

func stubClipboardRead(t *testing.T, text string) *[]string {
	t.Helper()
	var sels []string
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	readClipboard = func(mode, sel string) (string, string, error) {
		sels = append(sels, sel)
		return text, "wl-paste", nil
	}
	return &sels
}

func TestCtrlVPastesClipboardIntoShell(t *testing.T) {
	for _, tc := range []struct {
		name, prelude, want string
		count               int
	}{
		{"plain", "", "line one\nline two", 17},
		{"bracketed", `printf '\033[?2004h';`, "\x1b[200~line one\nline two\x1b[201~", 17 + 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
			script := "stty raw -echo; " + tc.prelude + " echo >" + ready + "; dd bs=1 count=" + strconv.Itoa(tc.count) + " 2>/dev/null >" + out
			h := startScriptShell(t, nil, script)
			waitFile(t, ready)
			sels := stubClipboardRead(t, "line one\nline two")
			h.send(key(t, "ctrl+v"))
			h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "shell to read the paste")
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("shell got %q, want %q", got, tc.want)
			}
			if len(*sels) != 1 || (*sels)[0] != "clipboard" {
				t.Fatalf("read selections %q", *sels)
			}
		})
	}
}

func TestCtrlVReachesShellWhenPasteKeyIsOff(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; echo >" + ready + "; dd bs=1 count=1 2>/dev/null >" + out
	h := startScriptShell(t, func(m *model) { m.cfg.Keys.ShellPaste = nil }, script)
	waitFile(t, ready)
	sels := stubClipboardRead(t, "nope")
	h.send(key(t, "ctrl+v"))
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "shell to read ctrl+v")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "\x16" || len(*sels) != 0 {
		t.Fatalf("shell got %q, clipboard reads %q", got, *sels)
	}
}

func TestShellPasteKeyIsConfigurable(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; echo >" + ready + "; dd bs=1 count=2 2>/dev/null >" + out
	h := startScriptShell(t, func(m *model) { m.cfg.Keys.ShellPaste = []string{"alt+p"} }, script)
	waitFile(t, ready)
	stubClipboardRead(t, "hi")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'p'}, Alt: true})
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "shell to read the paste")
	got, _ := os.ReadFile(out)
	if string(got) != "hi" {
		t.Fatalf("shell got %q", got)
	}
}

func TestCtrlVInFullScreenAppIsLeftAlone(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; printf '\\033[?1049h'; echo >" + ready + "; dd bs=1 count=1 2>/dev/null >" + out
	h := startScriptShell(t, nil, script)
	waitFile(t, ready)
	h.pump(func() bool { return h.m.ed.t.AltScreen() }, "alt screen")
	sels := stubClipboardRead(t, "nope")
	h.send(key(t, "ctrl+v"))
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "program to read ctrl+v")
	got, _ := os.ReadFile(out)
	if string(got) != "\x16" || len(*sels) != 0 {
		t.Fatalf("program got %q, clipboard reads %q", got, *sels)
	}
}

func TestShellSelectDefaultsToClipboard(t *testing.T) {
	h := startSelectShell(t, nil)
	var clip, prim []string
	oldC, oldP := clipboardRun, primaryRun
	t.Cleanup(func() { clipboardRun, primaryRun = oldC, oldP })
	clipboardRun = func(mode, text string) (string, error) { clip = append(clip, text); return "test", nil }
	primaryRun = func(mode, text string) (string, error) { prim = append(prim, text); return "test", nil }
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	dragSelect(t, h, x, y, x+8, y)
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if len(clip) != 1 || clip[0] != "HELLO-SEL" || len(prim) != 0 {
		t.Fatalf("clipboard %q primary %q", clip, prim)
	}
}

func TestShellSelectionUsesThemeSelectionColor(t *testing.T) {
	trueColor(t)
	h := startSelectShell(t, nil)
	x, y := findViewCell(t, h.m.View(), "HELLO-SEL")
	h.send(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: x + 4, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	view := h.m.View()
	_, selBg := th.SelectionColors()
	bg := strings.TrimSuffix(strings.TrimPrefix(sgrBg(selBg), "\x1b["), "m")
	if !strings.Contains(colorBefore(view, "HELLO"), bg) {
		t.Fatalf("shell selection missing theme bg %q: color %q", bg, colorBefore(view, "HELLO"))
	}
}

func TestShellDragBelowPaneDoesNotJump(t *testing.T) {
	h := startLogShell(t)
	ox, oy, _, ph := h.m.shellOrigin()
	h.send(tea.MouseMsg{X: ox, Y: oy, Button: tea.MouseButtonWheelUp})
	h.send(tea.MouseMsg{X: ox, Y: oy, Button: tea.MouseButtonWheelUp})
	h.send(tea.MouseMsg{X: ox, Y: oy, Button: tea.MouseButtonWheelUp})
	if h.m.ed.scroll == 0 {
		t.Fatal("wheel did not scroll back")
	}
	start := h.m.ed.scroll
	h.send(tea.MouseMsg{X: ox + 2, Y: oy + 1, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	anchor := h.m.ed.ay
	for i := 0; i < 80; i++ {
		h.send(tea.MouseMsg{X: ox + 2, Y: oy + ph + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
	}
	if h.m.ed.scroll != start {
		t.Fatalf("motion below the pane moved the view from %d to %d", start, h.m.ed.scroll)
	}
	if !h.m.ed.drag || !h.m.ed.mark || h.m.ed.ay != anchor {
		t.Fatalf("drag lost: drag %v mark %v anchor %d->%d", h.m.ed.drag, h.m.ed.mark, anchor, h.m.ed.ay)
	}
	if want := h.m.ed.t.DocRow(h.m.ed.scroll, ph-1); h.m.ed.by != want {
		t.Fatalf("end row %d, want last visible row %d", h.m.ed.by, want)
	}
	before := h.m.ed.scroll
	h.send(shellDragTickMsg{n: h.m.ed.dragN})
	if d := before - h.m.ed.scroll; d < 1 || d > 3 {
		t.Fatalf("one tick moved %d lines", d)
	}
	if !h.m.ed.mark || !h.m.ed.drag {
		t.Fatal("highlight dropped while auto-scrolling")
	}
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.send(tea.MouseMsg{X: ox + 2, Y: oy + ph + 3, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if n := strings.Count(got, "\n") + 1; n > ph+4 {
		t.Fatalf("copied %d lines after a drag of about %d rows:\n%s", n, ph, got)
	}
}

func TestTableDragBelowPaneDoesNotScrollOnMotion(t *testing.T) {
	f := describeCluster()
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, c := m.openPods()
	m = settle(t, n.(model), c)
	m = resize(t, m, 140, 40)
	x, y := findViewCell(t, m.View(), "web-1")
	next, _ := m.Update(tea.MouseMsg{X: x, Y: y, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	m = next.(model)
	idx := m.listPageStart() + m.content.Index()
	for i := 0; i < 80; i++ {
		next, _ = m.Update(tea.MouseMsg{X: x, Y: m.height + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion})
		m = next.(model)
	}
	if got := m.listPageStart() + m.content.Index(); got != idx {
		t.Fatalf("motion alone moved the cursor from %d to %d", idx, got)
	}
	if !m.sel.drag {
		t.Fatal("drag lost")
	}
}

func TestTypingNeverLeavesTheShell(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	h := startScriptShell(t, nil, "stty raw -echo; echo >"+ready+"; cat >"+out)
	waitFile(t, ready)
	stage := h.m.stage
	var want strings.Builder
	for r := ' '; r <= '~'; r++ {
		kt := tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}}
		if r == ' ' {
			kt = tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}}
		}
		h.send(kt)
		want.WriteRune(r)
	}
	for ty := tea.KeyCtrlB; ty <= tea.KeyCtrlZ; ty++ {
		if ty == tea.KeyCtrlQ || ty == tea.KeyCtrlV {
			continue
		}
		h.send(tea.KeyMsg{Type: ty})
		want.WriteByte(byte(ty))
	}
	h.send(tea.KeyMsg{Type: tea.KeyEsc})
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	want.WriteString("\x1bq")
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}, Alt: true})
	want.WriteString("\x1bx")
	deadline := time.Now().Add(3 * time.Second)
	var got []byte
	for time.Now().Before(deadline) {
		got, _ = os.ReadFile(out)
		if len(got) >= want.Len() {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if string(got) != want.String() {
		t.Fatalf("shell received %q\nwant %q", got, want.String())
	}
	if !h.m.ed.live() || h.m.zoom || h.m.quitting || h.m.stage != stage {
		t.Fatalf("typing changed the screen: live %v zoom %v quit %v stage %s", h.m.ed.live(), h.m.zoom, h.m.quitting, h.m.stage)
	}
}

func TestBareZoomKeyCanComeBack(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	h := startScriptShell(t, func(m *model) { m.cfg.UI.ShellBareZoom = true }, "stty raw -echo; echo >"+ready+"; cat >/dev/null")
	waitFile(t, ready)
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Z'}})
	if !h.m.zoom {
		t.Fatal("ui.shell_bare_zoom did not bring back Z")
	}
}

func TestPrefixZoomWorksInShell(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	h := startScriptShell(t, nil, "stty raw -echo; echo >"+ready+"; cat >/dev/null")
	waitFile(t, ready)
	h.send(key(t, "ctrl+a"))
	h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'Z'}})
	if !h.m.zoom || !h.m.ed.live() {
		t.Fatalf("ctrl+a Z did not zoom: zoom %v live %v", h.m.zoom, h.m.ed.live())
	}
}

func TestShellLegendNamesTheLeaveKey(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	h := startScriptShell(t, nil, "stty raw -echo; echo >"+ready+"; cat >/dev/null")
	waitFile(t, ready)
	legend := ansi.Strip(h.m.legend())
	if !strings.Contains(legend, "^q leave") || !strings.Contains(legend, "^a Z full") {
		t.Fatalf("legend %q", legend)
	}
	if !strings.Contains(h.m.status, "leaves") && !strings.Contains(h.m.status, "closes") {
		t.Fatalf("status %q", h.m.status)
	}
}

func TestShellExitCodeIsShown(t *testing.T) {
	if s, alert := shellLeaveStatus(paneterm.ExitMsg{Code: 137}); s != "shell closed (exit 137)" || alert {
		t.Fatalf("%q %v", s, alert)
	}
	if s, alert := shellLeaveStatus(paneterm.ExitMsg{}); s != "shell closed" || alert {
		t.Fatalf("%q %v", s, alert)
	}
}
