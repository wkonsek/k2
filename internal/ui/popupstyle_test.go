package ui

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"github.com/muesli/termenv"
)

func TestPopupCardsHaveNoFrame(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := actionModel(t, deleteCluster())
	m = selectRow(t, m, "web-1")
	m = press(t, m, "ctrl+d")
	if m.dlg == nil || m.dlg.title != "✗ delete pod" {
		t.Fatalf("dlg %+v", m.dlg)
	}
	view := m.View()
	plain := ansi.Strip(view)
	for _, w := range []string{"✗ delete pod", "delete pod/web-1?", "y / n", "default no"} {
		if !strings.Contains(plain, w) {
			t.Fatalf("missing %q:\n%s", w, plain)
		}
	}
	if !strings.Contains(view, kindEdge) {
		t.Fatalf("missing tone edge:\n%s", plain)
	}
	box := ansi.Strip(m.dialogBox(40))
	if strings.ContainsAny(box, "╭╮╰╯┌┐└┘╔╗╚╝") {
		t.Fatalf("popup still has a frame:\n%s", box)
	}
	if !strings.HasPrefix(strings.TrimLeft(box, " "), kindEdge) && !strings.Contains(box, kindEdge+"✗ delete pod") && !strings.Contains(box, "✗ delete pod") {
		t.Fatalf("title should be on the card:\n%s", box)
	}
}

func TestLastErrorPopupIsBorderless(t *testing.T) {
	lipgloss.SetColorProfile(termenv.TrueColor)
	t.Cleanup(func() { lipgloss.SetColorProfile(termenv.Ascii) })

	m := actionModel(t, actionCluster())
	m.noteErr(`namespaces "cluster1" not found`)
	m = press(t, m, "!")
	if m.dlg == nil || m.dlg.act != "error" || !m.dlg.danger {
		t.Fatalf("last error dlg %+v", m.dlg)
	}
	box := m.dialogBox(50)
	plain := ansi.Strip(box)
	if !strings.Contains(plain, "✗ last error") || !strings.Contains(plain, `namespaces "cluster1" not found`) {
		t.Fatalf("last error popup missing text:\n%s", plain)
	}
	if !strings.Contains(box, kindEdge) {
		t.Fatalf("missing tone edge:\n%s", plain)
	}
	if strings.ContainsAny(plain, "╭╮╰╯┌┐└┘╔╗╚╝") {
		t.Fatalf("last error popup still has a frame:\n%s", plain)
	}
	titleColor := colorBefore(box, "✗ last error")
	danger := strings.TrimSuffix(strings.TrimPrefix(sgr(th.Danger), "\x1b["), "m")
	if danger == "" || !strings.Contains(titleColor, danger) {
		t.Fatalf("title should use the danger tone: got %q want %q\n%s", titleColor, sgr(th.Danger), plain)
	}
	rgb := regexp.MustCompile(`48;2;\d+;\d+;\d+`)
	fill := rgb.FindString(lipgloss.NewStyle().Background(popupFill(true)).Render("x"))
	accent := rgb.FindString(lipgloss.NewStyle().Background(popupFill(false)).Render("x"))
	if fill == "" || !strings.Contains(box, fill) {
		t.Fatalf("card should use the red-tinted fill %q:\n%s", fill, box)
	}
	if accent == "" || accent == fill {
		t.Fatalf("danger fill %q should differ from accent fill %q", fill, accent)
	}
}
