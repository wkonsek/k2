package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"k2/internal/kube"
)

func writeKindKubeconfigs(t *testing.T, names ...string) {
	t.Helper()
	home := os.Getenv("HOME")
	if err := os.MkdirAll(filepath.Join(home, ".kube"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range names {
		path := kube.KindKubeconfig(name, home)
		if err := os.WriteFile(path, []byte("apiVersion: v1\nkind: Config\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func batchCmds(cmds ...tea.Cmd) tea.Cmd {
	if len(cmds) == 0 {
		return nil
	}
	return tea.Batch(cmds...)
}

func focusAwayFromKind(t *testing.T, m model) model {
	t.Helper()
	m = press(t, m, "ctrl+a", "v")
	next, cmd := m.goHome()
	m = settle(t, next.(model), cmd)
	if m.stage != "nav" {
		t.Fatalf("focused stage %s", m.stage)
	}
	found := false
	for i, p := range m.panes {
		if i != m.focus && (p.stage == "kind" || p.stage == "kindlog") && len(p.vs.kindNames) > 0 {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("kind pane is not visible and unfocused")
	}
	return m
}

func TestUnfocusedKindPaneRefreshesOnTick(t *testing.T) {
	withKindCLIs(t)
	f := kindFake(t, []string{"k2"})
	m := appModel(t, f)
	writeKindKubeconfigs(t, "k2")
	m.kubeconfig, m.context = kube.KindKubeconfig("k2", os.Getenv("HOME")), kube.KindContext("k2")
	m = open(t, m, "kind")
	if m.kindPods["k2"].Label() != "14" {
		t.Fatalf("initial kind pods %+v", m.kindPods["k2"])
	}
	m.kindPods = map[string]kube.KindPods{"k2": {Running: 27, Total: 28, OK: true}}
	m = focusAwayFromKind(t, m)
	if got := ansi.Strip(m.View()); !strings.Contains(got, "pods 27/28") {
		t.Fatalf("stale kind card missing:\n%s", got)
	}
	m.kindUsageBusy, m.kindCatalogBusy, m.kindPodsBusy, m.kindProxyUseBusy = false, false, false, false
	m.kindExtrasAt = time.Time{}
	m = settle(t, m, m.kindExtrasCmds())
	if m.kindPods["k2"].Label() != "14" {
		t.Fatalf("unfocused kind pods %+v", m.kindPods["k2"])
	}
	if got := ansi.Strip(m.View()); !strings.Contains(got, "pods 14") || strings.Contains(got, "pods 27/28") {
		t.Fatalf("kind card did not refresh in the unfocused pane:\n%s", got)
	}
}

func TestUnfocusedHomePaneRefreshesOnTick(t *testing.T) {
	f := appCluster(t)
	m := appModel(t, f)
	key := homeStatKey(m.kubeconfig, m.context, m.namespace)
	m.setHomeStat(key, homeStat{pods: 27, ready: 27, nodes: 1, nodeReady: 1, havePods: true, haveNodes: true, at: now().Add(-time.Hour)})
	m = press(t, m, "ctrl+a", "v")
	m = open(t, m, "pods")
	found := false
	for i, p := range m.panes {
		if i != m.focus && p.stage == "nav" {
			found = true
			break
		}
	}
	if !found || m.stage == "nav" {
		t.Fatalf("home pane is not visible and unfocused (stage=%s)", m.stage)
	}
	m = settle(t, m, batchCmds(m.homeStatsCmds()...))
	st := m.homeStats[key]
	if !st.havePods || st.pods == 27 {
		t.Fatalf("unfocused home stats not refreshed: %+v", st)
	}
	if got := ansi.Strip(m.View()); strings.Contains(got, "27") && !strings.Contains(got, strconv.Itoa(st.pods)) {
		t.Fatalf("home tiles did not refresh in the unfocused pane (pods=%d):\n%s", st.pods, got)
	}
}

func TestVisiblePanesRefreshAfterAction(t *testing.T) {
	withKindCLIs(t)
	f := kindFake(t, []string{"k2"})
	m := appModel(t, f)
	writeKindKubeconfigs(t, "k2")
	m.kubeconfig, m.context = kube.KindKubeconfig("k2", os.Getenv("HOME")), kube.KindContext("k2")
	m = open(t, m, "kind")
	if m.kindPods["k2"].Label() != "14" {
		t.Fatalf("initial kind pods %+v", m.kindPods["k2"])
	}
	m.kindPods = map[string]kube.KindPods{"k2": {Running: 27, Total: 28, OK: true}}
	m = focusAwayFromKind(t, m)
	key := homeStatKey(m.kubeconfig, m.context, m.namespace)
	m.setHomeStat(key, homeStat{pods: 27, ready: 27, havePods: true, at: now()})
	m.kindUsageBusy, m.kindCatalogBusy, m.kindPodsBusy, m.kindProxyUseBusy = false, false, false, false
	next, cmd := m.Update(editDoneMsg{what: "deleted 2 objects"})
	m = settle(t, next.(model), cmd)
	if m.kindPods["k2"].Label() != "14" {
		t.Fatalf("kind after action %+v", m.kindPods["k2"])
	}
	if got := ansi.Strip(m.View()); !strings.Contains(got, "pods 14") {
		t.Fatalf("kind card after action:\n%s", got)
	}
	st := m.homeStats[key]
	if !st.havePods || st.pods == 27 {
		t.Fatalf("home stats after action: %+v", st)
	}
}
