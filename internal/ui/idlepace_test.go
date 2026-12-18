package ui

import (
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"k2/internal/forward"
	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
)

func TestHomeStatsBacksOffOnFailure(t *testing.T) {
	var calls int32
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		atomic.AddInt32(&calls, 1)
		return shell.Fail(1, "error: You must be logged in to the server (Unauthorized)")
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context, m.namespace = "/kc", "orchard-lab", "shop"
	m.stage = "nav"

	cmds := m.homeStatsCmds()
	if len(cmds) != 1 {
		t.Fatalf("initial cmds %d, want 1", len(cmds))
	}
	m = settle(t, m, cmds[0])
	afterFirst := atomic.LoadInt32(&calls)
	if afterFirst == 0 {
		t.Fatal("expected initial homeStats calls")
	}
	if got := m.homeStatsCmds(); len(got) != 0 {
		t.Fatalf("retried immediately after failure: %d cmds", len(got))
	}
	if atomic.LoadInt32(&calls) != afterFirst {
		t.Fatalf("extra calls %d -> %d", afterFirst, atomic.LoadInt32(&calls))
	}
}

func TestClusterInfoListedNoServerBacksOff(t *testing.T) {
	var calls int32
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		args := strings.Join(r.Args, " ")
		if strings.HasPrefix(args, "version -o json") {
			atomic.AddInt32(&calls, 1)
			res := shell.Fail(1, "")
			res.Stdout = []byte(`{"clientVersion": {"gitVersion": "v1.32.0"}}`)
			res.Stderr = []byte("error: forbidden")
			return res
		}
		return shell.Fail(1, "forbidden")
	}}
	m := newTestModel(t, testEnv(t), f)
	m.kubeconfig, m.context = "/kc", "orchard-lab"
	m = tickOnce(t, m)
	m.noteClusterListed("/kc", "orchard-lab")
	m = tickOnce(t, m)
	afterRetry := atomic.LoadInt32(&calls)
	m = tickOnce(t, m)
	m = tickOnce(t, m)
	if got := atomic.LoadInt32(&calls); got != afterRetry {
		t.Fatalf("listed without server retried every tick: %d -> %d", afterRetry, got)
	}
}

func TestIdleTickSkipsViewWhenNothingChanged(t *testing.T) {
	m := actionModel(t, actionCluster())
	m.stage = "nav"
	m.refit()
	_ = m.View()
	m.pace = &dragPace{frame: m.View()}

	next, _ := m.Update(tickMsg(time.Now()))
	mm := next.(model)
	if !mm.skipView {
		t.Fatal("unchanged home tick did not skip View")
	}

	m.stage = "workpods"
	m.forwards = []forward.Forward{
		{Local: "8080", Remote: "8080", Namespace: "shop", Pod: "very-long-payment-worker-deployment-7f8b9c-01"},
	}
	m.tickerSeq = 1
	m.ticker = 1
	next, _ = m.Update(marqueeMsg{seq: 1})
	if !next.(model).skipView {
		t.Fatal("paused marquee tick did not skip View")
	}

	m.sel.drag = true
	m.twinkleSeq = 1
	next, _ = m.Update(twinkleMsg{seq: 1})
	if !next.(model).skipView {
		t.Fatal("twinkle during drag did not skip View")
	}
}

func TestSplitMouseMotionRespectsDragPace(t *testing.T) {
	m := busyMlogModel(t)
	ox, oy, _, _ := m.contentOrigin(m.logID)
	m, _ = update(m, tea.MouseMsg{X: ox + 12, Y: oy + 2, Button: tea.MouseButtonLeft, Action: tea.MouseActionPress})
	_ = m.View()
	m, _ = update(m, motion(ox+20, oy+3))
	holdPace(m)

	m, _ = update(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("["), Alt: true})
	if !m.skipView {
		t.Fatal("buffered alt+[ did not skip View")
	}
	m, _ = update(m, runes("<32;30;12M"))
	if m.sel.by != 3 {
		t.Fatalf("split motion bypassed drag pace: by=%d", m.sel.by)
	}
	if !m.skipView {
		t.Fatal("paced split motion did not skip View")
	}
}
