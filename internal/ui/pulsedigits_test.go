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
		if ghost[0] != pulseGhostGlyph[0] || lipgloss.Width(ghost[0]) < 3 {
			t.Fatalf("%d: ghost should be a plain slot %q", n, ghost)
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
	live, ghost := pulseCountGlyphs(9)
	if strings.Contains(strings.Join(live, "\n"), pulseGhostGlyph[0]) {
		t.Fatalf("live 9 includes the ghost slot: %q", live)
	}
	ten, _ := pulseCountGlyphs(10)
	if lipgloss.Width(ten[0]) < 8 || lipgloss.Width(live[0]) >= lipgloss.Width(ten[0]) {
		t.Fatalf("10 should be wider than 9: %q vs %q", ten[0], live[0])
	}
	_ = ghost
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
	hist := []pulseSample{
		{at: end.Add(-20 * time.Minute), cpuUsed: 20, cpuOf: 100, memUsed: 200, memOf: 1000, ok: true},
		{at: end.Add(-10 * time.Minute), cpuUsed: 50, cpuOf: 100, memUsed: 500, memOf: 1000, ok: true},
		{at: end, cpuUsed: 68, cpuOf: 100, memUsed: 685 * 1024 * 1024, memOf: 685 * 1024 * 1024, ok: true},
	}
	cur := kube.Pulse{CPUUsed: 68, CPUOf: 100, MemUsed: 685 * 1024 * 1024, MemOf: 685 * 1024 * 1024, Metrics: true}
	lines := renderPulseCharts(hist, cur, 80, 8)
	if len(lines) == 0 {
		t.Fatal("no chart")
	}
	joined := ansiStrip(strings.Join(lines, "\n"))
	if !strings.Contains(joined, "Cpu 68%(68m/100m)") || !strings.Contains(joined, "Memory 100%(685Mi/685Mi)") {
		t.Fatalf("captions:\n%s", joined)
	}
	if !strings.Contains(joined, "21:40") && !strings.Contains(joined, "22:40") && !strings.Contains(joined, "22:30") {
		t.Fatalf("missing time axis:\n%s", joined)
	}
	var bars int
	for _, line := range lines {
		if lipgloss.Width(line) != 80 {
			t.Fatalf("chart line %d width %d: %q", lipgloss.Width(line), lipgloss.Width(line), ansiStrip(line))
		}
		plain := ansiStrip(line)
		if strings.Contains(plain, "Cpu") || strings.Contains(plain, "Memory") || strings.ContainsAny(plain, "0123456789") && strings.Contains(plain, ":") {
			continue
		}
		bars += strings.Count(plain, "│")
	}
	if bars < 2 || bars > 30 {
		t.Fatalf("expected sparse per-sample bars, got %d in:\n%s", bars, joined)
	}

	var m model
	m.notePulseSample(end, cur)
	if len(m.pulseHist) != 1 {
		t.Fatalf("history should start with the live sample, got %d", len(m.pulseHist))
	}
}

func TestPulseChartBarsAreSparse(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 50, 0, 0, time.Local)
	start := end.Add(-time.Hour)
	hist := []pulseSample{
		{at: end.Add(-2 * time.Minute), cpuUsed: 40, cpuOf: 100, ok: true},
		{at: end, cpuUsed: 80, cpuOf: 100, ok: true},
	}
	rows := pulseChartBars(hist, start, end, true, 40, 6, lipgloss.NewStyle())
	if len(rows) != 6 {
		t.Fatalf("rows %d", len(rows))
	}
	filled := 0
	for _, ch := range rows[0] {
		if ch != ' ' {
			filled++
		}
	}
	if filled != 0 {
		t.Fatalf("top row should be empty for mid-height values: %q", rows[0])
	}
	bottom := rows[len(rows)-1]
	n := 0
	for _, ch := range bottom {
		if ch == '│' {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("want 2 thin bars at sample times, got %d in %q", n, bottom)
	}
	if !strings.HasSuffix(strings.TrimRight(bottom, " "), "│") {
		t.Fatalf("latest sample should sit at the right: %q", bottom)
	}
	empty := strings.Count(bottom, " ")
	if empty < 30 {
		t.Fatalf("chart should stay mostly empty: %q", bottom)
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
