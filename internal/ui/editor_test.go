package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"k2/internal/shell"
)

type edHarness struct {
	t    *testing.T
	m    model
	msgs chan tea.Msg
}

func newEdHarness(t *testing.T, m model) *edHarness {
	return &edHarness{t: t, m: m, msgs: make(chan tea.Msg, 256)}
}

func (h *edHarness) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}
	go func() {
		switch msg := cmd().(type) {
		case nil, spinner.TickMsg, toastExpiredMsg, tickMsg, twinkleMsg, marqueeMsg:
		case tea.BatchMsg:
			for _, c := range msg {
				h.run(c)
			}
		default:
			h.msgs <- msg
		}
	}()
}

func (h *edHarness) send(msg tea.Msg) {
	next, cmd := h.m.Update(msg)
	h.m = next.(model)
	h.run(cmd)
}

func (h *edHarness) keys(ks ...string) {
	for _, k := range ks {
		h.send(key(h.t, k))
	}
}

func (h *edHarness) typeText(s string) {
	for _, r := range s {
		h.send(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
}

func (h *edHarness) pump(cond func() bool, what string) {
	h.t.Helper()
	deadline := time.After(8 * time.Second)
	for !cond() {
		select {
		case msg := <-h.msgs:
			h.send(msg)
		case <-deadline:
			h.t.Fatalf("timeout waiting for %s; view:\n%s", what, ansi.Strip(h.m.View()))
		}
	}
}

func (h *edHarness) screen() string {
	if h.m.ed == nil || h.m.ed.t == nil {
		return ""
	}
	return h.m.ed.t.Plain()
}

func TestShellScrollback(t *testing.T) {
	bin := t.TempDir()
	script := "#!/bin/sh\ni=1\nwhile [ \"$i\" -le 80 ]; do printf 'line-%02d\\n' \"$i\"; i=$((i+1)); done\nread x\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h := newEdHarness(t, selectRow(t, actionModel(t, actionCluster()), "db-0"))
	h.m.width, h.m.height = 80, 16
	h.keys("s")
	if !h.m.ed.live() {
		t.Fatalf("no shell: %s", h.m.status)
	}
	h.pump(func() bool { return strings.Contains(h.m.ed.t.Plain(), "line-80") }, "output")
	live := ansi.Strip(h.m.View())
	if strings.Contains(live, "line-01") {
		t.Fatalf("first line still visible:\n%s", live)
	}
	h.keys("pgup")
	if h.m.ed.scroll == 0 {
		t.Fatal("pgup stayed on the live screen")
	}
	scrolled := ansi.Strip(h.m.View())
	if scrolled == live || !strings.Contains(scrolled, "line-") {
		t.Fatalf("scrollback view:\n%s", scrolled)
	}
	before := h.m.ed.scroll
	h.send(tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if h.m.ed.scroll >= before {
		t.Fatalf("wheel %d -> %d", before, h.m.ed.scroll)
	}
	h.keys("esc")
	if h.m.ed.scroll != 0 || !strings.Contains(ansi.Strip(h.m.View()), "line-80") {
		t.Fatalf("esc did not return: scroll %d\n%s", h.m.ed.scroll, ansi.Strip(h.m.View()))
	}
	h.keys("ctrl+a", "Z")
	full := ansi.Strip(h.m.View())
	if strings.Contains(full, "╭") || strings.Contains(full, "│") {
		t.Fatalf("fullscreen shell still has a frame:\n%s", full)
	}
	row := -1
	for i, l := range strings.Split(full, "\n") {
		if strings.Contains(l, "line-80") {
			row = i
			break
		}
	}
	if row < 0 {
		t.Fatalf("line-80 not on screen:\n%s", full)
	}
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	h.send(tea.MouseMsg{X: 0, Y: row, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	h.send(tea.MouseMsg{X: 6, Y: row, Button: tea.MouseButtonLeft, Action: tea.MouseActionRelease})
	h.pump(func() bool { return strings.HasPrefix(h.m.status, "copied") }, "copy")
	if got != "line-80" {
		t.Fatalf("drag copied %q", got)
	}
	h.keys("ctrl+a", "y")
	if h.m.copy == nil || !strings.Contains(h.m.View(), "COPY") {
		t.Fatalf("copy mode:\n%s", ansi.Strip(h.m.View()))
	}
	if !strings.Contains(strings.Join(h.m.shellYank, "\n"), "line-01") {
		t.Fatal("yank buffer lost the start of the output")
	}
}

func needVim(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("vim"); err != nil {
		t.Skip("vim not installed")
	}
}

func startCat(t *testing.T, h *edHarness) {
	t.Helper()
	next, cmd := h.m.runEditor("vim", "vim notes", "notes", "", func() *exec.Cmd { return exec.Command("cat") }, nil)
	h.m = next.(model)
	h.run(cmd)
	if !h.m.ed.live() {
		t.Fatalf("no editor: %s", h.m.status)
	}
}

func TestInlineVimFromViewer(t *testing.T) {
	needVim(t)
	m := newTestModel(t, testEnv(t), nil)
	m.stage, m.subject, m.logText = "view", "notes", "hello from k2\nsecond line\n"
	h := newEdHarness(t, m)
	h.keys("v")
	h.pump(func() bool { return strings.Contains(h.screen(), "hello from k2") }, "vim to show the text")
	w, ht := h.m.ed.t.Size()
	if ew, eh := h.m.editorSize(h.m.logID); w != ew || ht != eh {
		t.Fatalf("editor %dx%d, pane text area %dx%d", w, ht, ew, eh)
	}
	path := h.m.ed.cleanup
	view := ansi.Strip(h.m.View())
	if ew, eh := h.m.editorSize(h.m.logID); ew != h.m.width || eh != h.m.height {
		t.Fatalf("alone vim size %dx%d, terminal %dx%d", ew, eh, h.m.width, h.m.height)
	}
	if strings.Contains(view, "╭") || strings.Contains(view, "ctrl+a k2") {
		t.Fatalf("alone vim should have no frames:\n%s", view)
	}

	time.Sleep(50 * time.Millisecond)
	h.typeText(":q")
	h.keys("enter")
	h.pump(func() bool { return h.m.ed == nil }, "vim to exit")
	if h.m.stage != "view" {
		t.Fatalf("stage %q", h.m.stage)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("temp file %s left behind", path)
	}
}

func TestKubectlEditInlineKeepsError(t *testing.T) {
	needVim(t)
	f := podCluster()
	base := f.Handler
	f.Handler = func(r shell.Request) shell.Result {
		if len(r.Args) >= 5 && r.Args[0] == "get" && r.Args[3] == "-o" && r.Args[4] == "yaml" {
			return shell.OK(editPodYAML)
		}
		if len(r.Args) > 0 && r.Args[0] == "replace" {
			return shell.Fail(1, "edit args: "+r.Line()+"\nerror: pods \"web-1\" is invalid")
		}
		return base(r)
	}
	m := podsModel(t, f)
	h := newEdHarness(t, m)
	h.keys("e")
	h.pump(func() bool { return strings.Contains(h.screen(), "kind: Pod") }, "vim on cluster yaml")
	time.Sleep(50 * time.Millisecond)
	h.typeText(":%s/app: web/app: shop/")
	h.keys("enter")
	h.typeText(":wq")
	h.keys("enter")
	h.pump(func() bool { return h.m.ed != nil && h.m.ed.done }, "replace to fail")
	view := ansi.Strip(h.m.View())
	for _, want := range []string{`error: pods "web-1" is invalid`, "replace -f", "--kubeconfig /kc", "exit 1 · q closes", "edit pod/web-1 · exit 1"} {
		if !strings.Contains(view, want) {
			t.Errorf("view lacks %q:\n%s", want, view)
		}
	}
	h.keys("j")
	if h.m.ed == nil {
		t.Fatal("j closed the error screen")
	}
	h.keys("esc")
	if h.m.ed != nil || h.m.stage != "workpods" {
		t.Fatalf("ed %v stage %q", h.m.ed, h.m.stage)
	}
}

func TestEditorKeyRouting(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	h.keys("ctrl+a", "v")
	startCat(t, h)
	h.typeText("qjF:O")
	h.pump(func() bool { return strings.Contains(h.screen(), "qjF:O") }, "cat to echo")
	if h.m.stage != "nav" || h.m.zoom || h.m.cmdOn || h.m.tabPos(h.m.logID) != 1 {
		t.Fatalf("keys leaked to k2: stage %q zoom %v cmd %v", h.m.stage, h.m.zoom, h.m.cmdOn)
	}

	w0, _ := h.m.ed.t.Size()
	h.keys("ctrl+a", "z")
	if w1, _ := h.m.ed.t.Size(); !h.m.zoom || w1 <= w0 {
		t.Fatalf("zoom %v width %d → %d", h.m.zoom, w0, w1)
	}
	h.keys("ctrl+a", "z")

	h.keys("ctrl+a", "j")
	if !strings.HasPrefix(h.m.status, "ctrl+a j: not a pane or tab key") {
		t.Fatalf("status %q", h.m.status)
	}

	h.keys("ctrl+left")
	if h.m.tabPos(h.m.logID) != 0 || h.m.ed != nil || !h.m.panes[1].ed.live() {
		t.Fatal("ctrl+left did not leave the editor pane")
	}
	if v := ansi.Strip(h.m.View()); !strings.Contains(v, "qjF:O") {
		t.Fatalf("unfocused editor not drawn:\n%s", v)
	}
	h.keys("ctrl+right")

	h.keys("ctrl+\\", "ctrl+\\")
	h.pump(func() bool { return h.m.ed == nil }, "cat to get ctrl+\\")
}

func TestEditorCloseAndQuitKill(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	h.keys("ctrl+a", "v")
	startCat(t, h)
	term := h.m.ed.t
	h.keys("ctrl+a", "x")
	if h.m.dlg == nil || !h.m.dlg.danger || !strings.Contains(strings.Join(h.m.dlg.details, "\n"), h.m.ed.tool()+" runs in this pane and is killed") {
		t.Fatalf("no close popup naming %s: %+v", h.m.ed.tool(), h.m.dlg)
	}
	h.keys("y")
	if len(h.m.panes) != 1 {
		t.Fatalf("panes %d", len(h.m.panes))
	}
	waitExited(t, term)

	startCat(t, h)
	term = h.m.ed.t
	h.keys("ctrl+a", "t")
	h.keys("ctrl+a", "[")
	if h.m.tab != 0 || !h.m.ed.live() {
		t.Fatal("editor lost on tab switch")
	}
	h.keys("ctrl+a", "Q")
	if !h.m.quitting {
		t.Fatal("prefix Q did not quit")
	}
	waitExited(t, term)
}

func TestCloseTabWithEditorAsks(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	h.keys("ctrl+a", "t")
	startCat(t, h)
	term := h.m.ed.t
	h.keys("ctrl+a", "w")
	if h.m.dlg == nil || !h.m.dlg.danger || !strings.Contains(strings.Join(h.m.dlg.details, "\n"), "vim or a shell runs in 1 pane and is killed") {
		t.Fatalf("no close popup naming the editor: %+v", h.m.dlg)
	}
	h.keys("y")
	if len(h.m.tabs) != 1 {
		t.Fatalf("tabs %d", len(h.m.tabs))
	}
	waitExited(t, term)
}

func waitExited(t *testing.T, term interface{ Exited() bool }) {
	t.Helper()
	for i := 0; i < 100 && !term.Exited(); i++ {
		time.Sleep(30 * time.Millisecond)
	}
	if !term.Exited() {
		t.Fatal("editor still running")
	}
}

func TestEditorFallbacks(t *testing.T) {
	cfg := testEnv(t)
	cfg.UI.EditorInline = false
	m := newTestModel(t, cfg, nil)
	next, cmd := m.runEditor("vim", "vim x", "x", "", func() *exec.Cmd { return exec.Command("cat") }, func(error) tea.Msg { return vimDoneMsg{} })
	if next.(model).ed != nil || cmd == nil {
		t.Fatal("editor_inline false must use ExecProcess")
	}
	m = newTestModel(t, testEnv(t), nil)
	next, cmd = m.runEditor("vim", "vim x", "x", "", func() *exec.Cmd { return exec.Command("/nonexistent/vim") }, func(error) tea.Msg { return vimDoneMsg{} })
	if got := next.(model); got.ed != nil || cmd == nil || !strings.HasPrefix(got.status, "inline editor unavailable") {
		t.Fatalf("ed %v status %q", got.ed, got.status)
	}
}

func TestEditorPrefixRemapped(t *testing.T) {
	for _, p := range []string{"ctrl+g", "ctrl+k", "ctrl+\\"} {
		cfg := testEnv(t)
		cfg.Keys.Prefix = []string{p}
		m := newTestModel(t, cfg, &shell.Fake{Handler: func(shell.Request) shell.Result { return shell.Fail(1, "") }})
		h := newEdHarness(t, m)
		startCat(t, h)
		h.keys("ctrl+a")
		if h.m.prefixOn {
			t.Fatalf("%s: ctrl+a started a prefix", p)
		}
		h.keys(p, "z")
		if !h.m.zoom {
			t.Fatalf("%s: zoom %v", p, h.m.zoom)
		}
		if !h.m.editorBare() || strings.Contains(ansi.Strip(h.m.View()), "╭") {
			t.Fatalf("%s: zoomed vim should be frameless:\n%s", p, ansi.Strip(h.m.View()))
		}
		h.keys(p, "z", p, "v")
		if len(h.m.tabIDs()) != 2 {
			t.Fatalf("%s v did not split", p)
		}
		if !strings.Contains(ansi.Strip(h.m.View()), h.m.ed.tool()+" · "+p+" k2") {
			t.Fatalf("%s: split editor should keep the remapped prefix hint:\n%s", p, ansi.Strip(h.m.View()))
		}
		h.keys("ctrl+left")
		if p == "ctrl+\\" {
			h.keys(p, p)
			h.pump(func() bool { return h.m.ed == nil }, "cat to get ctrl+\\")
		}
		h.keys(p, "Q")
	}
}

func TestKustomizeAndEditSuccessInline(t *testing.T) {
	needVim(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kustomization.yaml"), []byte("resources:\n- web.yaml\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestModel(t, testEnv(t), nil)
	m.stage = "kdir"
	m.content.SetItems([]list.Item{item{id: dir, title: "kustomization.yaml", desc: "kust-file"}})
	h := newEdHarness(t, m)
	h.keys("enter")
	h.pump(func() bool { return strings.Contains(h.screen(), "- web.yaml") }, "vim on the kustomization")
	view := ansi.Strip(h.m.View())
	if strings.Contains(view, "╭") || strings.Contains(view, "vim kustomization.yaml · vim") {
		t.Fatalf("alone vim should have no frames:\n%s", view)
	}
	if !strings.Contains(view, "- web.yaml") {
		t.Fatalf("vim body missing:\n%s", view)
	}
	time.Sleep(50 * time.Millisecond)
	h.typeText(":q")
	h.keys("enter")
	h.pump(func() bool { return h.m.ed == nil }, "vim exit")
	if h.m.stage != "kdir" {
		t.Fatalf("stage %q", h.m.stage)
	}

	f := podCluster()
	var replaced int
	base := f.Handler
	f.Handler = func(r shell.Request) shell.Result {
		if len(r.Args) >= 5 && r.Args[0] == "get" && r.Args[3] == "-o" && r.Args[4] == "yaml" {
			return shell.OK(editPodYAML)
		}
		if len(r.Args) > 0 && r.Args[0] == "replace" {
			replaced++
			return shell.OK("pod/web-1 replaced")
		}
		return base(r)
	}
	h = newEdHarness(t, podsModel(t, f))
	h.keys("e")
	h.pump(func() bool { return strings.Contains(h.screen(), "kind: Pod") }, "vim on cluster yaml")
	time.Sleep(50 * time.Millisecond)
	h.typeText(":q")
	h.keys("enter")
	h.pump(func() bool { return h.m.ed == nil && h.m.status == "done" }, "unchanged edit to finish")
	if h.m.toast.text != "unchanged web-1" {
		t.Fatalf("toast %+v", h.m.toast)
	}
	if replaced != 0 {
		t.Fatalf("replace called %d times on unchanged edit", replaced)
	}

	h.keys("e")
	h.pump(func() bool { return strings.Contains(h.screen(), "kind: Pod") }, "vim on cluster yaml again")
	time.Sleep(50 * time.Millisecond)
	h.typeText(":%s/app: web/app: shop/")
	h.keys("enter")
	h.typeText(":wq")
	h.keys("enter")
	h.pump(func() bool { return h.m.ed == nil && h.m.status == "done" }, "changed edit to finish")
	if h.m.toast.text != "edited web-1" {
		t.Fatalf("toast %+v", h.m.toast)
	}
	if replaced != 1 {
		t.Fatalf("replace called %d times, want 1", replaced)
	}
}

const editPodYAML = `apiVersion: v1
kind: Pod
metadata:
  name: web-1
  namespace: shop
  labels:
    app: web
spec:
  containers:
  - name: nginx
    image: nginx:1.27
`

func TestInlineVimFramesOnlyWhenSplit(t *testing.T) {
	needVim(t)
	m := newTestModel(t, testEnv(t), nil)
	m.stage, m.subject, m.logText = "view", "notes", "hello from k2\nsecond line\n"
	h := newEdHarness(t, m)
	h.keys("v")
	h.pump(func() bool { return strings.Contains(h.screen(), "hello from k2") }, "vim to show the text")
	if !h.m.editorBare() {
		t.Fatal("single pane should be frameless")
	}

	next, cmd := h.m.split(true)
	h.m = next.(model)
	if cmd != nil {
		h.run(cmd)
	}
	h.m.refit()
	if h.m.editorBare() {
		t.Fatal("split vim should stay in a framed pane")
	}
	view := ansi.Strip(h.m.View())
	if !strings.Contains(view, "╭") || !strings.Contains(view, h.m.ed.tool()+" · ctrl+a") {
		t.Fatalf("split vim should keep frames:\n%s", view)
	}
	h.m.lastPane()
	ew, eh := h.m.editorSize(h.m.logID)
	if !h.m.ed.live() || h.m.ed.kind != "vim" {
		t.Fatal("should be back on the vim pane")
	}
	if ew >= h.m.width && eh >= h.m.height {
		t.Fatalf("split editor %dx%d should be smaller than %dx%d", ew, eh, h.m.width, h.m.height)
	}

	h.m.zoom = true
	h.m.refit()
	if !h.m.editorBare() {
		t.Fatal("zoomed vim should be frameless")
	}
	view = ansi.Strip(h.m.View())
	if strings.Contains(view, "╭") || strings.Contains(view, "ctrl+a k2") {
		t.Fatalf("zoomed vim should have no frames:\n%s", view)
	}
	ew, eh = h.m.editorSize(h.m.logID)
	if ew != h.m.width || eh != h.m.height {
		t.Fatalf("zoomed vim size %dx%d, terminal %dx%d", ew, eh, h.m.width, h.m.height)
	}
	w, ht := h.m.ed.t.Size()
	if w != ew || ht != eh {
		t.Fatalf("pty %dx%d, size %dx%d", w, ht, ew, eh)
	}
}

func TestResolveEditor(t *testing.T) {
	old := lookPath
	t.Cleanup(func() { lookPath = old })
	have := map[string]string{}
	lookPath = func(name string) (string, error) {
		if p, ok := have[name]; ok {
			return p, nil
		}
		return "", os.ErrNotExist
	}

	have = map[string]string{"vi": "/bin/vi"}
	cmd, tool, note := resolveEditor("", "a.yaml")
	if tool != "vi" || note != "" || cmd.Path != "/bin/vi" || strings.Join(cmd.Args, " ") != "/bin/vi a.yaml" {
		t.Fatalf("default vi: %s %q %v %q", tool, note, cmd.Args, cmd.Path)
	}

	have = map[string]string{"vim": "/usr/bin/vim", "nano": "/usr/bin/nano"}
	cmd, tool, note = resolveEditor("vi", "foo.yaml")
	if tool != "vim" || note != "vi not found, using vim" || strings.Join(cmd.Args, " ") != "/usr/bin/vim foo.yaml" {
		t.Fatalf("fallback vim: %s %q %v", tool, note, cmd.Args)
	}

	have = map[string]string{"nano": "/usr/bin/nano"}
	cmd, tool, note = resolveEditor("vi", "foo.yaml")
	if tool != "nano" || note != "vi not found, using nano" || strings.Join(cmd.Args, " ") != "/usr/bin/nano foo.yaml" {
		t.Fatalf("fallback nano: %s %q %v", tool, note, cmd.Args)
	}

	have = map[string]string{"nvim": "/usr/bin/nvim"}
	cmd, tool, note = resolveEditor("nvim -u NONE", "a")
	if tool != "nvim" || note != "" || strings.Join(cmd.Args, " ") != "/usr/bin/nvim -u NONE a" {
		t.Fatalf("args: %s %q %v", tool, note, cmd.Args)
	}

	have = map[string]string{"vim": "/usr/bin/vim"}
	cmd, tool, note = resolveEditor("nvim -u NONE", "a")
	if tool != "vim" || note != "nvim not found, using vim" {
		t.Fatalf("missing configured: %s %q %v", tool, note, cmd.Args)
	}

	have = map[string]string{}
	cmd, tool, note = resolveEditor("", "a")
	if tool != "vi" || note != "no editor found" || strings.Join(cmd.Args, " ") != "vi a" {
		t.Fatalf("none: %s %q %v", tool, note, cmd.Args)
	}
}

func TestEditorToolFollowsConfig(t *testing.T) {
	old, oldCmd := lookPath, vimCommand
	t.Cleanup(func() { lookPath = old; vimCommand = oldCmd })
	vimCommand = nil
	lookPath = func(name string) (string, error) {
		if name == "nvim" {
			return "/usr/bin/nvim", nil
		}
		return "", os.ErrNotExist
	}
	m := newTestModel(t, testEnv(t), nil)
	m.cfg.Editor.Command = "nvim -u NONE"
	if m.editorTool() != "nvim" {
		t.Fatalf("tool %q", m.editorTool())
	}
}

func TestForwardMouseToInlineEditor(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; printf '\\033[?1000h\\033[?1002h\\033[?1006h'; echo >" + ready + "; dd bs=1 count=9 2>/dev/null >" + out
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	next, cmd := h.m.runEditor("vim", "vim notes", "notes", "", func() *exec.Cmd { return exec.Command("sh", "-c", script) }, nil)
	h.m = next.(model)
	h.run(cmd)
	if !h.m.ed.live() {
		t.Fatalf("no editor: %s", h.m.status)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h.m.ed.t.MouseOn() {
			if _, err := os.Stat(ready); err == nil {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !h.m.ed.t.MouseOn() {
		t.Fatal("inner program did not enable mouse")
	}
	ox, oy, _, _ := h.m.termOrigin()
	next, _ = h.m.handleMouse(tea.MouseMsg{X: ox + 4, Y: oy + 7, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
	h.m = next.(model)
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "editor to read the mouse")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "\x1b[<0;5;8M" {
		t.Fatalf("forwarded %q", got)
	}
}

func TestRightClickPastesWhenMouseOff(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; echo >" + ready + `; python3 -c 'import sys; p=sys.argv[1]; b=b""
while not b.endswith(b"#"):
    c=sys.stdin.buffer.read(1)
    if not c:
        break
    b+=c
open(p,"wb").write(b)' ` + out
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	next, cmd := h.m.runEditor("shell", "term", "term", "", func() *exec.Cmd { return exec.Command("sh", "-c", script) }, nil)
	h.m = next.(model)
	h.run(cmd)
	if !h.m.ed.live() {
		t.Fatalf("no editor: %s", h.m.status)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if h.m.ed.t.MouseOn() {
		t.Fatal("mouse should be off")
	}
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	readClipboard = func(mode, sel string) (string, string, error) {
		if sel != "clipboard" {
			t.Fatalf("sel %s", sel)
		}
		return "hello", "wl-paste", nil
	}
	ox, oy, _, _ := h.m.termOrigin()
	next, cmd = h.m.handleMouse(tea.MouseMsg{X: ox + 1, Y: oy + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	h.m = next.(model)
	if cmd == nil {
		t.Fatal("right-click did not paste")
	}
	next, cmd = h.m.Update(cmd())
	h.m = next.(model)
	h.run(cmd)
	h.m.ed.t.Text("#")
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "term to read the paste")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello#" {
		t.Fatalf("pasted %q", got)
	}
}

func TestMiddleClickReadsPrimary(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	startCat(t, h)
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	var gotSel string
	readClipboard = func(mode, sel string) (string, string, error) {
		gotSel = sel
		return "x", "wl-paste", nil
	}
	ox, oy, _, _ := h.m.termOrigin()
	_, cmd := h.m.handleMouse(tea.MouseMsg{X: ox + 1, Y: oy + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonMiddle})
	if cmd == nil {
		t.Fatal("middle-click did not paste")
	}
	_ = cmd()
	if gotSel != "primary" {
		t.Fatalf("sel %q", gotSel)
	}
}

func TestRightClickForwardsWhenMouseOn(t *testing.T) {
	dir := t.TempDir()
	out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
	script := "stty raw -echo; printf '\\033[?1000h\\033[?1006h'; echo >" + ready + `; python3 -c 'import sys; p=sys.argv[1]; b=b""
while not b.endswith(b"#"):
    c=sys.stdin.buffer.read(1)
    if not c:
        break
    b+=c
open(p,"wb").write(b)' ` + out
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	next, cmd := h.m.runEditor("vim", "vim notes", "notes", "", func() *exec.Cmd { return exec.Command("sh", "-c", script) }, nil)
	h.m = next.(model)
	h.run(cmd)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if h.m.ed.live() && h.m.ed.t.MouseOn() {
			if _, err := os.Stat(ready); err == nil {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !h.m.ed.t.MouseOn() {
		t.Fatal("mouse not on")
	}
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	readClipboard = func(mode, sel string) (string, string, error) {
		t.Fatal("pasted while mouse reporting is on")
		return "", "", nil
	}
	ox, oy, _, _ := h.m.termOrigin()
	next, cmd = h.m.handleMouse(tea.MouseMsg{X: ox + 2, Y: oy + 2, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	h.m = next.(model)
	if cmd != nil {
		if _, ok := cmd().(termPasteMsg); ok {
			t.Fatal("right-click pasted instead of forwarding")
		}
	}
	h.m.ed.t.Text("#")
	h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "term to exit")
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "\x1b[<2;") {
		t.Fatalf("right-click was not forwarded: %q", got)
	}
}

func TestRightClickOtherPaneFocusesOnly(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	next, cmd := h.m.split(true)
	h.m = next.(model)
	if cmd != nil {
		h.run(cmd)
	}
	startCat(t, h)
	oldFocus := h.m.logID
	old := readClipboard
	t.Cleanup(func() { readClipboard = old })
	readClipboard = func(mode, sel string) (string, string, error) {
		t.Fatal("pasted into a non-focused pane")
		return "", "", nil
	}
	var other string
	for id := range h.m.paneHitRects() {
		if id != oldFocus {
			other = id
			break
		}
	}
	if other == "" {
		t.Fatal("no other pane")
	}
	r := h.m.paneHitRects()[other]
	next, cmd = h.m.handleMouse(tea.MouseMsg{X: r.X + 1, Y: r.Y + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonRight})
	h.m = next.(model)
	if cmd != nil {
		t.Fatal("right-click on the other pane should only focus")
	}
	if h.m.logID != other {
		t.Fatalf("focus %s want %s", h.m.logID, other)
	}
}
