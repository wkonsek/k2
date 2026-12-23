package ui

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"k2/internal/shell"
)

const pctPods = `{"items":[
 {"metadata":{"name":"web-1","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},
  "spec":{"nodeName":"n","containers":[
    {"name":"app","resources":{"requests":{"cpu":"100m","memory":"32Mi"},"limits":{"cpu":"200m","memory":"64Mi"}}},
    {"name":"side","resources":{"requests":{"cpu":"100m","memory":"32Mi"},"limits":{"cpu":"300m","memory":"64Mi"}}}]},
  "status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0,"state":{}},{"ready":true,"restartCount":0,"state":{}}]}},
 {"metadata":{"name":"cache-0","namespace":"shop","creationTimestamp":"2026-10-21T10:00:00Z"},
  "spec":{"nodeName":"n","containers":[{"name":"redis"}]},
  "status":{"phase":"Running","containerStatuses":[{"ready":true,"restartCount":0,"state":{}}]}}
]}`

func TestPodUsagePercent(t *testing.T) {
	var n int32
	var args []string
	f := metricsCluster("web-1   480m   40Mi\ncache-0   5m   8Mi\n", &n, &args)
	h := f.Handler
	f.Handler = func(r shell.Request) shell.Result {
		if len(r.Args) > 1 && r.Args[0] == "get" && r.Args[1] == "pods" {
			return shell.OK(pctPods)
		}
		return h(r)
	}
	m := tickOnce(t, actionModel(t, f))
	want := map[string]map[string]string{
		"web-1":   {"%CPU/R": "240", "%MEM/R": "63"},
		"cache-0": {"%CPU/R": "n/a", "%MEM/R": "n/a"},
	}
	for id, cols := range want {
		for col, v := range cols {
			c, it := cellOf(t, m, id, col)
			if c != v {
				t.Fatalf("%s %s = %q, want %q", id, col, c, v)
			}
			i := indexOf(it.heads, col)
			if v == "n/a" && it.tones[i] != toneMuted {
				t.Fatalf("%s %s tone %v", id, col, it.tones[i])
			}
		}
	}
	for col, want := range map[string]tone{"%CPU/R": toneWarn, "%MEM/R": toneNormal} {
		_, it := cellOf(t, m, "web-1", col)
		if it.tones[indexOf(it.heads, col)] != want {
			t.Fatalf("web-1 %s tone %v", col, it.tones)
		}
	}
	for _, c := range []struct {
		p    int
		want string
	}{{24, "  24% "}, {181, " 181% "}, {12345, ">999% "}} {
		if got := ansi.Strip(pctBar(c.p, toneOK, 6)); got != c.want {
			t.Fatalf("pctBar(%d) = %q, want %q", c.p, got, c.want)
		}
	}
}
