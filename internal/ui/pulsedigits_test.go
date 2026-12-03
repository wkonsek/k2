package ui

import (
	"strings"
	"testing"

	"k2/internal/kube"

	"github.com/charmbracelet/lipgloss"
)

func TestPulseNumberGlyphs(t *testing.T) {
	for n := 0; n <= 9; n++ {
		lines := pulseNumber(n, 5)
		if len(lines) != 5 {
			t.Fatalf("%d: %d rows", n, len(lines))
		}
		w := lipgloss.Width(lines[0])
		if w < 3 {
			t.Fatalf("%d: narrow %q", n, lines[0])
		}
		for i, line := range lines {
			if lipgloss.Width(line) != w {
				t.Fatalf("%d row %d width %d want %d (%q)", n, i, lipgloss.Width(line), w, line)
			}
		}
	}
	multi := pulseNumber(108, 5)
	if len(multi) != 5 || lipgloss.Width(multi[0]) < 11 {
		t.Fatalf("108: %q", multi)
	}
	small := pulseNumber(42, 3)
	if len(small) != 3 || !strings.Contains(strings.Join(small, "\n"), "▄") {
		t.Fatalf("compact 42: %q", small)
	}
}

func TestPulseLayoutFillsWidth(t *testing.T) {
	p := kube.Pulse{
		Running: 12, Failed: 3, Restarts: 4,
		Workloads: []kube.WorkloadPulse{{Kind: "Deployments", Ready: 2, Total: 3}, {Kind: "StatefulSets", Ready: 1, Total: 1}, {Kind: "DaemonSets"}},
		JobsDone:  1, JobsFailed: 1, PVCBound: 2, PVCPending: 1, Services: 5,
		Warnings: []kube.EventPulse{{Reason: "BackOff"}},
		Nodes:    3, NodeNotReady: 1, Namespaces: 8,
	}
	for _, width := range []int{40, 60, 80, 100, 140} {
		height := 24
		if width < 60 {
			height = 12
		}
		lines, cols := layoutPulseTiles(p.Tiles(true), width, height, 0)
		if cols < 1 || len(lines) == 0 {
			t.Fatalf("width %d: empty cols=%d lines=%d", width, cols, len(lines))
		}
		for i, line := range lines {
			if w := lipgloss.Width(line); w != width {
				t.Fatalf("width %d line %d is %d: %q", width, i, w, line)
			}
		}
		joined := strings.Join(lines, "\n")
		for _, label := range []string{"pods", "deployments", "nodes", "namespaces"} {
			if !strings.Contains(joined, label) {
				t.Fatalf("width %d lacks %s:\n%s", width, label, joined)
			}
		}
	}
}

func TestPulseLayoutHidesClusterTiles(t *testing.T) {
	lines, _ := layoutPulseTiles(kube.Pulse{Running: 1}.Tiles(false), 80, 20, 0)
	joined := strings.Join(lines, "\n")
	if strings.Contains(joined, "nodes") || strings.Contains(joined, "namespaces") {
		t.Fatalf("single-ns layout:\n%s", joined)
	}
	if !strings.Contains(joined, "pods") {
		t.Fatalf("missing pods:\n%s", joined)
	}
}
