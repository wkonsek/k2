package ui

import (
	"sort"
	"strings"
	"testing"

	"k2/internal/shell"
)

func TestSanitizeSelectsFinishedPods(t *testing.T) {
	const pods = `{"items":[
	 {"metadata":{"name":"web","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
	  "spec":{"containers":[{"name":"app"}]},"status":{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}},
	 {"metadata":{"name":"done","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
	  "spec":{"containers":[{"name":"job"}]},"status":{"phase":"Succeeded","containerStatuses":[{"state":{"terminated":{"reason":"Completed"}}}]}},
	 {"metadata":{"name":"dead","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
	  "spec":{"containers":[{"name":"job"}]},"status":{"phase":"Failed"}},
	 {"metadata":{"name":"tossed","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
	  "status":{"phase":"Failed","reason":"Evicted"}},
	 {"metadata":{"name":"crash","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
	  "spec":{"containers":[{"name":"app"}]},"status":{"phase":"Running","containerStatuses":[{"ready":false,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}}
	]}`
	var deleted []string
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		joined := strings.Join(r.Args, " ")
		switch {
		case strings.HasPrefix(joined, "get pods"):
			return shell.OK(pods)
		case strings.HasPrefix(joined, "delete pod"):
			deleted = append(deleted, joined)
			return shell.OK("deleted")
		}
		return shell.Fail(1, "not in this test: "+joined)
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "dev", "shop"
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	if m.stage != "workpods" || len(m.content.Items()) != 5 {
		t.Fatalf("stage %q items %d", m.stage, len(m.content.Items()))
	}
	refs := m.sanitizablePods()
	var names []string
	for _, r := range refs {
		names = append(names, r.name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != "dead,done,tossed" {
		t.Fatalf("selected %q", names)
	}

	m = pressSettle(t, m, "u")
	if m.dlg == nil || !m.dlg.danger || !strings.Contains(m.dlg.ask, "3") {
		t.Fatalf("confirm %+v", m.dlg)
	}
	view := ""
	if m.dlg != nil {
		view = strings.Join(m.dlg.details, " ")
	}
	for _, name := range []string{"done", "dead", "tossed"} {
		if !strings.Contains(view, name) {
			t.Fatalf("confirm missing %s: %q", name, view)
		}
	}
	if strings.Contains(view, "crash") || strings.Contains(view, "web") {
		t.Fatalf("confirm included live pods: %q", view)
	}

	m = pressSettle(t, m, "y")
	if m.dlg != nil {
		t.Fatalf("dialog still open")
	}
	if len(deleted) != 1 || !strings.Contains(deleted[0], "done") || !strings.Contains(deleted[0], "dead") || !strings.Contains(deleted[0], "tossed") {
		t.Fatalf("deleted %v", deleted)
	}
	if strings.Contains(strings.Join(deleted, " "), "crash") {
		t.Fatalf("deleted a live pod: %v", deleted)
	}

	ro := newTestModel(t, testEnv(t), f)
	ro.kubeconfig, ro.context, ro.namespace = "/kc", "dev", "shop"
	ro.readOnly = true
	next, cmd = ro.openPods()
	ro = settle(t, next.(model), cmd)
	ro = pressSettle(t, ro, "u")
	if ro.dlg != nil {
		t.Fatal("sanitize should be blocked in read-only")
	}
}
