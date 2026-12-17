package ui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

func TestDeleteDialogForceToggle(t *testing.T) {
	f := deleteCluster()
	m := press(t, selectRow(t, actionModel(t, f), "web-1"), "ctrl+d")
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "[ ] force") || !strings.Contains(view, "f/space toggles") {
		t.Fatalf("no force box:\n%s", view)
	}
	m = press(t, m, "f")
	if view = ansi.Strip(m.View()); !strings.Contains(view, "[x] force") || !strings.Contains(view, "--grace-period=0 --force") {
		t.Fatalf("force not on:\n%s", view)
	}
	m = press(t, m, " ")
	if !strings.Contains(ansi.Strip(m.View()), "[ ] force") {
		t.Fatal("space did not toggle force off")
	}
	m = press(t, m, "enter")
	if m.dlg == nil {
		t.Fatal("enter should still do nothing")
	}
	m = pressSettle(t, m, "f", "y")
	d := calls(f, "delete")
	if len(d) != 1 || !strings.Contains(d[0], "delete pod web-1") || !strings.Contains(d[0], "--grace-period=0 --force") {
		t.Fatalf("force delete %v", d)
	}
	if !strings.Contains(m.toast.text, "force deleted web-1") {
		t.Fatalf("toast %q", m.toast.text)
	}
}

func TestDeleteWithoutForceHasNoForceFlags(t *testing.T) {
	f := deleteCluster()
	pressSettle(t, selectRow(t, actionModel(t, f), "web-1"), "ctrl+d", "y")
	if d := calls(f, "delete"); len(d) != 1 || strings.Contains(d[0], "--force") || strings.Contains(d[0], "--grace-period") {
		t.Fatalf("plain delete %v", d)
	}
	f = deleteCluster()
	m := pressSettle(t, selectRow(t, actionModel(t, f), "web-1"), "ctrl+d", "f", "n")
	if m.dlg != nil || len(calls(f, "delete")) != 0 {
		t.Fatal("n after force still deleted")
	}
	m = pressSettle(t, m, "ctrl+d")
	if !strings.Contains(ansi.Strip(m.View()), "[ ] force") {
		t.Fatal("force should start off every time")
	}
}

func TestForceDeleteOtherKindsAndMarked(t *testing.T) {
	f := deleteCluster()
	m := selectRow(t, open(t, actionModel(t, f), "cm"), "cfg")
	pressSettle(t, m, "ctrl+d", "f", "y")
	if d := calls(f, "delete"); len(d) != 1 || !strings.HasPrefix(d[0], "delete configmaps cfg -n shop") || !strings.Contains(d[0], "--grace-period=0 --force") {
		t.Fatalf("configmap force delete %v", d)
	}
	f = deleteCluster()
	m = actionModel(t, f)
	m = press(t, selectRow(t, m, "web-1"), " ")
	m = press(t, selectRow(t, m, "db-0"), " ")
	m = pressSettle(t, m, "ctrl+d", "f", "y")
	if d := calls(f, "delete"); len(d) != 1 || !strings.Contains(d[0], "web-1") || !strings.Contains(d[0], "db-0") || !strings.Contains(d[0], "--grace-period=0 --force") {
		t.Fatalf("marked force delete %v", d)
	}
}

func TestForceKeyOnlyInDeleteDialogs(t *testing.T) {
	m := actionModel(t, deleteCluster())
	m = m.askClosePane()
	if strings.Contains(ansi.Strip(m.View()), "force") {
		t.Fatal("close pane offers force")
	}
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("f")})
	if mm := next.(model); mm.dlg == nil || mm.dlg.force {
		t.Fatal("f changed a dialog without force")
	}
}
