package ui

import (
	"strings"
	"testing"

	"k2/internal/shell"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func allPodsJSON() string {
	return `{"items":[
 {"metadata":{"name":"coredns-a","namespace":"kube-system","creationTimestamp":"2026-10-01T10:00:00Z"},
  "spec":{"nodeName":"node-a"},
  "status":{"phase":"Running","podIP":"10.0.0.2","containerStatuses":[{"ready":true,"restartCount":0,"state":{}}]}},
 {"metadata":{"name":"coredns-b","namespace":"kube-system","creationTimestamp":"2026-10-01T10:00:00Z"},
  "spec":{"nodeName":"node-a"},
  "status":{"phase":"Running","podIP":"10.0.0.3","containerStatuses":[{"ready":true,"restartCount":0,"state":{}}]}},
 {"metadata":{"name":"web-1","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{"nodeName":"node-a"},
  "status":{"phase":"Running","podIP":"10.0.0.7","containerStatuses":[
    {"ready":true,"restartCount":2,"state":{}},
    {"ready":false,"restartCount":1,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}},
 {"metadata":{"name":"api-0","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{"nodeName":"node-b"},
  "status":{"phase":"Running","podIP":"10.0.0.8","containerStatuses":[{"ready":true,"restartCount":0,"state":{}}]}}
]}`
}

func allPodsCluster() *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		if strings.Contains(line, "get pods") {
			return shell.OK(allPodsJSON())
		}
		return shell.OK("")
	}}
}

func openAllPods(t *testing.T) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), allPodsCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", ""
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	if m.stage != "workpods" {
		t.Fatalf("stage %s", m.stage)
	}
	return m
}

func TestMarkedRowsKeepColumnAlignment(t *testing.T) {
	m := openAllPods(t)
	plain0 := ansi.Strip(m.View())
	ns0 := strings.Index(plain0, "kube-system")
	if ns0 < 0 {
		t.Fatalf("no kube-system before marks:\n%s", plain0)
	}
	m = press(t, m, " ", " ", " ")
	if len(m.vs.marks) != 3 {
		t.Fatalf("marks %d", len(m.vs.marks))
	}
	view := m.View()
	plain := ansi.Strip(view)
	if strings.Contains(plain, markSquare+" kube-system") || strings.Contains(plain, markSquare+" shop") {
		t.Fatalf("left marker shifted a name:\n%s", plain)
	}
	var nsCols []int
	for _, line := range strings.Split(plain, "\n") {
		for _, ns := range []string{"kube-system", "shop"} {
			if i := strings.Index(line, ns); i >= 0 && strings.Contains(line, "Running") || strings.Contains(line, "CrashLoop") {
				if strings.Contains(line, ns) && (strings.Contains(line, "Running") || strings.Contains(line, "CrashLoop")) {
					nsCols = append(nsCols, ansi.StringWidth(line[:i]))
				}
			}
		}
	}
	if len(nsCols) < 4 {
		t.Fatalf("expected 4 data rows, got %d:\n%s", len(nsCols), plain)
	}
	for _, c := range nsCols[1:] {
		if c != nsCols[0] {
			t.Fatalf("NAMESPACE columns shifted %v:\n%s", nsCols, plain)
		}
	}
	marked, unmarked := 0, 0
	for _, line := range strings.Split(plain, "\n") {
		if !strings.Contains(line, "Running") && !strings.Contains(line, "CrashLoop") {
			continue
		}
		if strings.Contains(line, markSquare) {
			marked++
		} else {
			unmarked++
		}
	}
	if marked != 3 || unmarked != 1 {
		t.Fatalf("name markers: marked %d unmarked %d:\n%s", marked, unmarked, plain)
	}
	for _, want := range []string{"coredns-a " + markSquare, "coredns-b " + markSquare, "api-0 " + markSquare} {
		if !strings.Contains(plain, want) {
			t.Fatalf("missing %q after name:\n%s", want, plain)
		}
	}
	for _, line := range strings.Split(plain, "\n") {
		if !strings.Contains(line, "coredns-a") {
			continue
		}
		if strings.Index(line, markSquare) > strings.Index(line, "1/1") {
			t.Fatalf("marker was not in NAME column:\n%s", line)
		}
	}
	readyCol := func(s string) int {
		for _, line := range strings.Split(s, "\n") {
			if i := strings.Index(line, "1/1"); i >= 0 {
				return ansi.StringWidth(line[:i])
			}
		}
		return -1
	}
	if r0, r1 := readyCol(plain0), readyCol(plain); r0 < 0 || r0 != r1 {
		t.Fatalf("READY column shifted %d -> %d:\n%s", r0, r1, plain)
	}
}

func TestMarkedLongNameTruncatesAndKeepsAlignment(t *testing.T) {
	heads := []string{"NAME", "READY", "STATUS", "AGE"}
	widths := []int{12, 5, 7, 4}
	_, plainUnmarked := paintRowMarked([]string{"very-long-kafka-pod-0", "1/1", "Running", "2d"}, widths, heads, 2, 0, -1, 3, nil, false)
	_, plainMarked := paintRowMarked([]string{"very-long-kafka-pod-0", "1/1", "Running", "2d"}, widths, heads, 2, 0, -1, 3, nil, true)
	if !strings.Contains(plainMarked, "… "+markSquare) {
		t.Fatalf("marked long name not truncated with marker: %q", plainMarked)
	}
	if ansi.StringWidth(plainUnmarked[:strings.Index(plainUnmarked, "1/1")]) != ansi.StringWidth(plainMarked[:strings.Index(plainMarked, "1/1")]) {
		t.Fatalf("columns shifted on truncated marked row:\n%q\n%q", plainUnmarked, plainMarked)
	}
	if ansi.StringWidth(plainUnmarked) != ansi.StringWidth(plainMarked) {
		t.Fatalf("row width changed %d -> %d", ansi.StringWidth(plainUnmarked), ansi.StringWidth(plainMarked))
	}
}

func TestCursorOnSelectedShowsTintAndMarker(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	m := openAllPods(t)
	m = press(t, m, " ", "up")
	if len(m.vs.marks) != 1 {
		t.Fatalf("marks %d", len(m.vs.marks))
	}
	view := m.View()
	plain := ansi.Strip(view)
	if !strings.Contains(plain, markSquare) {
		t.Fatalf("missing right marker:\n%s", plain)
	}
	tint := string(rowMarkTint())
	if tint != "" && !strings.Contains(view, "48;2;") && !strings.Contains(view, "48;") {
		t.Fatalf("selected row missing background tint")
	}
}
