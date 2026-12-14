package ui

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func fakeClip(t *testing.T, tools map[string]int) string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "calls.log")
	for name, code := range tools {
		script := "#!/bin/sh\n" +
			"in=$(cat)\n" +
			"echo \"" + name + " $*|$in\" >> '" + log + "'\n"
		if code != 0 {
			script += "echo \"" + name + ": Can't open display\" >&2\nexit 1\n"
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range []string{"wl-copy", "xclip", "xsel"} {
		if _, ok := tools[name]; ok {
			continue
		}
		for _, sys := range []string{"/bin", "/usr/bin"} {
			if _, err := os.Stat(filepath.Join(sys, name)); err == nil {
				t.Skipf("a real %s is installed in %s; the fake PATH cannot hide it", name, sys)
			}
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	return log
}

func calledTools(t *testing.T, log string) []string {
	t.Helper()
	data, err := os.ReadFile(log)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func testClipEnv(osc *[]string) clipEnv {
	env := realClipEnv()
	env.writeTTY = func(s string) error { *osc = append(*osc, s); return nil }
	return env
}

func TestClipboardAutoOrder(t *testing.T) {
	all := map[string]int{"wl-copy": 0, "xclip": 0, "xsel": 0}
	cases := []struct {
		name         string
		tools        map[string]int
		wayland, x11 string
		wantMethod   string
		wantCalls    []string
	}{
		{"wayland first", all, "wayland-0", ":0", "wl-copy", []string{"wl-copy |kafka-client"}},
		{"x11 only", all, "", ":0", "xclip", []string{"xclip -selection clipboard|kafka-client"}},
		{"no xclip", map[string]int{"wl-copy": 0, "xsel": 0}, "", ":0", "xsel", []string{"xsel --clipboard --input|kafka-client"}},
		{"wl-copy fails, xclip works", map[string]int{"wl-copy": 1, "xclip": 0}, "wayland-0", ":0", "xclip",
			[]string{"wl-copy |kafka-client", "xclip -selection clipboard|kafka-client"}},
		{"no display at all", all, "", "", "wl-copy", []string{"wl-copy |kafka-client"}},
		{"wayland without wl-copy, no DISPLAY", map[string]int{"xclip": 0}, "wayland-0", "", "xclip", []string{"xclip -selection clipboard|kafka-client"}},
		{"nothing installed", map[string]int{}, "wayland-0", ":0", "osc52", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := fakeClip(t, c.tools)
			t.Setenv("WAYLAND_DISPLAY", c.wayland)
			t.Setenv("DISPLAY", c.x11)
			t.Setenv("TMUX", "")
			var osc []string
			method, err := copyToClipboard(testClipEnv(&osc), "auto", "kafka-client")
			if err != nil || method != c.wantMethod {
				t.Fatalf("method %q err %v, want %q", method, err, c.wantMethod)
			}
			if got := calledTools(t, log); strings.Join(got, "\n") != strings.Join(c.wantCalls, "\n") {
				t.Fatalf("calls %q, want %q", got, c.wantCalls)
			}
			if (method == "osc52") != (len(osc) == 1) {
				t.Fatalf("osc writes %q for method %s", osc, method)
			}
		})
	}
}

func TestClipboardExplicitMode(t *testing.T) {
	log := fakeClip(t, map[string]int{"wl-copy": 0, "xclip": 1})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":0")
	var osc []string
	env := testClipEnv(&osc)
	if m, err := copyToClipboard(env, "xclip", "a"); err == nil || m != "xclip" || !strings.Contains(err.Error(), "Can't open display") {
		t.Fatalf("xclip failure: %q %v", m, err)
	}
	if m, err := copyToClipboard(env, "xsel", "a"); err == nil || !strings.Contains(err.Error(), "xsel is not installed") {
		t.Fatalf("missing xsel: %q %v", m, err)
	}
	if m, err := copyToClipboard(env, "wl-copy", "b"); err != nil || m != "wl-copy" {
		t.Fatalf("wl-copy: %q %v", m, err)
	}
	if len(osc) != 0 {
		t.Fatalf("explicit tools must not fall back to OSC 52: %q", osc)
	}
	if got := calledTools(t, log); strings.Join(got, ",") != "xclip -selection clipboard|a,wl-copy |b" {
		t.Fatalf("calls %q", got)
	}

	if m, err := copyToClipboard(env, "osc52", "c"); err != nil || m != "osc52" || len(osc) != 1 {
		t.Fatalf("osc52: %q %v %q", m, err, osc)
	}
}

func TestClipboardTmuxPassthrough(t *testing.T) {
	fakeClip(t, map[string]int{})
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	t.Setenv("TMUX", "/tmp/tmux-1000/default,123,0")
	var osc []string
	if _, err := copyToClipboard(testClipEnv(&osc), "auto", "x"); err != nil {
		t.Fatal(err)
	}
	want := "\x1bPtmux;\x1b\x1b]52;c;eA==\a\x1b\\"
	if len(osc) != 1 || osc[0] != want {
		t.Fatalf("got %q want %q", osc, want)
	}
}

func TestClipboardToolForksDoesNotHang(t *testing.T) {
	dir := t.TempDir()
	script := "#!/bin/sh\ncat >/dev/null\n(sleep 30) &\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "xclip"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runClipTool(filepath.Join(dir, "xclip"), nil, "x"); err != nil {
		t.Fatal(err)
	}
}

func TestCopyToastNamesMethod(t *testing.T) {
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	var gotMode string
	clipboardRun = func(mode, text string) (string, error) { gotMode = mode; return "wl-copy", nil }
	m := pressSettle(t, selectRow(t, actionModel(t, actionCluster()), "db-0"), "w")
	if gotMode != "auto" || m.toast.text != "copied db-0 (wl-copy)" || m.toast.tone != toneOK {
		t.Fatalf("mode %q toast %q", gotMode, m.toast.text)
	}
	clipboardRun = func(mode, text string) (string, error) { return "xclip", os.ErrNotExist }
	m = pressSettle(t, m, "w")
	if !strings.HasPrefix(m.toast.text, "copy failed: ") || m.toast.tone != toneErr {
		t.Fatalf("failure toast %q", m.toast.text)
	}
}

func fakePaste(t *testing.T, clip, primary map[string]string) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"wl-paste", "xclip", "xsel"} {
		clipText, hasClip := clip[name]
		primText, hasPrim := primary[name]
		if !hasClip && !hasPrim {
			continue
		}
		var b strings.Builder
		b.WriteString("#!/bin/sh\nprim=0\n")
		switch name {
		case "wl-paste":
			b.WriteString(`case " $* " in *" --primary "*) prim=1 ;; esac
`)
		case "xclip":
			b.WriteString(`case " $* " in *" primary "*) prim=1 ;; esac
`)
		default:
			b.WriteString(`case " $* " in *" --primary "*) prim=1 ;; esac
`)
		}
		b.WriteString("if [ \"$prim\" = 1 ]; then\n")
		if hasPrim {
			b.WriteString("printf '%s' '" + primText + "'\nexit 0\n")
		} else {
			b.WriteString("exit 1\n")
		}
		b.WriteString("fi\n")
		if hasClip {
			b.WriteString("printf '%s' '" + clipText + "'\nexit 0\n")
		} else {
			b.WriteString("exit 1\n")
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(b.String()), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"wl-paste", "xclip", "xsel", "wl-copy"} {
		for _, sys := range []string{"/bin", "/usr/bin"} {
			if _, err := os.Stat(filepath.Join(sys, name)); err == nil {
				t.Skipf("a real %s is installed in %s; the fake PATH cannot hide it", name, sys)
			}
		}
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
}

func TestReadClipboardAutoAndPrimaryFallback(t *testing.T) {
	fakePaste(t, map[string]string{"wl-paste": "clip-text"}, map[string]string{})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", "")
	text, method, err := readFromClipboard(realClipEnv(), "auto", "clipboard")
	if err != nil || method != "wl-paste" || text != "clip-text" {
		t.Fatalf("clipboard: %q %q %v", text, method, err)
	}
	text, method, err = readFromClipboard(realClipEnv(), "auto", "primary")
	if err != nil || method != "wl-paste" || text != "clip-text" {
		t.Fatalf("primary fallback: %q %q %v", text, method, err)
	}
}

func TestReadClipboardPrimary(t *testing.T) {
	fakePaste(t, map[string]string{"wl-paste": "clip-text"}, map[string]string{"wl-paste": "prim-text"})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", "")
	text, method, err := readFromClipboard(realClipEnv(), "wl-copy", "primary")
	if err != nil || method != "wl-paste" || text != "prim-text" {
		t.Fatalf("primary: %q %q %v", text, method, err)
	}
}

func TestClipboardPrimaryTools(t *testing.T) {
	all := map[string]int{"wl-copy": 0, "xclip": 0, "xsel": 0}
	cases := []struct {
		name         string
		tools        map[string]int
		wayland, x11 string
		wantMethod   string
		wantCalls    []string
	}{
		{"wayland", all, "wayland-0", ":0", "wl-copy", []string{"wl-copy --primary|sel"}},
		{"x11 xclip", all, "", ":0", "xclip", []string{"xclip -selection primary|sel"}},
		{"x11 xsel", map[string]int{"xsel": 0}, "", ":0", "xsel", []string{"xsel --primary --input|sel"}},
		{"wl-copy fails", map[string]int{"wl-copy": 1, "xclip": 0}, "wayland-0", ":0", "xclip",
			[]string{"wl-copy --primary|sel", "xclip -selection primary|sel"}},
		{"nothing installed", map[string]int{}, "wayland-0", ":0", "osc52", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			log := fakeClip(t, c.tools)
			t.Setenv("WAYLAND_DISPLAY", c.wayland)
			t.Setenv("DISPLAY", c.x11)
			t.Setenv("TMUX", "")
			var osc []string
			method, err := copyToPrimary(testClipEnv(&osc), "auto", "sel")
			if err != nil || method != c.wantMethod {
				t.Fatalf("method %q err %v, want %q", method, err, c.wantMethod)
			}
			if got := calledTools(t, log); strings.Join(got, "\n") != strings.Join(c.wantCalls, "\n") {
				t.Fatalf("calls %q, want %q", got, c.wantCalls)
			}
			if method == "osc52" && (len(osc) != 1 || osc[0] != "\x1b]52;p;c2Vs\a") {
				t.Fatalf("osc %q", osc)
			}
		})
	}
}

func TestClipboardPrimaryExplicitAndTmux(t *testing.T) {
	log := fakeClip(t, map[string]int{"xclip": 0})
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("TMUX", "/tmp/tmux-1000/default,1,0")
	var osc []string
	env := testClipEnv(&osc)
	if m, err := copyToPrimary(env, "xclip", "a"); err != nil || m != "xclip" {
		t.Fatalf("xclip: %q %v", m, err)
	}
	if got := calledTools(t, log); strings.Join(got, ",") != "xclip -selection primary|a" {
		t.Fatalf("calls %q", got)
	}
	if m, err := copyToPrimary(env, "osc52", "x"); err != nil || m != "osc52" {
		t.Fatalf("osc52: %q %v", m, err)
	}
	want := "\x1bPtmux;\x1b\x1b]52;p;eA==\a\x1b\\"
	if len(osc) != 1 || osc[0] != want {
		t.Fatalf("got %q want %q", osc, want)
	}
}

func TestClipboardTriesInstalledToolWithoutDisplayEnv(t *testing.T) {
	log := fakeClip(t, map[string]int{"wl-copy": 0})
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("TMUX", "")
	var osc []string
	method, err := copyToClipboard(testClipEnv(&osc), "auto", "sel")
	if err != nil || method != "wl-copy" || len(osc) != 0 {
		t.Fatalf("method %q err %v osc %q", method, err, osc)
	}
	if got := calledTools(t, log); len(got) != 1 || got[0] != "wl-copy |sel" {
		t.Fatalf("calls %q", got)
	}
}

func TestClipboardFallsBackThroughEveryTool(t *testing.T) {
	log := fakeClip(t, map[string]int{"wl-copy": 1, "xclip": 1, "xsel": 0})
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("TMUX", "")
	var osc []string
	method, err := copyToClipboard(testClipEnv(&osc), "auto", "sel")
	if err != nil || method != "xsel" {
		t.Fatalf("method %q err %v", method, err)
	}
	got := calledTools(t, log)
	if len(got) != 2 || !strings.HasPrefix(got[0], "xclip") || !strings.HasPrefix(got[1], "xsel") {
		t.Fatalf("calls %q", got)
	}
}

func TestClipboardAllToolsFail(t *testing.T) {
	fakeClip(t, map[string]int{"wl-copy": 1, "xclip": 1})
	t.Setenv("WAYLAND_DISPLAY", "wayland-0")
	t.Setenv("DISPLAY", ":0")
	t.Setenv("TMUX", "")
	var osc []string
	method, err := copyToClipboard(testClipEnv(&osc), "auto", "sel")
	var fb *fallbackError
	if method != methodOSC52 || !errors.As(err, &fb) {
		t.Fatalf("method %q err %v", method, err)
	}
	if !strings.Contains(fb.tools, "wl-copy: wl-copy: Can't open display") || !strings.Contains(fb.tools, "xclip: xclip: Can't open display") {
		t.Fatalf("tool errors lost: %q", fb.tools)
	}
	if len(osc) != 1 {
		t.Fatalf("osc %q", osc)
	}

	env := testClipEnv(&osc)
	env.writeTTY = func(string) error { return errors.New("no terminal") }
	_, err = copyToClipboard(env, "auto", "sel")
	if err == nil || errors.As(err, &fb) || !strings.Contains(err.Error(), "wl-copy") || !strings.Contains(err.Error(), "no terminal") {
		t.Fatalf("err %v", err)
	}
}

func TestApplyClipShowsFailures(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	next, _ := m.applyClip(clipDoneMsg{text: "selection", method: methodOSC52, err: &fallbackError{tools: "wl-copy: no data-control"}})
	if s := next.status; !strings.Contains(s, "wl-copy: no data-control") || !strings.Contains(s, "OSC 52") || strings.Contains(s, "failed") {
		t.Fatalf("fallback status %q", s)
	}
	next, _ = m.applyClip(clipDoneMsg{text: "selection", method: methodOSC52, err: errors.New("wl-copy: boom; OSC 52: no terminal")})
	if s := next.status; !strings.HasPrefix(s, "copy failed: ") || !strings.Contains(s, "boom") {
		t.Fatalf("error status %q", s)
	}
}

func TestRunClipToolDetachesAndClosesStdin(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	script := filepath.Join(dir, "tool")
	body := "#!/bin/sh\n" +
		"cat > '" + out + ".in'\n" +
		"ps -o sid= -p $$ | tr -d ' ' > '" + out + ".sid'\n" +
		"echo $$ > '" + out + ".pid'\n" +
		"sleep 30 &\n"
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := runClipTool(script, nil, "payload"); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 2*time.Second {
		t.Fatalf("waited for the background child: %v", time.Since(start))
	}
	in, _ := os.ReadFile(out + ".in")
	sid, _ := os.ReadFile(out + ".sid")
	pid, _ := os.ReadFile(out + ".pid")
	if string(in) != "payload" {
		t.Fatalf("stdin %q", in)
	}
	if strings.TrimSpace(string(sid)) != strings.TrimSpace(string(pid)) {
		t.Fatalf("tool is not in its own session: sid %q pid %q", sid, pid)
	}
}

func TestRunClipToolReportsStderr(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "tool")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ncat >/dev/null\necho 'no data-control' >&2\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := runClipTool(script, nil, "x"); err == nil || err.Error() != "no data-control" {
		t.Fatalf("err %v", err)
	}
}
