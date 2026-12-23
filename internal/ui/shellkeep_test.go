package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k2/internal/paneterm"
	"k2/internal/shell"
)

type keepRig struct {
	h    *edHarness
	pids string
	uid  atomic.Value
}

func (r *keepRig) starts(t *testing.T) int {
	t.Helper()
	data, _ := os.ReadFile(r.pids)
	return len(strings.Fields(string(data)))
}

func newKeepRig(t *testing.T, tweak func(*model)) *keepRig {
	t.Helper()
	bin := t.TempDir()
	r := &keepRig{pids: filepath.Join(bin, "pids")}
	r.uid.Store("uid-1")
	script := "#!/bin/sh\necho \"$$\" >> '" + r.pids + "'\necho \"SESSION-$$\"\nwhile read x; do echo \"echo-$x\"; done\n"
	if err := os.WriteFile(filepath.Join(bin, "kubectl"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	base := actionCluster()
	inner := base.Handler
	base.Handler = func(req shell.Request) shell.Result {
		if len(req.Args) > 2 && req.Args[0] == "get" && req.Args[1] == "pod" && strings.Contains(strings.Join(req.Args, " "), "metadata.uid") {
			if uid := r.uid.Load().(string); uid != "" {
				return shell.OK(uid)
			}
			return shell.Fail(1, `Error from server (NotFound): pods "db-0" not found`)
		}
		return inner(req)
	}
	m := selectRow(t, actionModel(t, base), "db-0")
	m.width, m.height = 120, 40
	if tweak != nil {
		tweak(&m)
	}
	m.refit()
	r.h = newEdHarness(t, m)
	t.Cleanup(r.stop)
	return r
}

func (r *keepRig) stop() {
	var terms []*paneterm.Term
	if k := r.h.m.keep; k != nil {
		k.mu.Lock()
		for _, o := range k.list {
			terms = append(terms, o.t)
		}
		k.mu.Unlock()
	}
	if r.h.m.ed != nil && r.h.m.ed.t != nil {
		terms = append(terms, r.h.m.ed.t)
	}
	r.h.m.keep.killAll()
	deadline := time.Now().Add(5 * time.Second)
	for _, term := range terms {
		term.Kill()
		for !term.Exited() && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
	}
}

func (r *keepRig) open(t *testing.T) {
	t.Helper()
	r.h.keys("s")
	if !r.h.m.ed.live() && !strings.Contains(r.h.m.status, "checking") {
		t.Fatalf("no shell: %s", r.h.m.status)
	}
	r.h.pump(func() bool { return r.h.m.ed.live() && strings.Contains(r.h.m.ed.t.Plain(), "SESSION-") }, "shell output")
}

func (r *keepRig) session() string {
	for _, l := range strings.Split(r.h.m.ed.t.Plain(), "\n") {
		if strings.HasPrefix(l, "SESSION-") {
			return l
		}
	}
	return ""
}

func (r *keepRig) leave(t *testing.T) {
	t.Helper()
	r.h.pump(func() bool { return r.h.m.ed.uid != "" }, "pod uid")
	r.h.send(key(t, "ctrl+q"))
}

func TestShellSessionIsKeptAndResumed(t *testing.T) {
	r := newKeepRig(t, nil)
	r.open(t)
	first, term := r.session(), r.h.m.ed.t
	r.h.typeText("hello")
	r.h.keys("enter")
	r.h.pump(func() bool { return strings.Contains(r.h.m.ed.t.Plain(), "echo-hello") }, "echo")
	r.leave(t)
	if r.h.m.ed.live() || r.h.m.keep.count() != 1 {
		t.Fatalf("not detached: live %v kept %d status %q", r.h.m.ed.live(), r.h.m.keep.count(), r.h.m.status)
	}
	if !strings.Contains(r.h.m.status, "left running") {
		t.Fatalf("status %q", r.h.m.status)
	}
	if term.Exited() {
		t.Fatal("the shell process was killed")
	}
	r.open(t)
	if r.h.m.ed.t != term || r.session() != first {
		t.Fatalf("not the same session: %q vs %q", r.session(), first)
	}
	if !strings.Contains(r.h.m.ed.t.Plain(), "echo-hello") {
		t.Fatalf("scrollback lost:\n%s", r.h.m.ed.t.Plain())
	}
	if r.starts(t) != 1 || r.h.m.keep.count() != 0 {
		t.Fatalf("starts %d kept %d", r.starts(t), r.h.m.keep.count())
	}
	r.h.typeText("again")
	r.h.keys("enter")
	r.h.pump(func() bool { return strings.Contains(r.h.m.ed.t.Plain(), "echo-again") }, "input after resume")
}

func TestShellSessionDroppedWhenPodChanged(t *testing.T) {
	r := newKeepRig(t, nil)
	r.open(t)
	old := r.h.m.ed.t
	r.leave(t)
	r.uid.Store("uid-2")
	r.open(t)
	if r.h.m.ed.t == old {
		t.Fatal("reused a session of a different pod")
	}
	deadline := time.After(5 * time.Second)
	for !old.Exited() {
		select {
		case <-deadline:
			t.Fatal("old shell still running")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if r.starts(t) != 2 {
		t.Fatalf("starts %d", r.starts(t))
	}
}

func TestShellSessionDroppedWhenPodIsGone(t *testing.T) {
	r := newKeepRig(t, nil)
	r.open(t)
	old := r.h.m.ed.t
	r.leave(t)
	r.uid.Store("")
	r.h.keys("s")
	r.h.pump(func() bool { return r.h.m.keep.count() == 0 }, "session to go")
	r.h.pump(func() bool {
		return r.h.m.ed.live() && r.h.m.ed.t != old && strings.Contains(r.h.m.ed.t.Plain(), "SESSION-")
	}, "fresh shell")
	deadline := time.After(5 * time.Second)
	for !old.Exited() {
		select {
		case <-deadline:
			t.Fatal("old shell still running")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestShellSessionEndedWhileAway(t *testing.T) {
	r := newKeepRig(t, nil)
	r.open(t)
	old := r.h.m.ed.t
	r.leave(t)
	old.Kill()
	r.h.pump(func() bool { return r.h.m.keep.count() == 0 }, "ended session to be forgotten")
	r.open(t)
	if r.h.m.ed.t == old || r.starts(t) != 2 {
		t.Fatalf("expected a fresh shell, starts %d", r.starts(t))
	}
}

func TestShellSessionOffKillsOnLeave(t *testing.T) {
	r := newKeepRig(t, func(m *model) { m.cfg.UI.ShellKeep = false })
	r.open(t)
	term := r.h.m.ed.t
	r.h.send(key(t, "ctrl+q"))
	r.h.pump(func() bool { return term.Exited() }, "shell to stop")
	if r.h.m.keep.count() != 0 {
		t.Fatalf("kept %d", r.h.m.keep.count())
	}
}

func TestShellSessionsDieWithPaneAndQuit(t *testing.T) {
	r := newKeepRig(t, nil)
	r.open(t)
	term := r.h.m.ed.t
	r.leave(t)
	r.h.m.keep.killPane("other")
	if r.h.m.keep.count() != 1 {
		t.Fatal("killed another pane's session")
	}
	r.h.m.keep.killPane(r.h.m.logID)
	if r.h.m.keep.count() != 0 {
		t.Fatal("pane close left a session")
	}
	deadline := time.After(5 * time.Second)
	for !term.Exited() {
		select {
		case <-deadline:
			t.Fatal("shell survived the pane")
		case <-time.After(10 * time.Millisecond):
		}
	}

	r.uid.Store("uid-3")
	r.open(t)
	term = r.h.m.ed.t
	r.leave(t)
	r.h.m.killEditors()
	if r.h.m.keep.count() != 0 {
		t.Fatal("quit left a session")
	}
	deadline = time.After(5 * time.Second)
	for !term.Exited() {
		select {
		case <-deadline:
			t.Fatal("shell survived quit")
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestShellSessionLimit(t *testing.T) {
	keep := &shellKeep{}
	var terms []*paneterm.Term
	for i := 0; i < 3; i++ {
		term, err := paneterm.Start("p", exec.Command("sleep", "30"), 20, 4)
		if err != nil {
			t.Fatal(err)
		}
		terms = append(terms, term)
		keep.put(&keptShell{key: "k" + strconv.Itoa(i), pane: "p", t: term}, 2)
	}
	t.Cleanup(keep.killAll)
	if keep.count() != 2 || keep.find("k0") != nil || keep.find("k2") == nil {
		t.Fatalf("kept %d, k0 %v", keep.count(), keep.find("k0"))
	}
	deadline := time.After(5 * time.Second)
	for !terms[0].Exited() {
		select {
		case <-deadline:
			t.Fatal("the oldest session was not stopped")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if terms[2].Exited() {
		t.Fatal("the newest session was stopped")
	}
}

func TestLocalTermIsNotKept(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.ed = &editor{kind: "shell", local: true, keepKey: "x", uid: "y"}
	if m.canDetachShell() {
		t.Fatal("the local term must not be detached")
	}
}
