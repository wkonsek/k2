package ui

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"k2/internal/paneterm"
)

const clipTimeout = 3 * time.Second

type clipTool struct {
	name    string
	args    []string
	primary []string
	env     string
}

var clipTools = []clipTool{
	{name: "wl-copy", args: nil, primary: []string{"--primary"}, env: "WAYLAND_DISPLAY"},
	{name: "xclip", args: []string{"-selection", "clipboard"}, primary: []string{"-selection", "primary"}, env: "DISPLAY"},
	{name: "xsel", args: []string{"--clipboard", "--input"}, primary: []string{"--primary", "--input"}, env: "DISPLAY"},
}

const methodOSC52 = "osc52"

type clipEnv struct {
	getenv   func(string) string
	lookPath func(string) (string, error)
	run      func(path string, args []string, stdin string) error
	output   func(path string, args []string) (string, error)
	writeTTY func(seq string) error
}

func realClipEnv() clipEnv {
	return clipEnv{getenv: os.Getenv, lookPath: exec.LookPath, run: runClipTool, output: readClipTool, writeTTY: clipboardWrite}
}

func copyToClipboard(env clipEnv, mode, text string) (string, error) {
	return copyTo(env, mode, text, false)
}

func copyToPrimary(env clipEnv, mode, text string) (string, error) {
	return copyTo(env, mode, text, true)
}

func (t clipTool) argv(primary bool) []string {
	if primary {
		return t.primary
	}
	return t.args
}

func copyTo(env clipEnv, mode, text string, primary bool) (string, error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "auto"
	}
	if mode == methodOSC52 {
		return methodOSC52, sendOSC52(env, text, primary)
	}

	for _, t := range clipTools {
		if t.name != mode {
			continue
		}
		path, err := env.lookPath(t.name)
		if err != nil {
			return t.name, fmt.Errorf("%s is not installed (ui.clipboard: %s)", t.name, mode)
		}
		if err := env.run(path, t.argv(primary), text); err != nil {
			return t.name, fmt.Errorf("%s: %w", t.name, err)
		}
		return t.name, nil
	}
	if mode != "auto" {

		return "", fmt.Errorf("unknown ui.clipboard %q", mode)
	}

	var errs []string
	for _, t := range orderedTools(env) {
		path, err := env.lookPath(t.name)
		if err != nil {
			continue
		}
		if err := env.run(path, t.argv(primary), text); err != nil {
			errs = append(errs, t.name+": "+err.Error())
			continue
		}
		return t.name, nil
	}
	if err := sendOSC52(env, text, primary); err != nil {
		if len(errs) > 0 {
			return methodOSC52, fmt.Errorf("%s; OSC 52: %w", strings.Join(errs, "; "), err)
		}
		return methodOSC52, err
	}
	if len(errs) > 0 {
		return methodOSC52, &fallbackError{tools: strings.Join(errs, "; ")}
	}
	return methodOSC52, nil
}

type fallbackError struct{ tools string }

func (e *fallbackError) Error() string { return e.tools }

func orderedTools(env clipEnv) []clipTool {
	var first, rest []clipTool
	for _, t := range clipTools {
		if env.getenv(t.env) != "" {
			first = append(first, t)
		} else {
			rest = append(rest, t)
		}
	}
	return append(first, rest...)
}

func sendOSC52(env clipEnv, text string, primary bool) error {
	seq := osc52(text)
	if primary {
		seq = osc52Target("p", text)
	}
	if env.getenv("TMUX") != "" {
		seq = tmuxPassthrough(seq)
	}
	return env.writeTTY(seq)
}

func osc52(text string) string {
	return osc52Target("c", text)
}

func osc52Target(target, text string) string {
	return "\x1b]52;" + target + ";" + base64.StdEncoding.EncodeToString([]byte(text)) + "\a"
}

func tmuxPassthrough(seq string) string {
	return "\x1bPtmux;" + strings.ReplaceAll(seq, "\x1b", "\x1b\x1b") + "\x1b\\"
}

func runClipTool(path string, args []string, stdin string) error {
	errFile, err := os.CreateTemp("", "k2-clip-*.err")
	if err != nil {
		return err
	}
	defer os.Remove(errFile.Name())
	defer errFile.Close()
	cmd := exec.Command(path, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Stdout = nil
	cmd.Stderr = errFile
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(clipTimeout):
		_ = cmd.Process.Kill()
		<-done
		return errors.New("timed out")
	}
	if err != nil {
		msg, _ := os.ReadFile(errFile.Name())
		if text := strings.TrimSpace(string(bytes.ToValidUTF8(msg, nil))); text != "" {
			return errors.New(strings.TrimSpace(text))
		}
		return err
	}
	return nil
}

type pasteTool struct {
	copyName string
	paste    string
	clipArgs []string
	primArgs []string
	env      string
}

var pasteTools = []pasteTool{
	{copyName: "wl-copy", paste: "wl-paste", clipArgs: []string{"--no-newline"}, primArgs: []string{"--primary", "--no-newline"}, env: "WAYLAND_DISPLAY"},
	{copyName: "xclip", paste: "xclip", clipArgs: []string{"-selection", "clipboard", "-out"}, primArgs: []string{"-selection", "primary", "-out"}, env: "DISPLAY"},
	{copyName: "xsel", paste: "xsel", clipArgs: []string{"--clipboard", "--output"}, primArgs: []string{"--primary", "--output"}, env: "DISPLAY"},
}

func orderedPasteTools(env clipEnv, mode string) []pasteTool {
	if mode != "auto" {
		return pasteTools
	}
	var first, rest []pasteTool
	for _, t := range pasteTools {
		if env.getenv(t.env) != "" {
			first = append(first, t)
		} else {
			rest = append(rest, t)
		}
	}
	return append(first, rest...)
}

func readClipTool(path string, args []string) (string, error) {
	errFile, err := os.CreateTemp("", "k2-clip-*.err")
	if err != nil {
		return "", err
	}
	defer os.Remove(errFile.Name())
	defer errFile.Close()
	cmd := exec.Command(path, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = errFile
	if err := cmd.Start(); err != nil {
		return "", err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
	case <-time.After(clipTimeout):
		_ = cmd.Process.Kill()
		<-done
		return "", errors.New("timed out")
	}
	if err != nil {
		msg, _ := os.ReadFile(errFile.Name())
		if text := strings.TrimSpace(string(bytes.ToValidUTF8(msg, nil))); text != "" {
			return "", errors.New(text)
		}
		return "", err
	}
	return string(bytes.ToValidUTF8(out.Bytes(), nil)), nil
}

func readFromClipboard(env clipEnv, mode, sel string) (text, method string, err error) {
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "auto"
	}
	if mode == methodOSC52 {
		text, method, err = readPasteTools(env, "auto", sel)
		if err == nil {
			return text, method, nil
		}
		return "", methodOSC52, fmt.Errorf("clipboard is not readable (ui.clipboard: osc52)")
	}
	return readPasteTools(env, mode, sel)
}

func readPasteTools(env clipEnv, mode, sel string) (text, method string, err error) {
	text, method, err = readPasteSel(env, mode, sel)
	if sel == "primary" && (err != nil || text == "") {
		t, m, e := readPasteSel(env, mode, "clipboard")
		if e == nil && t != "" {
			return t, m, nil
		}
		if err == nil && e != nil {
			return text, method, err
		}
	}
	return text, method, err
}

func readPasteSel(env clipEnv, mode, sel string) (string, string, error) {
	var last string
	var errs []string
	for _, t := range orderedPasteTools(env, mode) {
		if mode != "auto" && t.copyName != mode {
			continue
		}
		path, err := env.lookPath(t.paste)
		if err != nil {
			if mode != "auto" {
				return t.paste, t.paste, fmt.Errorf("%s is not installed (ui.clipboard: %s)", t.paste, mode)
			}
			continue
		}
		args := t.clipArgs
		if sel == "primary" {
			args = t.primArgs
		}
		text, err := env.output(path, args)
		if err != nil {
			errs = append(errs, t.paste+": "+err.Error())
			last = t.paste
			if mode != "auto" {
				return t.paste, t.paste, fmt.Errorf("%s: %w", t.paste, err)
			}
			continue
		}
		return text, t.paste, nil
	}
	if mode != "auto" && mode != "wl-copy" && mode != "xclip" && mode != "xsel" {
		return "", "", fmt.Errorf("unknown ui.clipboard %q", mode)
	}
	if len(errs) > 0 {
		return "", last, errors.New(strings.Join(errs, "; "))
	}
	return "", "", errors.New("no clipboard tool")
}

var readClipboard = func(mode, sel string) (string, string, error) {
	return readFromClipboard(realClipEnv(), mode, sel)
}

type termPasteMsg struct {
	t      *paneterm.Term
	text   string
	method string
	sel    string
	err    error
}

func (m model) pasteToTerm(sel string) tea.Cmd {
	if !m.ed.live() || m.ed.t == nil {
		return nil
	}
	term := m.ed.t
	mode := m.cfg.UI.Clipboard
	return func() tea.Msg {
		text, method, err := readClipboard(mode, sel)
		return termPasteMsg{t: term, text: text, method: method, sel: sel, err: err}
	}
}

func (m model) shellPasteKey(key string) bool {
	if m.ed == nil || !m.ed.live() || m.ed.done || m.ed.kind != "shell" || m.ed.t == nil || m.ed.t.AltScreen() {
		return false
	}
	if m.paneMoveKey(key) || m.cfg.Keys.Fullscreen.Has(key) || m.cfg.Keys.ViewBack.Has(key) {
		return false
	}
	return m.cfg.Keys.ShellPaste.Has(key)
}

func (m model) applyTermPaste(msg termPasteMsg) (model, tea.Cmd) {
	if msg.err != nil {
		m.status = "paste failed: " + m.errLineGlobal(msg.err)
		return m, m.notify(toneErr, m.status)
	}
	if msg.text == "" {
		m.status = "clipboard is empty"
		return m, nil
	}
	if !m.ed.live() || m.ed.t == nil || m.ed.t != msg.t {
		return m, nil
	}
	if !m.ed.t.Paste(msg.text) {
		return m, nil
	}
	return m, nil
}

func (m model) termPasteClick(msg tea.MouseMsg) tea.Cmd {
	if !m.ed.live() || m.ed.t == nil || m.ed.t.MouseOn() {
		return nil
	}
	if msg.Action != tea.MouseActionPress {
		return nil
	}
	if msg.Button != tea.MouseButtonRight && msg.Button != tea.MouseButtonMiddle {
		return nil
	}
	ox, oy, w, h := m.termOrigin()
	x, y := msg.X-ox, msg.Y-oy
	if x < 0 || y < 0 || x >= w || y >= h {
		return nil
	}
	sel := "clipboard"
	if msg.Button == tea.MouseButtonMiddle {
		sel = "primary"
	}
	return m.pasteToTerm(sel)
}

var clipboardWrite = func(seq string) error {
	f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
	if err != nil {

		if _, werr := os.Stderr.WriteString(seq); werr != nil {
			return fmt.Errorf("no terminal: %w", err)
		}
		return nil
	}
	defer f.Close()
	_, err = f.WriteString(seq)
	return err
}

var clipboardRun = func(mode, text string) (string, error) {
	return copyToClipboard(realClipEnv(), mode, text)
}

type clipDoneMsg struct {
	text   string
	method string
	err    error
}

var primaryRun = func(mode, text string) (string, error) {
	return copyToPrimary(realClipEnv(), mode, text)
}

func (m model) copyCmd(text string) tea.Cmd { return m.copyCmdAs(text, text) }

func (m model) copySelectionTo(text, label, target string) tea.Cmd {
	mode := m.cfg.UI.Clipboard
	return func() tea.Msg {
		var methods []string
		var errs []error
		if target == "clipboard" || target == "both" {
			if method, err := clipboardRun(mode, text); err != nil {
				errs = append(errs, err)
			} else {
				methods = append(methods, method)
			}
		}
		if target == "primary" || target == "both" {
			if method, err := primaryRun(mode, text); err != nil {
				errs = append(errs, err)
			} else {
				methods = append(methods, method)
			}
		}
		if len(methods) == 0 {
			if len(errs) == 0 {
				return nil
			}
			return clipDoneMsg{text: label, method: methodOSC52, err: errs[0]}
		}
		return clipDoneMsg{text: label, method: methods[0]}
	}
}

func (m model) copyCmdAs(text, label string) tea.Cmd {
	mode := m.cfg.UI.Clipboard
	return func() tea.Msg {
		method, err := clipboardRun(mode, text)
		return clipDoneMsg{text: label, method: method, err: err}
	}
}

func (m model) applyClip(msg clipDoneMsg) (model, tea.Cmd) {
	var fb *fallbackError
	switch {
	case errors.As(msg.err, &fb):
		m.status = "copied " + msg.text + " via OSC 52 after " + fb.tools + " (terminal must support OSC 52)"
		return m, m.notify(toneWarn, "copied "+msg.text+" via OSC 52 after "+fb.tools)
	case msg.err != nil:
		m.status = "copy failed: " + m.errLineGlobal(msg.err)
		return m, m.notify(toneErr, m.status)
	case msg.method == methodOSC52:
		m.status = "copied " + msg.text + " via OSC 52 (terminal must support it; set ui.clipboard or install wl-clipboard / xclip)"
		return m, m.notify(toneWarn, "copied "+msg.text+" via OSC 52 (terminal must support it)")
	default:
		m.status = "copied " + msg.text + " (" + msg.method + ")"
		return m, m.notify(toneOK, "copied "+msg.text+" ("+msg.method+")")
	}
}
