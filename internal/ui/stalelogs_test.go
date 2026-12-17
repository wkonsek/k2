package ui

import (
	"slices"
	"strings"
	"testing"
	"time"

	"k2/internal/shell"

	"github.com/charmbracelet/x/ansi"
)

func podLogCluster() *shell.Fake {
	inner := actionCluster()
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if len(r.Args) < 2 || r.Args[0] != "logs" {
			return inner.Handler(r)
		}
		pod := r.Args[1]
		out := []string{pod + " says one", pod + " says two"}
		if !slices.Contains(r.Args, "-f") {
			return shell.OK(strings.Join(out, "\n") + "\n")
		}
		for i, l := range out {
			r.OnLine(feedBase.Add(time.Duration(i)*time.Millisecond).Format(time.RFC3339Nano) + " " + l)
		}
		<-r.Ctx.Done()
		return shell.Fail(137, "killed")
	}}
}

func screenSays(d *driver) []string {
	var says []string
	for _, l := range strings.Split(ansi.Strip(d.m.View()), "\n") {
		if strings.Contains(l, " says ") {
			says = append(says, strings.TrimSpace(strings.Trim(l, "┃│ ")))
		}
	}
	return says
}

func TestLogsOfAnotherPodDoNotKeepOldLines(t *testing.T) {
	m := actionModel(t, podLogCluster())
	m.height, m.width = 30, 120
	d := newDriver(t, m)
	for _, pod := range []string{"db-0", "cache-0", "db-0"} {
		d.m = selectRow(t, d.m, pod)
		d.press("l")
		d.until(pod+" logs", func() bool { return strings.Contains(d.m.logText, pod+" says two") })
		d.idle(100)
		want := []string{"1 " + pod + " says one", "2 " + pod + " says two"}
		if got := screenSays(d); !slices.Equal(got, want) {
			t.Fatalf("logs of %s show %q, want %q", pod, got, want)
		}
		d.press("q")
		d.idle(50)
	}
}

func TestPatchLogVisNeedsTheCachedText(t *testing.T) {
	m := actionModel(t, podLogCluster())
	m = showLog(m, "old one\nold two\n")
	m.vs.logPrev = false
	_ = m.View()
	if m.vis[m.logID] == nil {
		t.Fatal("no cache to test")
	}
	m.patchLogVis(m.logID, "", "new one\n", 0, "new one\n")
	if m.vis[m.logID] != nil {
		t.Fatal("cache of another text was patched")
	}
	m.logText = "new one\n"
	if strings.Contains(ansi.Strip(m.View()), "old one") {
		t.Fatal("old lines still drawn")
	}
}
