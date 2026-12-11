package ui

import (
	"strings"
	"testing"

	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func slowDeleteCluster(release chan struct{}) *shell.Fake {
	base := actionCluster()
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if len(r.Args) > 0 && r.Args[0] == "delete" {
			<-release
			return shell.OK("deleted")
		}
		return base.Handler(r)
	}}
}

func startSlowDelete(t *testing.T, m model, pod string) (model, tea.Cmd) {
	t.Helper()
	m = pressSettle(t, selectRow(t, m, pod), "ctrl+d")
	if m.dlg == nil {
		t.Fatal("no delete popup")
	}
	next, cmd := m.Update(key(t, "y"))
	m = next.(model)
	if m.dlg != nil || !m.load.active() || !strings.HasPrefix(m.load.what, "deleting "+pod) {
		t.Fatalf("delete did not start: dlg %v load %q", m.dlg != nil, m.load.what)
	}
	return m, cmd
}

func finishDelete(t *testing.T, m model, cmd tea.Cmd) model {
	t.Helper()
	done := make(chan tea.Msg, 4)
	go func() {
		msg := cmd()
		if b, ok := msg.(tea.BatchMsg); ok {
			for _, c := range b {
				if c != nil {
					done <- c()
				}
			}
			return
		}
		done <- msg
	}()
	for {
		msg := <-done
		if _, ok := msg.(editDoneMsg); ok {
			next, _ := m.Update(msg)
			return next.(model)
		}
	}
}

func showLogLines(t *testing.T, m model, text string) model {
	t.Helper()
	next, _ := m.Update(logsMsg{id: m.logID, pod: logKey(m.logPod, m.vs.logOpts()), text: text, partial: true, stream: true})
	return next.(model)
}

func TestOpenLogsOfNewPodWhileDeleteRuns(t *testing.T) {
	release := make(chan struct{})
	f := slowDeleteCluster(release)
	m := actionModel(t, f)
	m, del := startSlowDelete(t, m, "web-1")

	m = pressSettle(t, selectRow(t, m, "db-0"), "l")
	if m.dlg != nil {
		m = pressSettle(t, m, "enter")
	}
	if m.stage != "logs" || !strings.Contains(m.logPod, "db-0") {
		t.Fatalf("logs of the new pod not opened: stage %q pod %q", m.stage, m.logPod)
	}
	if !m.load.active() {
		t.Fatal("delete indicator lost when opening logs")
	}
	if _, ok := m.streamWanted()[m.logID]; !ok {
		t.Fatal("log stream for the new pod is not wanted while the delete runs")
	}
	m = showLogLines(t, m, "hello from db-0\n")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "hello from db-0") {
		t.Fatalf("logs hidden by the running delete:\n%s", view)
	}
	if !strings.Contains(view, "deleting web-1") {
		t.Fatalf("header lost the deleting indicator:\n%s", view)
	}

	close(release)
	m = finishDelete(t, m, del)
	if m.stage != "logs" || !strings.Contains(m.logPod, "db-0") {
		t.Fatalf("delete completion changed the view: stage %q pod %q", m.stage, m.logPod)
	}
	if m.load.active() {
		t.Fatalf("delete load still active: %q", m.load.what)
	}
	view = ansi.Strip(m.View())
	if !strings.Contains(view, "hello from db-0") || strings.Contains(view, "deleting web-1") {
		t.Fatalf("after delete:\n%s", view)
	}
}

func TestDeleteInFlightKeepsPodsListUsable(t *testing.T) {
	release := make(chan struct{})
	f := slowDeleteCluster(release)
	m := actionModel(t, f)
	m, del := startSlowDelete(t, m, "web-1")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "db-0") || !strings.Contains(view, "deleting web-1") {
		t.Fatalf("pods list during delete:\n%s", view)
	}
	close(release)
	m = finishDelete(t, m, del)
	if m.stage != "workpods" || m.load.active() {
		t.Fatalf("after delete: stage %q load %v", m.stage, m.load.active())
	}
}
