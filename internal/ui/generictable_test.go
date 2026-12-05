package ui

import (
	"strings"
	"testing"

	"k2/internal/shell"

	"github.com/charmbracelet/x/ansi"
)

const widgetJSON = `{"items":[{"metadata":{"name":"demo","namespace":"cluster1","creationTimestamp":"2026-12-05T03:10:00Z"}}]}`

const widgetTable = `NAMESPACE   NAME   AGE
cluster1    demo   7m50s
`

func widgetCluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		if r.Name != "kubectl" || !strings.Contains(line, "get widgets") {
			return shell.Fail(1, "not in this test: "+line)
		}
		if strings.Contains(line, "-o json") {
			return shell.OK(widgetJSON)
		}
		return shell.OK(widgetTable)
	}}
}

func openWidgetsAllNS(t *testing.T) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), widgetCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", ""
	m.width, m.height = 120, 28
	next, cmd := m.openResource("widgets")
	m = settle(t, next.(model), cmd)
	if m.stage != "res" || len(m.content.Items()) != 1 {
		t.Fatalf("stage %s items %d status %q", m.stage, len(m.content.Items()), m.status)
	}
	return m
}

func TestGenericAllNamespacesTableLooksLikeNormalViews(t *testing.T) {
	m := openWidgetsAllNS(t)
	m.content.SetShowTitle(true)
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "all/widgets") {
		t.Fatalf("title missing all/widgets:\n%s", view)
	}
	if !strings.Contains(view, "cluster1") || !strings.Contains(view, "demo") {
		t.Fatalf("row missing:\n%s", view)
	}
	if n := strings.Count(view, "NAMESPACE"); n != 1 {
		t.Fatalf("NAMESPACE header count %d, want 1:\n%s", n, view)
	}
	if m.content.ShowPagination() {
		t.Fatalf("pager on a 1-row list: pages=%d per=%d", m.content.Paginator.TotalPages, m.content.Paginator.PerPage)
	}
	for _, line := range strings.Split(view, "\n") {
		if !strings.Contains(line, "┃") {
			continue
		}
		if strings.Contains(line, "…") {
			t.Fatalf("overflow ellipsis in generic pane:\n%s", line)
		}
	}
}
