package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func selBgCode() string {
	_, selBg := th.SelectionColors()
	return strings.TrimSuffix(strings.TrimPrefix(sgrBg(selBg), "\x1b["), "m")
}

func highlighted(view, snippet string) bool {
	return strings.Contains(colorBefore(view, snippet), selBgCode())
}

func armLogDrag(t *testing.T, m model, from, to string) model {
	t.Helper()
	x, y := findViewCell(t, m.View(), from)
	x2, y2 := findViewCell(t, m.View(), to)
	return armDrag(t, m, x-3, y, x2+3, y2)
}

func checkLogHighlight(t *testing.T, m model, gutter, text string) {
	t.Helper()
	view := m.View()
	if !strings.Contains(view, selBgCode()) {
		t.Fatalf("no selection highlight:\n%s", ansi.Strip(view))
	}
	if highlighted(view, text) == false {
		t.Fatalf("%q is not highlighted:\n%q", text, view)
	}
	for _, l := range strings.Split(view, "\n") {
		plain := ansi.Strip(l)
		if !strings.Contains(plain, text) {
			continue
		}
		if strings.Contains(l, selBgCode()) && highlighted(l, gutter) {
			t.Fatalf("gutter %q is highlighted:\n%q", gutter, l)
		}
	}
}

func TestLogDragHighlightSkipsLineNumbers(t *testing.T) {
	trueColor(t)
	m := rawLogModel(t)
	m = armLogDrag(t, m, "first line", "fourth line")
	checkLogHighlight(t, m, "1 first", "first line")
	checkLogHighlight(t, m, "4 fourth", "fourth line")
	view := m.View()
	if !highlighted(view, "TAIL-MARKER"[:0]+"ERROR something") {
		t.Fatalf("long line not highlighted")
	}
}

func TestSternDragHighlightSkipsLineNumbers(t *testing.T) {
	trueColor(t)
	m := rawMlogModel(t)
	m = armLogDrag(t, m, "noise 0", "noise 2")
	checkLogHighlight(t, m, "1 web-0", "web-0/app noise 0")
	checkLogHighlight(t, m, "3 web-0", "web-0/app noise 2")
	if !highlighted(m.View(), "web-1/app ERROR") {
		t.Fatal("middle line not highlighted")
	}
}
