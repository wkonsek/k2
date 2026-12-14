package ui

import (
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"os"
	"path/filepath"
	"testing"
)

func fakeArgPaste(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "args.log")
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\n" +
		"case \" $* \" in *\" --no-newline \"*|*\" -n \"*) printf 'kubectl get pods' ;; *) printf 'kubectl get pods\\n' ;; esac\n"
	if err := os.WriteFile(filepath.Join(dir, "wl-paste"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"xclip", "xsel"} {
		body := "#!/bin/sh\nprintf 'kubectl get pods'\n"
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	return log
}

func TestPasteDoesNotAddTrailingNewline(t *testing.T) {
	for _, sel := range []string{"clipboard", "primary"} {
		log := fakeArgPaste(t)
		text, method, err := readFromClipboard(realClipEnv(), "auto", sel)
		if err != nil || method != "wl-paste" {
			t.Fatalf("%s: method %q err %v", sel, method, err)
		}
		if text != "kubectl get pods" {
			t.Fatalf("%s: pasted %q, want no trailing newline", sel, text)
		}
		args, _ := os.ReadFile(log)
		t.Logf("%s: wl-paste args %q", sel, args)
	}
}

func TestPasteFallbacksKeepTextAsIs(t *testing.T) {
	for _, mode := range []string{"xclip", "xsel"} {
		fakeArgPaste(t)
		text, method, err := readFromClipboard(realClipEnv(), mode, "clipboard")
		if err != nil || method != mode || text != "kubectl get pods" {
			t.Fatalf("%s: %q %q %v", mode, text, method, err)
		}
	}
}

func TestMiddleClickPastesPrimaryWithoutEnter(t *testing.T) {
	for _, tc := range []struct {
		name, prelude, want string
		count               int
	}{
		{"plain", "", "kubectl get pods", 16},
		{"bracketed", `printf '\033[?2004h';`, "\x1b[200~kubectl get pods\x1b[201~", 16 + 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			out, ready := filepath.Join(dir, "in"), filepath.Join(dir, "ready")
			script := "stty raw -echo; " + tc.prelude + " echo >" + ready + "; dd bs=1 count=" + strconv.Itoa(tc.count) + " 2>/dev/null >" + out
			h := startScriptShell(t, nil, script)
			waitFile(t, ready)
			sels := stubClipboardRead(t, "kubectl get pods")
			ox, oy, _, _ := h.m.termOrigin()
			h.send(tea.MouseMsg{X: ox + 1, Y: oy + 1, Action: tea.MouseActionPress, Button: tea.MouseButtonMiddle})
			drainMsgs(h)
			h.pump(func() bool { return !h.m.ed.live() || h.m.ed.t.Exited() }, "shell to read the paste")
			got, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tc.want {
				t.Fatalf("shell got %q, want %q", got, tc.want)
			}
			if len(*sels) != 1 || (*sels)[0] != "primary" {
				t.Fatalf("read selections %q", *sels)
			}
		})
	}
}
