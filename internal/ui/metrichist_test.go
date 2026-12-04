package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func TestTrimPulseHistDropsOlderThanWindow(t *testing.T) {
	end := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	hist := []pulseSample{
		{at: end.Add(-3 * time.Hour), cpuUsed: 1, ok: true},
		{at: end.Add(-2*time.Hour - time.Second), cpuUsed: 2, ok: true},
		{at: end.Add(-2 * time.Hour), cpuUsed: 3, ok: true},
		{at: end.Add(-30 * time.Minute), cpuUsed: 4, ok: true},
		{at: end, cpuUsed: 5, ok: true},
	}
	got := trimPulseHist(hist, end, 2*time.Hour)
	if len(got) != 3 {
		t.Fatalf("len=%d want 3: %+v", len(got), got)
	}
	if got[0].cpuUsed != 3 || got[2].cpuUsed != 5 {
		t.Fatalf("trim kept the wrong samples: %+v", got)
	}
	if len(trimPulseHist(hist, end, 0)) != 3 {
		t.Fatalf("zero window should default to 2h")
	}
}

func TestMetricHistLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	end := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	old := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = old })

	key := pulseScopeKey("/tmp/kube", "kind-dev", "shop")
	scopes := map[string][]pulseSample{
		key: {
			{at: end.Add(-3 * time.Hour), cpuUsed: 9, cpuOf: 100, ok: true, counts: map[string]int{"po": 1}},
			{at: end.Add(-20 * time.Minute), cpuUsed: 40, cpuOf: 100, memUsed: 200, memOf: 1000, ok: true, counts: map[string]int{"po": 4}},
			{at: end, cpuUsed: 42, cpuOf: 100, memUsed: 220, memOf: 1000, ok: true, counts: map[string]int{"po": 5}},
		},
	}
	kind := map[string][]pulseSample{
		"dev": {
			{at: end.Add(-10 * time.Minute), cpuUsed: 0.1, cpuOf: 20, memUsed: 100, ok: true},
		},
	}
	if err := saveMetricHist(dir, scopes, kind, 2*time.Hour); err != nil {
		t.Fatal(err)
	}
	path := metricHistPath(dir)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("missing %s: %v", path, err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("tmp file should be gone: %v", err)
	}
	gotScopes, gotKind, err := loadMetricHist(dir, 2*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotScopes[key]) != 2 {
		t.Fatalf("scopes trimmed on save/load, got %d: %+v", len(gotScopes[key]), gotScopes[key])
	}
	if gotScopes[key][0].cpuUsed != 40 || gotScopes[key][1].counts["po"] != 5 {
		t.Fatalf("round trip: %+v", gotScopes[key])
	}
	if len(gotKind["dev"]) != 1 || gotKind["dev"][0].cpuUsed != 0.1 {
		t.Fatalf("kind: %+v", gotKind)
	}

	missing, k2, err := loadMetricHist(filepath.Join(dir, "none"), 2*time.Hour)
	if err != nil || len(missing) != 0 || len(k2) != 0 {
		t.Fatalf("missing file: %v %v %v", err, missing, k2)
	}
}

func TestPulseChartEmptyColumnsUnsampled(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 50, 0, 0, time.Local)
	start := end.Add(-time.Hour)
	hist := []pulseSample{
		{at: end.Add(-30 * time.Minute), cpuUsed: 40, cpuOf: 100, ok: true},
		{at: end, cpuUsed: 80, cpuOf: 100, ok: true},
	}
	rows := pulseChartBars(hist, start, end, true, 40, 6, lipgloss.NewStyle())
	if len(rows) != 6 {
		t.Fatalf("rows %d", len(rows))
	}
	bottom := stripChartRow(rows[len(rows)-1])
	if !allSpaces(bottom[:10]) {
		t.Fatalf("pre-history columns should stay empty: %q", bottom)
	}
	n := countBars(bottom)
	if n < 2 || n > 4 {
		t.Fatalf("want isolated sample columns, got %d in %q", n, bottom)
	}
	rs := []rune(strings.TrimRightFunc(bottom, unicode.IsSpace))
	if len(rs) == 0 || !isBar(rs[len(rs)-1]) {
		t.Fatalf("latest sample should sit at the right: %q", bottom)
	}
}

func TestPulseChartFlatSeriesIsLowLine(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 50, 0, 0, time.Local)
	start := end.Add(-30 * time.Minute)
	var hist []pulseSample
	for i := 0; i < 12; i++ {
		hist = append(hist, pulseSample{at: start.Add(time.Duration(i+1) * 2 * time.Minute), cpuUsed: 0.10, cpuOf: 20, ok: true})
	}
	rows := pulseChartBars(hist, start, end, true, 30, 4, lipgloss.NewStyle())
	top := stripChartRow(rows[0])
	if countBars(top) != 0 {
		t.Fatalf("flat series should not fill the chart: top %q\n%s", top, joinChartRows(rows))
	}
	bottom := stripChartRow(rows[len(rows)-1])
	if countBars(bottom) < 8 {
		t.Fatalf("flat series should be a low line: %q", bottom)
	}
	mid := stripChartRow(rows[len(rows)-2])
	if countBars(mid) > 0 {
		t.Fatalf("flat series rose above a single row:\n%s", joinChartRows(rows))
	}
}

func TestPulseChartFewSamplesLeaveGaps(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 50, 0, 0, time.Local)
	start := end.Add(-2 * time.Hour)
	hist := []pulseSample{
		{at: end.Add(-10 * time.Minute), cpuUsed: 20, ok: true},
		{at: end, cpuUsed: 80, ok: true},
	}
	rows := pulseChartBars(hist, start, end, true, 40, 5, lipgloss.NewStyle())
	bottom := stripChartRow(rows[len(rows)-1])
	if countBars(bottom) > 3 {
		t.Fatalf("few samples should leave empty columns, got %q", bottom)
	}
	if !allSpaces(bottom[:20]) {
		t.Fatalf("left half should be empty: %q", bottom)
	}
}

func stripChartRow(s string) string {
	return ansi.Strip(s)
}

func countBars(s string) int {
	n := 0
	for _, r := range s {
		if isBar(r) {
			n++
		}
	}
	return n
}

func isBar(r rune) bool {
	return strings.ContainsRune("▁▂▃▄▅▆▇█", r)
}

func allSpaces(s string) bool {
	return strings.TrimSpace(s) == ""
}

func joinChartRows(rows []string) string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = stripChartRow(r)
	}
	return strings.Join(out, "\n")
}
