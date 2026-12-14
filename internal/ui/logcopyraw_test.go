package ui

import (
	"strings"
	"testing"

	"k2/internal/kube"

	"github.com/charmbracelet/x/ansi"
)

const longLogLine = "ERROR something went wrong while handling the request and the message keeps going for a very long time so that it does not fit into the pane width at all and ends here with TAIL-MARKER"

func rawLogModel(t *testing.T) model {
	t.Helper()
	m := actionModel(t, actionCluster())
	m.width, m.height = 100, 30
	m = showLog(m, "first line\nsecond line\n\x1b[31m"+longLogLine+"\x1b[0m\nfourth line\n")
	return m
}

func copyModeAll(t *testing.T, m model) string {
	t.Helper()
	got := copyClip(t)
	n, _ := m.Update(key(t, "y"))
	m = n.(model)
	if m.copy == nil {
		t.Fatal("y did not enter copy mode")
	}
	n, cmd := m.Update(key(t, "Y"))
	runCmd(n.(model), cmd)
	if len(*got) != 1 {
		t.Fatalf("copy mode copied %q", *got)
	}
	return (*got)[0]
}

func dragRows(t *testing.T, m model, from, to string, fromDX, toDX int) string {
	t.Helper()
	x, y := findViewCell(t, m.View(), from)
	x2, y2 := findViewCell(t, m.View(), to)
	_, text := dragCopyAt(t, m, x+fromDX, y, x2+toDX, y2)
	return text
}

func checkRaw(t *testing.T, what, got, want string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s copied %q, want %q", what, got, want)
	}
	if strings.Contains(got, "\x1b") || strings.Contains(got, "…") {
		t.Fatalf("%s has styling or ellipsis: %q", what, got)
	}
}

func TestSinglePodLogCopiesAreRawLines(t *testing.T) {
	m := rawLogModel(t)
	if !strings.Contains(ansi.Strip(m.View()), "…") {
		t.Fatal("test needs the long line to be cut on screen")
	}
	want := "first line\nsecond line\n" + longLogLine + "\nfourth line"
	checkRaw(t, "copy mode", copyModeAll(t, m), want)
	checkRaw(t, "drag", dragRows(t, m, "first line", "fourth line", -2, 11), want)
	checkRaw(t, "drag inside the text", dragRows(t, m, "second line", "fourth line", 3, 4), "second line\n"+longLogLine+"\nfourth line")
}

func TestSinglePodLogDragWithWrapAndFilter(t *testing.T) {
	m := rawLogModel(t)
	m.vs.wrapFlip = !m.cfg.UI.Wrap
	checkRaw(t, "drag with wrap", dragRows(t, m, "first line", "fourth line", -2, 11), "first line\nsecond line\n"+longLogLine+"\nfourth line")

	m = rawLogModel(t)
	m.vs.logFilter = "line"
	m.dropVis(m.logID)
	checkRaw(t, "drag with filter", dragRows(t, m, "first line", "fourth line", -2, 11), "first line\nsecond line\nfourth line")
	checkRaw(t, "copy mode with filter", copyModeAll(t, m), "first line\nsecond line\nfourth line")
}

func rawMlogModel(t *testing.T) model {
	t.Helper()
	m := mlogTestModel(t)
	m.width, m.height = 100, 30
	lines := []kube.LogLine{
		{Pod: "web-0", Container: "app", Text: "noise 0"},
		{Pod: "web-1", Container: "app", Text: longLogLine},
		{Pod: "web-0", Container: "app", Text: "noise 2"},
	}
	m.applyMlog(mlogMsg{pane: m.logID, key: mlogKey(m.namespace, m.vs.ml.q), lines: lines, stream: true})
	return m
}

func TestMultiPodLogCopiesAreRawLines(t *testing.T) {
	m := rawMlogModel(t)
	want := "web-0/app noise 0\nweb-1/app " + longLogLine + "\nweb-0/app noise 2"
	checkRaw(t, "copy mode", copyModeAll(t, m), want)
	checkRaw(t, "drag", dragRows(t, m, "noise 0", "noise 2", -2, 7), want)
}
