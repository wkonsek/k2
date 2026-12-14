package ui

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"k2/internal/kube"
)

func mlogTestModel(t *testing.T) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m.cfg.Logs.MultiMaxLines = 100
	next, _ := m.openMultiLogs(kube.LogQuery{Selector: "app=web"}, "3 pods", "workpods")
	m = next.(model)
	m.logStick = true
	return m
}

func mlogFeed(m model, from, n int, matchEvery int) model {
	var lines []kube.LogLine
	for i := from; i < from+n; i++ {
		text := fmt.Sprintf("noise %d", i)
		if matchEvery > 0 && i%matchEvery == 0 {
			text = fmt.Sprintf("redis hit %d", i)
		}
		lines = append(lines, kube.LogLine{Pod: "web-0", Container: "app", Text: text})
	}
	m.applyMlog(mlogMsg{pane: m.logID, key: mlogKey(m.namespace, m.vs.ml.q), lines: lines, stream: true})
	return m
}

func setLogFilter(m model, text string) model {
	next := *m.vs.ml
	next.filter, next.re = text, nil
	if re, err := regexp.Compile(text); err == nil {
		next.re = re
	}
	m.vs.ml = &next
	m.logText = next.render()
	return m
}

func TestFilteredMultiLogsKeepMatchesAfterDrops(t *testing.T) {
	m := mlogTestModel(t)
	m = mlogFeed(m, 0, 60, 10)
	m = setLogFilter(m, "redi")
	if n := strings.Count(m.logText, "redis hit"); n != 6 {
		t.Fatalf("before drops: %d matches:\n%s", n, m.logText)
	}
	for from := 60; from < 2000; from += 60 {
		m = mlogFeed(m, from, 60, 0)
	}
	if strings.Contains(m.logText, "redis hit") == false {
		t.Fatalf("matches vanished after drops (dropped %d):\n%s", m.vs.ml.dropped, m.logText)
	}
	if n := strings.Count(m.logText, "redis hit"); n != 6 {
		t.Fatalf("kept %d of 6 matches:\n%s", n, m.logText)
	}
	if strings.Contains(m.logText, "noise") {
		t.Fatalf("filter leaked:\n%s", m.logText)
	}
}

func TestMatchSpansFollowFilterSemantics(t *testing.T) {
	if got := matchSpans("redi", nil, "a REDI redi redi"); len(got) != 2 || got[0] != [2]int{7, 11} {
		t.Fatalf("plain spans %v", got)
	}
	re := regexp.MustCompile("re.i")
	if got := matchSpans("re.i", re, "redi reXi"); len(got) != 2 {
		t.Fatalf("regex spans %v", got)
	}
	if got := matchSpans("x*", regexp.MustCompile("x*"), "abc"); len(got) != 0 {
		t.Fatalf("empty matches highlighted: %v", got)
	}
}

func TestFilteredLogMatchesAreHighlighted(t *testing.T) {
	trueColor(t)
	m := mlogTestModel(t)
	m = mlogFeed(m, 0, 30, 10)
	m = setLogFilter(m, "redi")
	m.dropVis(m.logID)
	body := m.logsBody(110)
	warn := "38;2;215;178;92m"
	plain := ansi.Strip(body)
	if !strings.Contains(plain, "redis hit") {
		t.Fatalf("no match shown:\n%s", plain)
	}
	found := false
	for _, l := range strings.Split(body, "\n") {
		if strings.Contains(ansi.Strip(l), "redis hit") && strings.Contains(l, warn) {
			found = true
		}
	}
	if !found {
		t.Fatalf("match not highlighted with %q:\n%q", warn, body)
	}
	m.cfg.UI.LogHighlight = false
	m.dropVis(m.logID)
	for _, l := range strings.Split(m.logsBody(110), "\n") {
		if strings.Contains(ansi.Strip(l), "redis hit") && strings.Contains(l, warn) {
			t.Fatalf("highlight stayed on when off:\n%q", l)
		}
	}
}

func TestFilteredLogHighlightKeepsTextAndWrap(t *testing.T) {
	trueColor(t)
	m := mlogTestModel(t)
	m = mlogFeed(m, 0, 30, 10)
	m = setLogFilter(m, "redi")
	m.cfg.UI.Wrap = true
	m.dropVis(m.logID)
	wide := ansi.Strip(m.logsBody(110))
	narrow := ansi.Strip(m.logsBody(24))
	if strings.ReplaceAll(strings.Join(strings.Fields(narrow), ""), "…", "") == "" {
		t.Fatal("empty narrow view")
	}
	if strings.Count(wide, "redis hit") != strings.Count(narrow, "redi") && !strings.Contains(narrow, "redi") {
		t.Fatalf("wrap lost matches:\n%s", narrow)
	}
	for _, l := range m.textLines() {
		if strings.Contains(l, "\x1b") {
			t.Fatalf("copy text has escapes: %q", l)
		}
	}
}

func TestBackClearsLogFilterFirst(t *testing.T) {
	m := mlogTestModel(t)
	m = mlogFeed(m, 0, 30, 10)
	m = setLogFilter(m, "redi")
	next, _ := m.leaveView(false)
	m = next.(model)
	if m.stage != "mlogs" || m.vs.ml == nil || m.vs.ml.filter != "" {
		t.Fatalf("first back: stage %s filter %q", m.stage, m.vs.ml.filter)
	}
	if !strings.Contains(m.logText, "noise") {
		t.Fatalf("filter not cleared:\n%s", m.logText)
	}
	next, _ = m.leaveView(false)
	m = next.(model)
	if m.stage == "mlogs" {
		t.Fatal("second back stayed in logs")
	}

	m = mlogTestModel(t)
	m.cfg.UI.LogBackClearsFilter = false
	m = mlogFeed(m, 0, 30, 10)
	m = setLogFilter(m, "redi")
	next, _ = m.leaveView(true)
	m = next.(model)
	if m.stage == "mlogs" {
		t.Fatal("with the option off, back should leave")
	}
}

func TestMultiLogHeaderNamesTheSource(t *testing.T) {
	m := mlogTestModel(t)
	v := *m.vs.ml
	v.source = "web-0 +2"
	m.vs.ml = &v
	if got := m.mlogTitle(); got != "logs · 3 pods · web-0 +2" {
		t.Fatalf("title %q", got)
	}
	next, _ := m.runLogsCommand("kafka -c kafka")
	m = next.(model)
	if got := m.mlogTitle(); got != "logs · :logs kafka -c kafka" {
		t.Fatalf(":logs title %q", got)
	}
	if got := markedSource([]string{"a", "b", "c"}); got != "a +2" {
		t.Fatalf("marked %q", got)
	}
	if got := markedSource([]string{"a"}); got != "" {
		t.Fatalf("single marked %q", got)
	}
}
