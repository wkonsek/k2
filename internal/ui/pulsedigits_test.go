package ui

import (
	"strings"
	"testing"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/lipgloss"
)

func TestPulseNumberGlyphs(t *testing.T) {
	for n := 0; n <= 9; n++ {
		live, ghost := pulseCountGlyphs(n)
		if len(live) != 3 || len(ghost) != 3 {
			t.Fatalf("%d: rows live %d ghost %d", n, len(live), len(ghost))
		}
		if lipgloss.Width(ghost[0]) < 3 || !strings.Contains(ghost[0], "┌") {
			t.Fatalf("%d: ghost %q", n, ghost)
		}
		if n == 0 && strings.TrimSpace(strings.Join(live, "")) != "" {
			t.Fatalf("zero should be ghost only: %q", live)
		}
		if n > 0 && strings.TrimSpace(strings.Join(live, "")) == "" {
			t.Fatalf("%d missing live digits: %q", n, live)
		}
		w := lipgloss.Width(ghost[0])
		for i, line := range ghost {
			if lipgloss.Width(line) != w {
				t.Fatalf("%d ghost row %d width %d want %d (%q)", n, i, lipgloss.Width(line), w, line)
			}
		}
	}
	live, ghost := pulseCountGlyphs(10)
	if lipgloss.Width(live[0]+ghost[0]) < 9 {
		t.Fatalf("10 too narrow: %q %q", live[0], ghost[0])
	}
	if !strings.Contains(strings.Join(pulseNumber(8, 3), "\n"), "┌") {
		t.Fatalf("missing box drawing: %q", pulseNumber(8, 3))
	}
}

func TestPulseLayoutFillsWidth(t *testing.T) {
	p := kube.Pulse{
		Pods: 12, Running: 12, Failed: 3,
		Workloads: []kube.WorkloadPulse{{Kind: "Deployments", Ready: 2, Total: 3}, {Kind: "StatefulSets", Ready: 1, Total: 1}, {Kind: "DaemonSets"}},
		JobsDone:  1, JobsFailed: 1, PVCBound: 2, PVCPending: 1, PVs: 4, HPAs: 1, Ingresses: 2, NetPols: 1, SAs: 3,
	}
	for _, width := range []int{40, 60, 80, 100, 140} {
		height := 24
		if width < 60 {
			height = 16
		}
		lines, cols := layoutPulseTiles(p.Tiles(true), width, height, 0)
		if cols < 1 || len(lines) == 0 {
			t.Fatalf("width %d: empty cols=%d lines=%d", width, cols, len(lines))
		}
		if width >= 80 && cols != 4 {
			t.Fatalf("width %d: cols %d, want 4", width, cols)
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w != width {
				t.Fatalf("width %d line %d is %d: %q", width, i, w, line)
			}
		}
		joined := strings.Join(lines, "\n")
		for _, label := range []string{"Pods", "Deployments", "Ingresses", "Serviceaccounts"} {
			prefix := label
			if len(prefix) > 6 {
				prefix = prefix[:6]
			}
			if !strings.Contains(joined, prefix) {
				t.Fatalf("width %d lacks %s:\n%s", width, label, joined)
			}
		}
		if strings.Contains(joined, "nodes") || strings.Contains(strings.ToLower(joined), "namespaces") {
			t.Fatalf("cluster tiles still shown:\n%s", joined)
		}
	}
}

func TestPulseLayoutSameInAllNamespaces(t *testing.T) {
	p := kube.Pulse{Pods: 1, Nodes: 2, Namespaces: 3}
	ns := strings.Join(func() []string { l, _ := layoutPulseTiles(p.Tiles(false), 80, 20, 0); return l }(), "\n")
	all := strings.Join(func() []string { l, _ := layoutPulseTiles(p.Tiles(true), 80, 20, 0); return l }(), "\n")
	if strings.Contains(ns, "nodes") || strings.Contains(all, "namespaces") {
		t.Fatalf("legacy tiles ns=\n%s\nall=\n%s", ns, all)
	}
	if !strings.Contains(ns, "Pods") || !strings.Contains(all, "Pods") {
		t.Fatalf("missing Pods")
	}
}

func TestPulseCharts(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	var hist []pulseSample
	for i := 60; i >= 0; i-- {
		hist = append(hist, pulseSample{at: end.Add(-time.Duration(i) * time.Minute), cpuUsed: 68, cpuOf: 68, memUsed: 685 * 1024 * 1024, memOf: 685 * 1024 * 1024, ok: true})
	}
	cur := kube.Pulse{CPUUsed: 68, CPUOf: 68, MemUsed: 685 * 1024 * 1024, MemOf: 685 * 1024 * 1024, Metrics: true}
	lines := renderPulseCharts(hist, cur, 80, 8)
	if len(lines) == 0 {
		t.Fatal("no chart")
	}
	joined := strings.Join(lines, "\n")
	if !strings.Contains(ansiStrip(joined), "Cpu 100%(68m/68m)") || !strings.Contains(ansiStrip(joined), "Memory 100%(685Mi/685Mi)") {
		t.Fatalf("captions:\n%s", ansiStrip(joined))
	}
	if !strings.Contains(ansiStrip(joined), "21:40") && !strings.Contains(ansiStrip(joined), "22:40") && !strings.Contains(ansiStrip(joined), "22:30") {
		t.Fatalf("missing time axis:\n%s", ansiStrip(joined))
	}
	for i, line := range lines {
		if lipgloss.Width(line) != 80 {
			t.Fatalf("chart line %d width %d: %q", i, lipgloss.Width(line), ansiStrip(line))
		}
	}
}

func ansiStrip(s string) string {
	var b strings.Builder
	in := false
	for _, r := range s {
		if r == 0x1b {
			in = true
			continue
		}
		if in {
			if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
				in = false
			}
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
