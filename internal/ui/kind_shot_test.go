package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestKindFixtureShowsPulseStyleCards(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 4, 9, 20, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	m := kindShotClusters(t)
	plain := ansi.Strip(m.View())
	for _, want := range []string{
		"k2", "dev", "lab",
		"control-plane", "workers", "pods",
		"nodes 2/2", "nodes 1/2", "nodes 0/1",
		"pods 14", "pods 12/14",
		"running", "stopped",
		"v1.33.1",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("kind view lacks %q:\n%s", want, plain)
		}
	}
	if !strings.ContainsAny(plain, "┌┐└┘│") && !strings.ContainsAny(plain, "╭╮╰╯") {
		if !strings.Contains(plain, "│") {
			t.Fatalf("missing thin digits:\n%s", plain)
		}
	}
	if !strings.ContainsAny(plain, "━─") {
		t.Fatalf("missing health bar:\n%s", plain)
	}
	if !strings.Contains(plain, "⬢ active") {
		t.Fatalf("selected running cluster should be marked active:\n%s", plain)
	}
	writeKindShot(t, "k2-kind.ansi", m)

	deploy := kindShotDeploy(t)
	dplain := ansi.Strip(deploy.View())
	for _, want := range []string{"deploying", "19s", "creating cluster", "registry cache", "starting", "Waiting ≤ 5m0s for control-plane = Ready", "control-plane", "workers", "pods"} {
		if !strings.Contains(dplain, want) {
			t.Fatalf("deploy card lacks %q:\n%s", want, dplain)
		}
	}
	writeKindShot(t, "k2-kind-deploy.ansi", deploy)

	split := kindShotSplit(t)
	splain := ansi.Strip(split.View())
	if !strings.Contains(splain, "stopped") || !strings.Contains(splain, "pods 12/14") {
		t.Fatalf("split kind:\n%s", splain)
	}
	writeKindShot(t, "k2-kind-split.ansi", split)
}

func writeKindShot(t *testing.T, name string, m model) {
	t.Helper()
	dir := os.Getenv("K2_SHOT")
	if dir == "" {
		return
	}
	if err := os.WriteFile(dir+"/"+name, []byte(m.View()), 0o644); err != nil {
		t.Fatal(err)
	}
}

func kindShotClusters(t *testing.T) model {
	t.Helper()
	return kindShotModel(t, false, 48)
}

func kindShotDeploy(t *testing.T) model {
	t.Helper()
	return kindShotModel(t, true, 48)
}

func kindShotSplit(t *testing.T) model {
	t.Helper()
	m := kindShotModel(t, false, 48)
	m = pressSettle(t, m, "ctrl+a", "%")
	m = open(t, m, "pods")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 48})
	return next.(model)
}

func kindShotModel(t *testing.T, deploy bool, height int) model {
	t.Helper()
	withKindCLIs(t)
	f := kindFake(t, []string{"k2", "dev", "lab"})
	m := appModel(t, f)
	home := os.Getenv("HOME")
	if err := os.MkdirAll(filepath.Join(home, ".kube"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"k2", "dev", "lab"} {
		path := kube.KindKubeconfig(name, home)
		if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: Config\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m.kubeconfig, m.context = kube.KindKubeconfig("k2", home), "kind-k2"
	m = open(t, m, "kind")
	m.vs.kindNames = []string{"k2", "dev", "lab"}
	m.vs.kindNodes = map[string]kube.KindNodes{
		"k2":  {Planes: 1, Workers: 1, Running: 2, Total: 2, Version: "v1.33.1", Uptime: "up 2h"},
		"dev": {Planes: 1, Workers: 1, Running: 1, Total: 2, Version: "v1.33.1", Uptime: "up 4h"},
		"lab": {Planes: 1, Workers: 0, Running: 0, Total: 1, Version: "v1.33.1"},
	}
	m.kindPods = map[string]kube.KindPods{
		"k2":  {Running: 14, Total: 14, OK: true},
		"dev": {Running: 12, Total: 14, OK: true},
	}
	m.kindUsage = map[string]kube.KindUsage{
		"k2":  {CPU: 4.2, MemUsed: 1503238554, MemPct: 17.5, OK: true},
		"dev": {CPU: 18, MemUsed: 2800000000, MemPct: 35, OK: true},
	}
	m.kindCatalog = map[string][]string{
		"k2":  {"metallb", "sealed-secrets"},
		"dev": {"metallb"},
	}
	if deploy {
		m.kindJobs = map[string]*kindJob{"k2": {
			name: "k2", status: "deploying", step: "creating cluster", cacheStart: "starting",
			last: "Waiting ≤ 5m0s for control-plane = Ready", started: now().Add(-19 * time.Second),
			create: true, op: kindOp{name: "k2", cache: true},
		}}
		m.vs.kindNodes["k2"] = kube.KindNodes{Planes: 1, Workers: 1, Total: 2, Version: "v1.33.1"}
		m.kindPods["k2"] = kube.KindPods{}
		m.kindUsage["k2"] = kube.KindUsage{}
		m.kindCatalog["k2"] = nil
	}
	if path, ok := m.kindKubeconfigFor("k2"); ok {
		m.kubeconfig = path
		m.context = kube.KindContext("k2")
	}
	m = selectKindTile(t, m, "k2")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: height})
	m = next.(model)
	if path, ok := m.kindKubeconfigFor("k2"); ok {
		m.kubeconfig = path
		m.context = kube.KindContext("k2")
	}
	return m
}
