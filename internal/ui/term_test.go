package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

const termKubeconfig = `apiVersion: v1
kind: Config
current-context: a
contexts:
- name: a
  context: {cluster: c, user: u}
- name: b
  context: {cluster: c, user: u}
`

func TestPinKubeconfigSetsContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte(termKubeconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := pinKubeconfig(path, "a", ""); ok {
		t.Fatal("same context should not copy")
	}
	p, ok := pinKubeconfig(path, "b", "shop")
	if !ok {
		t.Fatal("no copy")
	}
	defer os.Remove(p)
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "current-context: b") || !strings.Contains(string(b), "namespace: shop") || filepath.Dir(p) != filepath.Dir(path) {
		t.Fatalf("copy %s:\n%s", p, b)
	}
}

func TestTermOpensLocalShell(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(termKubeconfig), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SHELL", "/bin/sh")
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = path, "b", "shop"
	h := newEdHarness(t, m)
	h.keys("~")
	if !h.m.ed.live() || !h.m.ed.local || h.m.ed.kind != "shell" {
		t.Fatalf("no local term: %s", h.m.status)
	}
	if !strings.HasPrefix(h.m.ed.label, "term · ") {
		t.Fatalf("label %q", h.m.ed.label)
	}
	if title := h.m.ed.title("ctrl+a"); strings.Contains(title, "shell") || h.m.ed.tool() != "term" {
		t.Fatalf("title %q", title)
	}
	tmp := h.m.ed.cleanup
	if tmp == "" || !strings.HasPrefix(filepath.Base(tmp), ".k2-term-") {
		t.Fatalf("cleanup %q", tmp)
	}
	h.typeText("echo KC=$KUBECONFIG NS=$K2_NAMESPACE")
	h.keys("enter")
	h.pump(func() bool { return strings.Contains(h.screen(), "NS=shop") }, "env echo")
	if !strings.Contains(h.screen(), "KC="+tmp) {
		t.Fatalf("KUBECONFIG not pinned:\n%s", h.screen())
	}
	if !strings.Contains(ansi.Strip(h.m.View()), "term · ") {
		t.Fatalf("pane title missing:\n%s", ansi.Strip(h.m.View()))
	}
	h.typeText("exit")
	h.keys("enter")
	h.pump(func() bool { _, err := os.Stat(tmp); return os.IsNotExist(err) }, "temp kubeconfig removed")
}

func TestTermCommand(t *testing.T) {
	t.Setenv("SHELL", "/bin/sh")
	m := newTestModel(t, testEnv(t), nil)
	h := newEdHarness(t, m)
	h.keys(":")
	h.typeText("term")
	h.keys("enter")
	if !h.m.ed.live() || !h.m.ed.local {
		t.Fatalf(":term did not open: %s", h.m.status)
	}
	h.send(tea.KeyMsg{Type: tea.KeyCtrlD})
}
