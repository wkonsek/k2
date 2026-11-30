package ui

import (
	"strings"
	"sync"
	"testing"
	"time"

	"k2/internal/shell"
)

func TestFetchKindChartVersionsIncludesIstioAndPrometheus(t *testing.T) {
	withHelmCLI(t)
	f := kindFake(t, nil)
	m := appModel(t, f)
	cmd := m.fetchKindChartVersions(1, []string{"istio", "kube-prometheus-stack", "metallb"})
	if cmd == nil {
		t.Fatal("no fetch")
	}
	msg, ok := cmd().(kindChartVersMsg)
	if !ok {
		t.Fatalf("msg %T", cmd())
	}
	if msg.newest["istio"] != "1.24.0" {
		t.Fatalf("istio newest %q in %v", msg.newest["istio"], msg.newest)
	}
	if msg.newest["kube-prometheus-stack"] != "70.0.0" {
		t.Fatalf("prometheus newest %q in %v", msg.newest["kube-prometheus-stack"], msg.newest)
	}
	if msg.newest["metallb"] != "0.15.2" {
		t.Fatalf("metallb newest %q in %v", msg.newest["metallb"], msg.newest)
	}
	var istiod bool
	for _, c := range helmCalls(f) {
		if strings.Contains(c, "search repo") && strings.Contains(c, "istio/istiod") {
			istiod = true
		}
		if strings.Contains(c, "search repo") && strings.HasSuffix(strings.Fields(c + " ")[2], "istio") && !strings.Contains(c, "istio/") {
			t.Fatalf("searched group ref %q", c)
		}
	}
	if !istiod {
		t.Fatalf("istio lookup should use istiod: %v", helmCalls(f))
	}
}

func TestFetchKindChartVersionsIsolatesSlowRepos(t *testing.T) {
	withHelmCLI(t)
	old := helmRepoTimeout
	helmRepoTimeout = 80 * time.Millisecond
	t.Cleanup(func() { helmRepoTimeout = old })

	base := kindFake(t, nil)
	parent := base.Handler
	var mu sync.Mutex
	var slowHits int
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		line := strings.Join(r.Args, " ")
		if r.Name == "helm" && strings.HasPrefix(line, "search repo") && strings.Contains(line, "prometheus-community") {
			mu.Lock()
			slowHits++
			mu.Unlock()
			if r.Ctx != nil {
				select {
				case <-time.After(400 * time.Millisecond):
				case <-r.Ctx.Done():
					return shell.Result{Err: r.Ctx.Err()}
				}
			} else {
				time.Sleep(400 * time.Millisecond)
			}
			return shell.OK(helmSearchReply(line))
		}
		return parent(r)
	}}
	m := appModel(t, f)
	cmd := m.fetchKindChartVersions(7, []string{"istio", "kube-prometheus-stack", "metallb"})
	msg := cmd().(kindChartVersMsg)
	if msg.newest["istio"] != "1.24.0" || msg.newest["metallb"] != "0.15.2" {
		t.Fatalf("slow repo blocked others: %v", msg.newest)
	}
	if msg.newest["kube-prometheus-stack"] != "" {
		t.Fatalf("timed-out prometheus should be unknown: %v", msg.newest)
	}
	mu.Lock()
	n := slowHits
	mu.Unlock()
	if n == 0 {
		t.Fatal("prometheus search not attempted")
	}
}
