package ui

import (
	"os"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"time"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestPulseFixtureShowsHealthSparkAndDelta(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	m := pulseShotModel(t, shopPulse(), "shop", end)
	plain := ansi.Strip(m.View())
	for _, want := range []string{"Pulses(shop)", "Pods", "Deployments", "▲2", "▼1", "━"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("shop pulse lacks %q:\n%s", want, plain)
		}
	}
	if !strings.ContainsAny(plain, "▁▂▃▄▅▆▇█") {
		t.Fatalf("missing spark or area chart:\n%s", plain)
	}

	all := pulseShotModel(t, allPulse(), "", end)
	allPlain := ansi.Strip(all.View())
	if !strings.Contains(allPlain, "Pulses(all)") || !strings.Contains(allPlain, "▲") {
		t.Fatalf("all-ns pulse:\n%s", allPlain)
	}

	split := pulseShotSplit(t, end)
	splitPlain := ansi.Strip(split.View())
	if !strings.Contains(splitPlain, "Pulses(shop)") || !strings.Contains(splitPlain, "Deploy") {
		t.Fatalf("split pulse:\n%s", splitPlain)
	}

	if dir := os.Getenv("K2_SHOT"); dir != "" {
		for name, model := range map[string]model{
			"k2-pulse.ansi":       m,
			"k2-pulse-all.ansi":   all,
			"k2-pulse-split.ansi": split,
		} {
			if err := os.WriteFile(dir+"/"+name, []byte(model.View()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func clusterPulse(end time.Time) kube.ClusterPulse {
	gi := float64(1024 * 1024 * 1024)
	return kube.ClusterPulse{
		Fetched: true, At: end,
		Version: "v1.29.3",
		Since:   end.Add(-13 * 24 * time.Hour),
		Nodes:   3, NodeReady: 2, NodeNotReady: 1, NodePressure: 1, NodesKnown: true,
		PressureNames: []string{"n2"},
		NotReadyNames: []string{"n3"},
		CPUReq:        4200, CPUUsed: 1800, CPUAlloc: 8000,
		MemReq: 7 * gi, MemUsed: 4 * gi, MemAlloc: 16 * gi,
		Metrics: true, UsageKnown: true, ReqKnown: true, AllocKnown: true,
		WarnHour: 6, WarnTop: "BackOff", WarnNames: []string{"shop/e1", "shop/e2"}, WarnKnown: true,
		RestartsHour: 4, RestartWorst: "shop/web-2", RestartNames: []string{"shop/web-2", "shop/web-1"}, RestartsKnown: true,
		PVCPending: 1, PVCNames: []string{"shop/data"}, PVCKnown: true,
		TLSExpiring: 1, TLSNames: []string{"shop/api-tls"}, TLSCaption: "10d shop/api-tls", TLSKnown: true,
		Readyz: true, ReadyzKnown: true,
		Operators: true, OpKnown: true, OpDegraded: 1, OpNames: []string{"authentication"},
	}
}

func shopPulse() kube.Pulse {
	return kube.Pulse{
		Pods: 12, Ready: 9, Failed: 3, Running: 9,
		Workloads: []kube.WorkloadPulse{
			{Kind: "Deployments", Ready: 2, Total: 3, Desired: 6, Available: 4},
			{Kind: "StatefulSets", Ready: 1, Total: 1, Desired: 1, Available: 1},
			{Kind: "DaemonSets", Ready: 2, Total: 2, Desired: 3, Available: 2},
		},
		JobsDone: 1, JobsFailed: 1, JobsActive: 1,
		PVCBound: 2, PVCPending: 1,
		CronJobs: 2,
		PVs:      4, HPAs: 1, Ingresses: 2, NetPols: 1, SAs: 5,
		CPUUsed: 68, CPUOf: 100,
		MemUsed: 685 * 1024 * 1024, MemOf: 1024 * 1024 * 1024,
		Metrics: true,
	}
}

func allPulse() kube.Pulse {
	p := shopPulse()
	p.Pods, p.Ready, p.Failed, p.Running = 28, 24, 4, 24
	p.Workloads = []kube.WorkloadPulse{
		{Kind: "Deployments", Ready: 5, Total: 7, Desired: 14, Available: 10},
		{Kind: "StatefulSets", Ready: 3, Total: 3, Desired: 6, Available: 6},
		{Kind: "DaemonSets", Ready: 4, Total: 4, Desired: 4, Available: 4},
	}
	p.JobsDone, p.JobsFailed, p.JobsActive = 4, 2, 1
	p.PVCBound, p.PVCPending = 6, 2
	p.CronJobs, p.CronJobFail = 5, 1
	p.PVs, p.HPAs, p.Ingresses, p.NetPols, p.SAs = 9, 3, 5, 4, 14
	p.CPUUsed, p.CPUOf = 142, 200
	p.MemUsed, p.MemOf = 1400*1024*1024, 2*1024*1024*1024
	return p
}

func pulseShotModel(t *testing.T, cur kube.Pulse, ns string, end time.Time) model {
	t.Helper()
	f := appCluster(t)
	m := appModel(t, f)
	m.namespace = ns
	m = open(t, m, "pulse")
	m.pulseLog = nil
	m.pulseHist = nil
	seedPulseHistory(&m, cur, end, ns == "")
	m.pulse = cur
	if !m.pulse.Cluster.Fetched {
		m.pulse.Cluster = clusterPulse(end)
	}
	m.status = pulseTitle(ns) + " · refreshed every " + plural(max(1, m.cfg.UI.RefreshEvery), "second", "seconds")
	m.load = load{}
	key := infoKey(m.kubeconfig, m.context)
	m.cinfoKey = key
	m.setInfo(key, clusterInfo{
		v:      kube.Versions{Client: "v1.31.2", Server: "v1.29.3", Reachable: true},
		done:   true,
		listed: true,
	})
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	return next.(model)
}

func pulseShotSplit(t *testing.T, end time.Time) model {
	t.Helper()
	m := pulseShotModel(t, shopPulse(), "shop", end)
	m = pressSettle(t, m, "ctrl+a", "%")
	m = open(t, m, "deploy")
	next, _ := m.Update(tea.WindowSizeMsg{Width: 140, Height: 40})
	return next.(model)
}

func seedPulseHistory(m *model, cur kube.Pulse, end time.Time, all bool) {
	n := 13
	step := 5 * time.Minute
	startPods := 2
	if all {
		startPods = 8
	}
	for i := 0; i < n; i++ {
		p := cur
		frac := float64(i) / float64(n-1)
		if i == n-1 {
			p.Pods = cur.Pods
		} else {
			goal := cur.Pods - 2
			if goal < startPods {
				goal = startPods
			}
			frac2 := float64(i)
			if n > 2 {
				frac2 /= float64(n - 2)
			}
			p.Pods = startPods + int(frac2*float64(goal-startPods)+0.5)
		}
		if p.Ready > p.Pods {
			p.Ready = p.Pods
		}
		if i < n-1 {
			if p.JobsActive > 0 {
				p.JobsActive--
			}
			p.SAs = cur.SAs + 1
		}
		p.CPUUsed = cur.CPUOf * (0.28 + 0.45*frac)
		if p.CPUUsed > cur.CPUOf {
			p.CPUUsed = cur.CPUOf
		}
		if i == n-1 {
			p.CPUUsed = cur.CPUUsed
		}
		p.MemUsed = cur.MemOf * (0.40 + 0.30*frac)
		if i == n-1 {
			p.MemUsed = cur.MemUsed
		}
		m.notePulseSample(end.Add(-time.Duration(n-1-i)*step), p)
	}
}

func TestPulseClusterRowShot(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	m := pulseShotModel(t, shopPulse(), "shop", end)
	plain := ansi.Strip(m.View())
	for _, want := range []string{"Pulses(shop)", "Nodes", "CPU", "Memory", "warnings 1h", "restarts 1h", "pvc issues", "tls expiry", "10d shop/api-tls", "API", "Operators", "v1.29.3", "BackOff", "13d", "version", "age", "healthy"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("cluster pulse lacks %q:\n%s", want, plain)
		}
	}
	if dir := os.Getenv("K2_SHOT"); dir != "" {
		if err := os.WriteFile(dir+"/k2-pulse-cluster.ansi", []byte(m.View()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func restrictedClusterPulse(end time.Time) kube.ClusterPulse {
	return kube.ClusterPulse{
		Fetched: true, At: end,
		Version:   "v1.29.3",
		Operators: true,
		OpKnown:   false,
	}
}

func TestPulseRestrictedRowRenders(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	p := shopPulse()
	p.Cluster = restrictedClusterPulse(end)
	m := pulseShotModel(t, p, "shop", end)
	plain := ansi.Strip(m.View())
	for _, want := range []string{"Pulses(shop)", "version", "v1.29.3", "Nodes", "Operators", "unknown", "API"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("restricted pulse lacks %q:\n%s", want, plain)
		}
	}
	ids := map[string]bool{}
	for _, tle := range m.pulse.Cluster.Tiles() {
		ids[tle.ID] = true
	}
	if ids["age"] {
		t.Fatal("restricted pulse still has an age tile")
	}
	if !ids["operators"] || !ids["version"] {
		t.Fatalf("restricted tiles %+v", ids)
	}
	for _, width := range []int{80, 100, 140} {
		next, _ := m.Update(tea.WindowSizeMsg{Width: width, Height: 40})
		nm := next.(model)
		view := ansi.Strip(nm.View())
		for i, line := range strings.Split(view, "\n") {
			if lipgloss.Width(line) > width {
				t.Fatalf("width %d line %d is %d: %q", width, i, lipgloss.Width(line), line)
			}
		}
		row := ""
		for _, line := range strings.Split(view, "\n") {
			if strings.Contains(line, "version") && strings.Contains(line, "Nodes") {
				row = line
				break
			}
		}
		if row == "" || strings.Contains(row, "age") {
			t.Fatalf("width %d: hidden age tile or missing version row:\n%s", width, view)
		}
	}
	if dir := os.Getenv("K2_SHOT"); dir != "" {
		full := pulseShotModel(t, shopPulse(), "shop", end)
		narrow, _ := full.Update(tea.WindowSizeMsg{Width: 100, Height: 36})
		for name, model := range map[string]model{
			"k2-pulse-polish-full.ansi":       full,
			"k2-pulse-polish-restricted.ansi": m,
			"k2-pulse-polish-narrow.ansi":     narrow.(model),
		} {
			if err := os.WriteFile(dir+"/"+name, []byte(model.View()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
}
