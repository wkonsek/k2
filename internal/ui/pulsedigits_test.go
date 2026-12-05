package ui

import (
	"strings"
	"testing"
	"time"

	"k2/internal/kube"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func TestPulseNumberGlyphs(t *testing.T) {
	for n := 0; n <= 12; n++ {
		lines := pulseNumber(n, 3)
		if len(lines) != 3 {
			t.Fatalf("%d: rows %d", n, len(lines))
		}
		joined := strings.Join(lines, "\n")
		if strings.Contains(joined, pulseGhostGlyph[0]) {
			t.Fatalf("%d still has a ghost slot: %q", n, lines)
		}
		if strings.TrimSpace(joined) == "" {
			t.Fatalf("%d missing digits: %q", n, lines)
		}
	}
	nine := pulseNumber(9, 3)
	ten := pulseNumber(10, 3)
	if lipgloss.Width(ten[0]) <= lipgloss.Width(nine[0]) {
		t.Fatalf("10 should be wider than 9: %q vs %q", ten[0], nine[0])
	}
	if !strings.Contains(strings.Join(pulseNumber(0, 3), "\n"), pulseGlyph[0][0]) {
		t.Fatalf("zero should use the 0 glyph: %q", pulseNumber(0, 3))
	}
	if strings.Contains(strings.Join(pulseNumber(0, 3), "\n"), "┌──┐") {
		t.Fatalf("zero should not look like a hollow rectangle: %q", pulseNumber(0, 3))
	}
	if strings.Contains(strings.Join(pulseNumber(10, 3), "\n"), "┌──┐") {
		t.Fatalf("10 should not read as 1 plus a hollow box: %q", pulseNumber(10, 3))
	}
	if !strings.Contains(strings.Join(pulseNumber(8, 3), "\n"), "┌") {
		t.Fatalf("missing box drawing: %q", pulseNumber(8, 3))
	}
}

func TestPulseSparkScalesToRange(t *testing.T) {
	flat := pulseSpark([]int{5, 5, 5, 5}, 8)
	if flat != strings.Repeat("▁", 8) {
		t.Fatalf("flat series should be a low line, got %q", flat)
	}
	s := pulseSpark([]int{1, 2, 3, 4}, 4)
	if len([]rune(s)) != 4 || !strings.HasSuffix(s, "▅") || !strings.HasPrefix(s, "▁") {
		t.Fatalf("range should span ▁..▅, got %q", s)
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
	oldNow := now
	now = func() time.Time { return end }
	t.Cleanup(func() { now = oldNow })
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
			t.Fatalf("chart line width %d: %q", lipgloss.Width(line), ansiStrip(line))
		}
		plain := ansiStrip(line)
		if strings.Contains(plain, "Cpu") || strings.Contains(plain, "Memory") || strings.ContainsAny(plain, "0123456789") && strings.Contains(plain, ":") {
			continue
		}
		for _, r := range plain {
			if strings.ContainsRune("▁▂▃▄▅▆▇█", r) {
				bars++
			}
		}
	}
	if bars < 3 {
		t.Fatalf("expected chart bars, got %d blocks in:\n%s", bars, joined)
	}

	var m model
	m.notePulseSample(end, cur)
	if len(m.pulseHist) != 1 {
		t.Fatalf("history should start with the live sample, got %d", len(m.pulseHist))
	}
}

func TestPulseTilesShowHealthSparkAndDelta(t *testing.T) {
	p := kube.Pulse{
		Pods: 12, Ready: 9, Failed: 3,
		Workloads: []kube.WorkloadPulse{{Kind: "Deployments", Ready: 2, Total: 3, Desired: 6, Available: 4}, {Kind: "StatefulSets", Ready: 1, Total: 1, Desired: 1, Available: 1}},
		JobsDone:  1, JobsFailed: 1, PVCBound: 2, PVCPending: 1, PVs: 4, Ingresses: 2, SAs: 3,
	}
	tiles := p.Tiles(false)
	extras := make([]pulseTileExtra, len(tiles))
	extras[0] = pulseTileExtra{delta: 2, spark: []int{8, 9, 10, 11, 12}}
	lines, _ := layoutPulseTiles(tiles, 88, 28, 0, extras)
	joined := ansiStrip(strings.Join(lines, "\n"))
	if !strings.Contains(joined, "▲2") {
		t.Fatalf("missing delta:\n%s", joined)
	}
	if !strings.ContainsAny(joined, "▁▂▃▄▅▆▇█") {
		t.Fatalf("missing sparkline:\n%s", joined)
	}
	if !strings.Contains(joined, "━") {
		t.Fatalf("missing health bar:\n%s", joined)
	}
	for _, line := range lines {
		plain := ansiStrip(line)
		trim := strings.TrimSpace(plain)
		if strings.HasPrefix(trim, "┌") && strings.HasSuffix(trim, "┐") && strings.Count(plain, "─") > 8 {
			t.Fatalf("tile frame still present: %q", plain)
		}
	}
	mid, cols := layoutPulseTiles(tiles, 14, 80, 0, extras)
	if cols != 1 {
		t.Fatalf("mid cols %d", cols)
	}
	mjoin := ansiStrip(strings.Join(mid, "\n"))
	if strings.ContainsAny(mjoin, "▁▂▃▄▅▆▇█") {
		t.Fatalf("14-wide should drop the sparkline:\n%s", mjoin)
	}
	if !strings.Contains(mjoin, "━") || !strings.Contains(mjoin, "Pods") {
		t.Fatalf("14-wide should keep the bar and labels:\n%s", mjoin)
	}
	tiny, _ := layoutPulseTiles(tiles, 10, 80, 0, extras)
	tjoin := ansiStrip(strings.Join(tiny, "\n"))
	if strings.ContainsAny(tjoin, "▁▂▃▄▅▆▇█") || strings.Contains(tjoin, "━") {
		t.Fatalf("10-wide should drop spark and bar:\n%s", tjoin)
	}
	if !strings.Contains(tjoin, "Pods") {
		t.Fatalf("10-wide lacks labels:\n%s", tjoin)
	}
}

func TestPulseHistoryIsPerNamespace(t *testing.T) {
	var m model
	end := time.Date(2026, 12, 3, 22, 0, 0, 0, time.Local)
	m.namespace = "shop"
	m.notePulseSample(end.Add(-time.Minute), kube.Pulse{Pods: 4, Ready: 4})
	m.namespace = "prod"
	m.notePulseSample(end, kube.Pulse{Pods: 9, Ready: 9})
	if got := pulseCountSeries(m.pulseLog[pulseScopeKey("", "", "shop")], "pods", end.Add(-time.Hour)); len(got) != 1 || got[0] != 4 {
		t.Fatalf("shop hist %v", got)
	}
	if got := pulseCountSeries(m.pulseHist, "pods", end.Add(-time.Hour)); len(got) != 1 || got[0] != 9 {
		t.Fatalf("prod hist %v", got)
	}
	if pulseCountDelta([]pulseSample{
		{counts: map[string]int{"pods": 10}},
		{counts: map[string]int{"pods": 12}},
	}, "pods") != 2 {
		t.Fatal("delta")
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

func TestPulseNumberHasSymmetricMargin(t *testing.T) {
	for _, n := range []int{0, 1, 2, 4, 7, 10, 11, 12, 21, 26} {
		lines := pulseNumber(n, 3)
		w := pulseNumberWidth(n, 3)
		if w < 3 {
			t.Fatalf("%d: width %d", n, w)
		}
		for r, line := range lines {
			if lipgloss.Width(line) != w {
				t.Fatalf("%d row %d width %d want %d: %q", n, r, lipgloss.Width(line), w, line)
			}
			runes := []rune(line)
			if len(runes) < 2 || runes[0] != ' ' || runes[len(runes)-1] != ' ' {
				t.Fatalf("%d row %d want 1-space margins: %q", n, r, line)
			}
		}
	}
	one := pulseNumber(1, 3)
	if lipgloss.Width(one[0]) != 5 || strings.TrimSpace(one[0]) != "╶┐" {
		t.Fatalf("lone 1 should be a mid-cell 3-col glyph: %q", one)
	}
	if strings.TrimSpace(one[1]) != "│" || strings.TrimSpace(one[2]) != "╶┴╴" {
		t.Fatalf("lone 1 stem and foot: %q", one)
	}
	for r, line := range one {
		if r != 1 && strings.Contains(line, "│") {
			t.Fatalf("1 row %d should end mid-cell, not a full-height │: %q", r, line)
		}
		runes := []rune(line)
		if runes[2] != []rune("┐│┴")[r] {
			t.Fatalf("1 stem should stay in the middle column: row %d %q", r, line)
		}
	}
	for _, n := range []int{1, 10, 11, 14, 21} {
		top := pulseNumber(n, 3)[0]
		if !strings.Contains(top, "╶┐") {
			t.Fatalf("%d top row needs the ╶┐ corner flag: %q", n, pulseNumber(n, 3))
		}
		if strings.Contains(strings.TrimSpace(top)[:len([]rune(strings.TrimSpace(top)))], "│") && !strings.Contains(top, "╶┐") {
			t.Fatalf("%d top row has a bare │ instead of a corner: %q", n, top)
		}
	}
}

func TestHomeAndPulseOneMatch(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })
	for _, n := range []int{0, 1, 9, 10, 11, 14, 21} {
		tile := kube.PulseTile{ID: "nodes", Label: "nodes", Main: n, Healthy: n, Total: max(n, 1)}
		home := kindPulseDigits(tile, 24)
		pulse := renderPulseTile(tile, pulseTileExtra{}, 24, false, false, false, false, 1)
		var homeGlyph, pulseGlyph []string
		for _, row := range home {
			p := ansiStrip(row)
			if strings.ContainsAny(p, "╭╰┌└┐┘┤├│┴─╶╴") {
				homeGlyph = append(homeGlyph, strings.TrimSpace(p))
			}
		}
		for _, row := range pulse {
			p := ansiStrip(row)
			if strings.ContainsAny(p, "╭╰┌└┐┘┤├│┴─╶╴") {
				pulseGlyph = append(pulseGlyph, strings.TrimSpace(p))
			}
		}
		if len(homeGlyph) != 3 || len(pulseGlyph) != 3 {
			t.Fatalf("%d: home rows %q pulse rows %q", n, homeGlyph, pulseGlyph)
		}
		for r := range homeGlyph {
			if homeGlyph[r] != pulseGlyph[r] {
				t.Fatalf("%d row %d home %q pulse %q", n, r, homeGlyph[r], pulseGlyph[r])
			}
		}
		if n == 1 || n == 10 || n == 11 || n == 14 || n == 21 {
			if !strings.Contains(homeGlyph[0], "╶┐") {
				t.Fatalf("%d home/pulse missing corner flag: %q", n, homeGlyph)
			}
		}
	}
}

func TestPulseTextBlockHasSymmetricMargin(t *testing.T) {
	for _, s := range []string{"v1.37.0", "10h", "2%", "31%", "healthy", "-"} {
		rows := pulseTextBlock(s, 3)
		if len(rows) != 3 || rows[0] != "" || rows[2] != "" {
			t.Fatalf("%q rows %q", s, rows)
		}
		mid := rows[1]
		if !strings.HasPrefix(mid, " ") || !strings.HasSuffix(mid, " ") || strings.TrimSpace(mid) != s {
			t.Fatalf("%q want 1-space margins: %q", s, mid)
		}
		if lipgloss.Width(mid) != lipgloss.Width(s)+2 {
			t.Fatalf("%q width %d want %d", s, lipgloss.Width(mid), lipgloss.Width(s)+2)
		}
	}
}

func TestPulseClusterColCountWrapsEvenly(t *testing.T) {
	cases := []struct{ width, n, want int }{
		{140, 10, 5},
		{80, 10, 5},
		{140, 11, 6},
		{80, 11, 6},
		{140, 9, 9},
		{80, 9, 5},
		{60, 11, 4},
		{40, 8, 3},
	}
	for _, c := range cases {
		if got := pulseClusterColCount(c.width, c.n); got != c.want {
			t.Errorf("%d tiles @ %d: cols %d, want %d", c.n, c.width, got, c.want)
		}
	}
}

func TestPulseClusterLayoutVariableTiles(t *testing.T) {
	full := clusterPulse(time.Date(2026, 12, 3, 22, 40, 0, 0, time.UTC)).Tiles()
	if len(full) < 11 {
		t.Fatalf("full access tiles %d", len(full))
	}
	restricted := kube.ClusterPulse{
		Fetched: true, Version: "v1.29.3",
		ReadyzKnown: true, Readyz: true,
		Operators: true, OpKnown: false,
	}.Tiles()
	hasAge := false
	for _, tle := range restricted {
		if tle.ID == "age" {
			hasAge = true
		}
	}
	if hasAge {
		t.Fatal("restricted pulse should hide the age tile")
	}
	for _, tiles := range [][]kube.PulseTile{full, restricted} {
		for _, width := range []int{40, 60, 80, 100, 140} {
			lines, cols := layoutClusterTiles(tiles, width, 20, 0, nil)
			if cols < 1 || len(lines) == 0 {
				t.Fatalf("n=%d width %d: empty", len(tiles), width)
			}
			for i, line := range lines {
				if w := lipgloss.Width(line); w != width {
					t.Fatalf("n=%d width %d line %d is %d: %q", len(tiles), width, i, w, line)
				}
			}
		}
	}
}
