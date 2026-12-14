package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func logBody(d *driver) string {
	return ansi.Strip(d.m.logsBody(96))
}

func TestSinglePodSlashFiltersAndFollows(t *testing.T) {
	trueColor(t)
	f := &feed{}
	d := streamModel(t, f, 2000)
	d.until("the process", func() bool { return f.running.Load() == 1 })
	f.produce(100)
	d.until("lines", func() bool { return strings.Contains(d.m.logText, "seq-000099") })
	typeFilter(d, "seq-000[01][0-9]0$")
	d.press("enter")
	if !d.m.logFilterOn() || !d.m.logStick {
		t.Fatalf("filter not on or not following: %q stick=%v", d.m.vs.logFilter, d.m.logStick)
	}
	body := logBody(d)
	if !strings.Contains(body, "seq-000090") || strings.Contains(body, "seq-000091") {
		t.Fatalf("filter did not hide other lines:\n%s", body)
	}
	if !strings.Contains(body, "/seq-000[01][0-9]0$") {
		t.Fatalf("header should show the filter:\n%s", body)
	}
	f.produce(100)
	d.until("new lines", func() bool { return strings.Contains(d.m.logText, "seq-000199") })
	body = logBody(d)
	if !strings.Contains(body, "seq-000190") || !d.m.logStick || strings.Contains(body, "paused") {
		t.Fatalf("new matching lines should appear while following:\n%s", body)
	}
	warn := "38;2;215;178;92m"
	if !strings.Contains(d.m.logsBody(96), warn) {
		t.Fatalf("matches should be highlighted:\n%q", d.m.logsBody(96))
	}
	d.press("esc")
	if d.m.stage != "logs" || d.m.logFilterOn() {
		t.Fatalf("first esc should clear the filter and stay: stage=%s filter=%q", d.m.stage, d.m.vs.logFilter)
	}
	if !strings.Contains(logBody(d), "seq-000191") {
		t.Fatalf("cleared filter should show all lines:\n%s", logBody(d))
	}
}

func TestSinglePodFilterKeepsMatchesAcrossDrops(t *testing.T) {
	f := &feed{}
	d := streamModel(t, f, 300)
	d.until("the process", func() bool { return f.running.Load() == 1 })
	f.produce(100)
	d.until("lines", func() bool { return strings.Contains(d.m.logText, "seq-000099") })
	typeFilter(d, "seq-000010")
	d.press("enter")
	for i := 0; i < 6; i++ {
		f.produce(100)
		d.idle(100)
	}
	d.until("later lines", func() bool { return strings.Contains(d.m.logText, "seq-000699") })
	if strings.Contains(d.m.logText, "seq-000010") {
		t.Fatalf("test needs the match to be dropped from the buffer")
	}
	if !strings.Contains(logBody(d), "seq-000010") {
		t.Fatalf("match dropped from the buffer should stay on screen:\n%s", logBody(d))
	}
	if !d.m.logStick {
		t.Fatalf("filtered view should keep following")
	}
}

func TestSinglePodSlashSearchOption(t *testing.T) {
	f := &feed{}
	d := streamModel(t, f, 2000)
	d.m.cfg.UI.LogsSlash = "search"
	d.until("the process", func() bool { return f.running.Load() == 1 })
	f.produce(100)
	d.until("lines", func() bool { return strings.Contains(d.m.logText, "seq-000099") })
	typeFilter(d, "seq-000010")
	d.press("enter")
	if d.m.logFilterOn() || d.m.logStick || d.m.vs.search != "seq-000010" {
		t.Fatalf("search mode should jump and pause: filter=%q stick=%v search=%q", d.m.vs.logFilter, d.m.logStick, d.m.vs.search)
	}
}

func TestSinglePodFilterHeldMarks(t *testing.T) {
	vs := &viewState{logFilter: "a", logMarks: []int{0, 3}, logHeld: []string{"x"}}
	m := model{}
	m.cfg.Logs.MaxLines = 100
	before := "a1\nb\na2\nc\n"
	m.holdLogMatches(vs, before, 3)
	if fmt.Sprint(vs.logHeld) != "[x a1 a2]" || fmt.Sprint(vs.logHeldMarks) != "[true false false]" {
		t.Fatalf("held %v marks %v", vs.logHeld, vs.logHeldMarks)
	}
	if got := holdMarks(vs.logMarks, 3, "a"); fmt.Sprint(got) != "[0]" {
		t.Fatalf("marks after drop %v", got)
	}
}

func typeFilter(d *driver, text string) {
	d.press("/")
	for _, r := range text {
		d.press(string(r))
	}
}
