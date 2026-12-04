package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"k2/internal/kube"
)

func filledCols(row string) []int {
	var out []int
	for i, r := range []rune(ansi.Strip(row)) {
		if r != ' ' {
			out = append(out, i)
		}
	}
	return out
}

func TestPulseChartPlacesSamplesByTime(t *testing.T) {
	end := time.Date(2026, 12, 4, 23, 15, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })
	var hist []pulseSample
	for at := end.Add(-75 * time.Minute); !at.After(end.Add(-35 * time.Minute)); at = at.Add(time.Minute) {
		hist = append(hist, pulseSample{at: at, cpuUsed: 1, cpuOf: 2, memUsed: 1, memOf: 2, ok: true})
	}
	live := []pulseSample{{at: end.Add(-2 * time.Minute), cpuUsed: 1, cpuOf: 2, ok: true}, {at: end, cpuUsed: 1, cpuOf: 2, ok: true}}
	hist = append(live, hist...)
	width := 120
	span := pulseChartWindow
	rows := pulseChartBars(sortPulseHist(hist), end.Add(-span), end, true, width, 4, lipgloss.NewStyle())
	cols := filledCols(rows[len(rows)-1])
	if len(cols) == 0 || cols[len(cols)-1] != width-1 {
		t.Fatalf("newest sample should sit at the right edge, cols %v", cols)
	}
	gapFrom := chartColumn(85*time.Minute+30*time.Second, span, width)
	gapTo := chartColumn(span-3*time.Minute, span, width)
	for _, c := range cols {
		if c > gapFrom && c < gapTo {
			t.Fatalf("gap column %d filled; gap %d..%d", c, gapFrom, gapTo)
		}
	}
	if first := cols[0]; first != chartColumn(45*time.Minute, span, width) {
		t.Fatalf("first bar at %d, want %d", first, chartColumn(45*time.Minute, span, width))
	}
	axis := pulseChartAxis(end.Add(-span), end, width)
	at := strings.Index(axis, "22:30")
	if at != chartColumn(75*time.Minute, span, width) {
		t.Fatalf("22:30 label at %d, want %d: %q", at, chartColumn(75*time.Minute, span, width), axis)
	}
	out := renderPulseCharts(hist, kube.Pulse{}, 100, 8)
	if len(out) == 0 {
		t.Fatal("no chart")
	}
}
