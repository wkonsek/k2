package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const editConflictOut = `error when replacing "/tmp/k2-edit-123.yaml": Operation cannot be fulfilled on widgets.example.com "demo": the object has been modified; please apply your changes to the latest version and try again
Error from server (Conflict): widgets.example.com "demo" is invalid
`

func failedEditModel(t *testing.T, width, height int) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), nil)
	m.width, m.height = width, height
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	m.ed = &editor{
		kind:   "edit",
		label:  "edit widgets/demo",
		name:   "demo",
		done:   true,
		code:   1,
		screen: "kubectl replace -f /tmp/k2-edit-123.yaml --kubeconfig /kc\n" + editConflictOut,
	}
	return m
}

func TestEditOutputWrapsLongLines(t *testing.T) {
	m := failedEditModel(t, 100, 20)
	body := ansi.Strip(m.ed.body(true, 40, 16, "q"))
	if strings.Contains(body, "…") {
		t.Fatalf("output still truncated:\n%s", body)
	}
	flat := strings.Join(strings.Fields(body), " ")
	for _, want := range []string{
		"Error from server (Conflict)",
		"/tmp/k2-edit-123.yaml",
		"widgets.example.com",
		`"demo"`,
		"latest version and try again",
		"exit 1 · q closes",
	} {
		if !strings.Contains(flat, want) {
			t.Fatalf("body lacks %q:\n%s", want, body)
		}
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "edit widgets/demo") || !strings.Contains(view, "exit 1") {
		t.Fatalf("title missing:\n%s", view)
	}
}

func TestEditOutputScrollsWrappedLines(t *testing.T) {
	var b strings.Builder
	b.WriteString("start-of-output\n")
	for i := 0; i < 40; i++ {
		b.WriteString("padding-line\n")
	}
	b.WriteString(editConflictOut)
	m := failedEditModel(t, 56, 12)
	m.ed.screen = b.String()
	bottom := ansi.Strip(m.View())
	if !strings.Contains(bottom, "try again") || strings.Contains(bottom, "start-of-output") {
		t.Fatalf("should start at the end:\n%s", bottom)
	}
	m = press(t, m, "g")
	top := ansi.Strip(m.View())
	if !strings.Contains(top, "start-of-output") {
		t.Fatalf("g should go to the start:\n%s", top)
	}
	if strings.Contains(top, "try again") {
		t.Fatalf("top still shows the tail:\n%s", top)
	}
	m = press(t, m, "G")
	again := ansi.Strip(m.View())
	if !strings.Contains(again, "try again") || strings.Contains(again, "start-of-output") {
		t.Fatalf("G should return to the end:\n%s", again)
	}
}
