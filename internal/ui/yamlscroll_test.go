package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func fillYAML(m model, n, valLen int) model {
	var b strings.Builder
	b.Grow(n * (valLen + 40))
	b.WriteString("apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: big\n  namespace: shop\ndata:\n")
	payload := strings.Repeat("A", valLen)
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "  key-%05d: %q\n", i, payload)
	}
	m.stage = "yaml"
	m.logText = b.String()
	m.logStick = false
	m.logAt = 0
	if m.vis == nil {
		m.vis = map[string]*visCache{}
	}
	return m
}

func sizedYAML(t testing.TB, n, valLen int, wrap bool) model {
	t.Helper()
	trueColor(t)
	m, _ := bigCluster(t, 20, 0)
	m = fillYAML(m, n, valLen)
	if wrap {
		m.vs.wrapFlip = true
	}
	next, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m = next.(model)
	_ = m.View()
	return m
}

func TestYAMLScrollIsCheap(t *testing.T) {
	m := sizedYAML(t, 2000, 4000, true)
	if m.logAt != 0 {
		t.Fatalf("start at %d", m.logAt)
	}
	start := time.Now()
	for i := 0; i < 80; i++ {
		m = doUpdateView(m, key(t, "down"))
	}
	elapsed := time.Since(start)
	avg := elapsed / 80
	if m.logAt != 80 {
		t.Fatalf("logAt %d after 80 downs", m.logAt)
	}
	if m.logStick {
		t.Fatal("yaml scroll must not enable follow")
	}
	if avg > 15*time.Millisecond {
		t.Fatalf("scroll+view avg %s, want <= 15ms", avg)
	}
}

func TestYAMLScrollNoRunaway(t *testing.T) {
	m := sizedYAML(t, 800, 200, false)
	for i := 0; i < 25; i++ {
		m = doUpdateView(m, key(t, "down"))
	}
	if m.logAt != 25 || m.logStick {
		t.Fatalf("after downs: at %d stick %v", m.logAt, m.logStick)
	}
	at := m.logAt
	next, cmd := m.Update(tickMsg{})
	m = next.(model)
	if cmd != nil {
		_ = m.View()
	}
	_ = m.View()
	if m.logAt != at || m.logStick {
		t.Fatalf("tick moved yaml scroll: at %d (want %d) stick %v", m.logAt, at, m.logStick)
	}
	m = doUpdateView(m, key(t, "up"))
	if m.logAt != at-1 {
		t.Fatalf("up: at %d want %d", m.logAt, at-1)
	}
	m = doUpdateView(m, key(t, "G"))
	total := m.visualCount(m.viewerWidth())
	want := max(0, total-m.textRows())
	if m.logAt != want || m.logStick {
		t.Fatalf("bottom: at %d want %d stick %v", m.logAt, want, m.logStick)
	}
	m = doUpdateView(m, key(t, "g"))
	if m.logAt != 0 || m.logStick {
		t.Fatalf("top: at %d stick %v", m.logAt, m.logStick)
	}
}

func TestYAMLWatchDoesNotFollow(t *testing.T) {
	m := sizedYAML(t, 200, 20, false)
	m = doUpdateView(m, key(t, "down"))
	m = doUpdateView(m, key(t, "down"))
	at := m.logAt
	m.logText += "  extra: value\n"
	m.dropVis(m.logID)
	_ = m.View()
	if m.logAt != at || m.logStick {
		t.Fatalf("content change followed: at %d (want %d) stick %v", m.logAt, at, m.logStick)
	}
}

func BenchmarkYAMLScroll(b *testing.B) {
	m := sizedYAML(b, 2000, 4000, true)
	_ = m.View()
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m = doUpdateView(m, key(b, "down"))
	}
}

func TestYAMLFirstPaintIsCheap(t *testing.T) {
	trueColor(t)
	m, _ := bigCluster(t, 20, 0)
	m = fillYAML(m, 400, 16000)
	m.vs.wrapFlip = true
	next, _ := m.Update(tea.WindowSizeMsg{Width: 160, Height: 40})
	m = next.(model)
	m.dropVis(m.logID)
	start := time.Now()
	_ = m.View()
	elapsed := time.Since(start)
	if elapsed > 500*time.Millisecond {
		t.Fatalf("first yaml view took %s", elapsed)
	}
	for i := 0; i < 20; i++ {
		m = doUpdateView(m, key(t, "down"))
	}
	if m.logAt != 20 || m.logStick {
		t.Fatalf("at %d stick %v", m.logAt, m.logStick)
	}
}
