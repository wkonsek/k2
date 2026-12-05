package ui

import (
	"os"
	"path/filepath"
	"testing"

	"k2/internal/config"
)

func TestViewBackLeavesKustomizeInsteadOfParent(t *testing.T) {
	root := kustTree(t)
	if err := os.MkdirAll(filepath.Join(root, "docs", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := browseModel(t, root)
	selectTitle(t, &m, "docs")
	m = press(t, m, "enter")
	if m.stage != "kdir" || m.kroot != filepath.Join(root, "docs") {
		t.Fatalf("entered docs: stage %q kroot %q", m.stage, m.kroot)
	}
	up := press(t, m, "q")
	if up.stage != "kdir" || up.kroot != root {
		t.Fatalf("q should go up a folder: stage %q kroot %q", up.stage, up.kroot)
	}
	m = press(t, m, "ctrl+q")
	if m.stage != "nav" {
		t.Fatalf("ctrl+q should leave kustomize, got stage %q kroot %q", m.stage, m.kroot)
	}
}

func TestViewBackMatchesQInNormalViews(t *testing.T) {
	f := appCluster(t)
	m := open(t, appModel(t, f), "pods")
	if m.stage != "workpods" {
		t.Fatalf("pods stage %q", m.stage)
	}
	m = press(t, m, "ctrl+q")
	if m.stage != "nav" {
		t.Fatalf("ctrl+q from pods: %q", m.stage)
	}
}

func TestViewBackClosesShell(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	h := newEdHarness(t, newTestModel(t, testEnv(t), nil))
	t.Cleanup(func() {
		if h.m.ed != nil && h.m.ed.t != nil {
			h.m.ed.t.Kill()
		}
	})
	h.keys("~")
	if !h.m.ed.live() || !h.m.ed.local {
		t.Fatalf("no local term: %s", h.m.status)
	}
	h.keys("ctrl+q")
	h.pump(func() bool { return !h.m.ed.live() }, "shell closed by view_back")
}

func TestViewBackIsOverridable(t *testing.T) {
	f := appCluster(t)
	m := appModel(t, f)
	m.cfg.Keys.ViewBack = config.Binding{"ctrl+b"}
	m = open(t, m, "pods")
	m = press(t, m, "ctrl+q")
	if m.stage != "workpods" {
		t.Fatalf("unbound ctrl+q should not leave: %q", m.stage)
	}
	m = press(t, m, "ctrl+b")
	if m.stage != "nav" {
		t.Fatalf("rebound view_back: %q", m.stage)
	}
}
