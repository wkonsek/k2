package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/x/ansi"
)

func TestPadBlockFillsWidthAndHeight(t *testing.T) {
	got := padBlock("ab", 5, 3)
	lines := strings.Split(got, "\n")
	if len(lines) != 3 {
		t.Fatalf("lines %d: %q", len(lines), got)
	}
	for i, ln := range lines {
		if ansi.StringWidth(ln) != 5 {
			t.Fatalf("line %d width %d: %q", i, ansi.StringWidth(ln), ln)
		}
	}
	if strings.TrimRight(lines[0], " ") != "ab" || strings.TrimSpace(lines[1]) != "" {
		t.Fatalf("content %q", got)
	}
}

func TestListHidesPagerWhenContentFits(t *testing.T) {
	items := []list.Item{item{title: "alpha", id: "a"}, item{title: "beta", id: "b"}}
	l := list.New(items, rowDelegate{width: 40}, 40, 16)
	l.SetShowTitle(false)
	l.SetShowStatusBar(false)
	l.SetShowHelp(false)
	l.SetShowPagination(true)
	l.SetSize(40, 16)
	fitListPager(&l)
	if l.ShowPagination() {
		t.Fatalf("pager still on: pages=%d per=%d items=%d", l.Paginator.TotalPages, l.Paginator.PerPage, len(l.VisibleItems()))
	}
	plain := ansi.Strip(l.View())
	if strings.Contains(plain, "•") || strings.Contains(plain, "∙") {
		t.Fatalf("pagination marks when content fits:\n%s", plain)
	}
}

func TestShortListRowsFillPaneWidth(t *testing.T) {
	m := newTestModel(t, testEnv(t), podCluster())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	n, cmd := m.openPods()
	m = settle(t, n.(model), cmd)
	if m.stage != "workpods" || len(m.content.Items()) != 2 {
		t.Fatalf("stage %s items %d", m.stage, len(m.content.Items()))
	}
	if m.content.ShowPagination() {
		t.Fatalf("pager on a 2-row list: pages=%d per=%d", m.content.Paginator.TotalPages, m.content.Paginator.PerPage)
	}
	plain := ansi.Strip(m.View())
	if strings.Contains(plain, "•") {
		t.Fatalf("pagination dots in view:\n%s", plain)
	}
	inner := m.tableWidth()
	m.boxH = 16
	body := ansi.Strip(m.rightBody(inner))
	lines := strings.Split(body, "\n")
	if len(lines) != 16 {
		t.Fatalf("body height %d, want 16:\n%s", len(lines), body)
	}
	for i, ln := range lines {
		if w := ansi.StringWidth(ln); w != inner {
			t.Fatalf("body line %d width %d, want %d: %q\n%s", i, w, inner, ln, body)
		}
	}
}
