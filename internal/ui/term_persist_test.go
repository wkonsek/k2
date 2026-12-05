package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k2/internal/config"
	"k2/internal/state"
)

func TestLocalTermSurvivesRestartAndProfile(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	cfg := testEnv(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(termKubeconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd := filepath.Join(dir, "src")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}

	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context, m.namespace = path, "b", "shop"
	m.ed = &editor{kind: "shell", name: localTermName, local: true, dir: cwd}
	m.save()
	st := state.Load(cfg.StateDir)
	if len(st.Panes) != 1 || st.Panes[0].Stage != "term" || st.Panes[0].Cwd != cwd || st.Panes[0].Context != "b" || st.Panes[0].Namespace != "shop" || st.Panes[0].Kubeconfig != path {
		t.Fatalf("saved term pane %+v", st.Panes)
	}

	again := newTestModel(t, cfg, nil)
	if !again.vs.termRestore || again.vs.termCwd != cwd || again.kubeconfig != path || again.context != "b" || again.namespace != "shop" {
		t.Fatalf("hydrated term restore=%v cwd=%q kc=%q ctx=%q ns=%q", again.vs.termRestore, again.vs.termCwd, again.kubeconfig, again.context, again.namespace)
	}
	if again.ed.live() {
		t.Fatal("hydrate started a shell")
	}

	h := newEdHarness(t, again)
	t.Cleanup(func() {
		if h.m.ed != nil && h.m.ed.t != nil {
			h.m.ed.t.Kill()
		}
	})
	h.run(batchCmds(h.m.resumeViews()...))
	h.pump(func() bool { return h.m.ed.live() && h.m.ed.local && h.m.ed.dir == cwd }, "restored local shell")
	h.typeText("pwd")
	h.keys("enter")
	h.pump(func() bool { return strings.Contains(h.screen(), cwd) }, "cwd")
	h.typeText("exit")
	h.keys("enter")
	h.pump(func() bool { return !h.m.ed.live() }, "shell closed")

	m = newTestModel(t, cfg, nil)
	m.cfg.StateDir = cfg.StateDir
	m.kubeconfig, m.context, m.namespace = path, "b", "shop"
	m.ed = &editor{kind: "shell", name: localTermName, local: true, dir: cwd}
	next, cmd := m.saveProfile("termdesk")
	m = settle(t, next.(model), cmd)
	prof, err := config.LoadProfileFile(cfg.StateDir, "termdesk")
	if err != nil {
		t.Fatal(err)
	}
	if len(prof.Panes) != 1 || prof.Panes[0].View != "term" || prof.Panes[0].Cwd != cwd || prof.Panes[0].Context != "b" || prof.Panes[0].Namespace != "shop" {
		t.Fatalf("profile pane %+v", prof.Panes)
	}

	fresh := newTestModel(t, cfg, nil)
	fresh.cfg.StateDir = cfg.StateDir
	fresh.kubeconfig, fresh.context, fresh.namespace = path, "a", "default"
	next, cmd = fresh.loadProfile("termdesk")
	ph := newEdHarness(t, next.(model))
	t.Cleanup(func() {
		if ph.m.ed != nil && ph.m.ed.t != nil {
			ph.m.ed.t.Kill()
		}
	})
	ph.run(cmd)
	ph.pump(func() bool { return ph.m.ed.live() && ph.m.ed.local && ph.m.ed.dir == cwd }, "profile local shell")
	if ph.m.context != "b" || ph.m.namespace != "shop" || ph.m.kubeconfig != path {
		t.Fatalf("profile context kc=%q ctx=%q ns=%q", ph.m.kubeconfig, ph.m.context, ph.m.namespace)
	}
	ph.typeText("exit")
	ph.keys("enter")
	ph.pump(func() bool { return !ph.m.ed.live() }, "profile shell closed")
}

func TestPodShellIsNotSavedAsTerm(t *testing.T) {
	cfg := testEnv(t)
	m := newTestModel(t, cfg, nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m.stage, m.kind = "workpods", "pods"
	m.ed = &editor{kind: "shell", name: "web-1", local: false}
	m.save()
	st := state.Load(cfg.StateDir)
	if len(st.Panes) != 1 || st.Panes[0].Stage != "workpods" || st.Panes[0].Cwd != "" {
		t.Fatalf("pod shell saved as %+v", st.Panes)
	}
}
