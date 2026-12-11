package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"k2/internal/kube"

	"k2/internal/theme"

	"github.com/charmbracelet/x/ansi"
)

func prodKindModel(t *testing.T, split bool) model {
	t.Helper()
	trueColor(t)
	withKindCLIs(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	cfg.UI.LogoTitleColor = "context"
	m := newTestModel(t, cfg, kindFake(t, []string{"dev", "lab"}))
	t.Cleanup(func() { useTheme(theme.Nord()) })
	m.kubeconfig, m.context, m.namespace = "/kc", "prod-eu-1", "shop"
	if split {
		m = splitPanes(t, m, []string{"prod-eu-1", "kind-dev"})
		m.focusPane(0)
	}
	m.syncTheme()
	return m
}

func paneTopLine(t *testing.T, m model, marker string) string {
	t.Helper()
	for _, l := range strings.Split(m.View(), "\n") {
		if strings.Contains(ansi.Strip(l), marker) && (strings.Contains(l, "━") || strings.Contains(l, "─") || strings.Contains(l, "═")) {
			return l
		}
	}
	t.Fatalf("no title line with %q:\n%s", marker, ansi.Strip(m.View()))
	return ""
}

func TestKindViewFromProdIsLocalAndEscRestoresProd(t *testing.T) {
	for _, split := range []bool{false, true} {
		m := prodKindModel(t, split)
		if !m.dangerous() || !m.paneHot(m.focus) {
			t.Fatal("prod pane not hot before kind")
		}
		before := ansi.Strip(m.View())
		if !strings.Contains(before, skull) {
			t.Fatalf("split %v: prod view lacks the skull:\n%s", split, before)
		}
		kc, ctx := m.kubeconfig, m.context

		m = pressSettle(t, m, "E")
		if m.stage != "kind" {
			t.Fatalf("split %v: E did not open kind: %q", split, m.stage)
		}
		if m.kubeconfig != kc || m.context != ctx {
			t.Fatalf("kind changed the saved context: %q %q", m.kubeconfig, m.context)
		}
		if m.dangerous() || m.paneHot(m.focus) || !m.localView() {
			t.Fatalf("split %v: kind view still counts as prod", split)
		}
		if m.paneStrip(m.focus) != "" {
			t.Fatal("kind pane still has a streak")
		}
		view := ansi.Strip(m.View())
		if strings.Contains(view, skull) {
			t.Fatalf("split %v: kind view shows the skull:\n%s", split, view)
		}
		top := paneTopLine(t, m, "local · kind")
		own := strings.SplitN(ansi.Strip(top), "┓", 2)[0]
		if strings.Contains(own, "prod-eu-1") || strings.Contains(own, "■") {
			t.Fatalf("split %v: kind title shows prod context or streak:\n%s", split, ansi.Strip(top))
		}
		if sameColor(colorBefore(top, "╭"), sgr(th.Danger)) || sameColor(colorBefore(top, "┌"), sgr(th.Danger)) {
			t.Fatalf("split %v: kind pane border is prod red", split)
		}
		label, style := m.ctxLabel()
		if label != "local · kind" || style.GetForeground() == errStyle.GetForeground() || style.GetForeground() == th.Danger {
			t.Fatalf("split %v: bottom label %q color %v", split, label, style.GetForeground())
		}
		if m.logoStreakColor() != "" {
			t.Fatalf("split %v: kind logo color %q", split, m.logoStreakColor())
		}
		if !sameColor(logoColorOf(m), sgr(logoBase("accent"))) {
			t.Fatalf("split %v: kind logo %q want accent", split, logoColorOf(m))
		}
		strip := ansi.Strip(m.sideStrip(m.width, m.stripH()))
		if !strings.Contains(strip, "local · kind") || strings.Contains(strip, "prod-eu-1") {
			t.Fatalf("split %v: sidebar %q", split, strip)
		}

		m.stage = "kindlog"
		if m.dangerous() || m.paneHot(m.focus) || m.paneStrip(m.focus) != "" {
			t.Fatal("kindlog still counts as prod")
		}
		if label, _ := m.ctxLabel(); label != "local · kind" {
			t.Fatalf("kindlog bottom label %q", label)
		}
		if strings.Contains(ansi.Strip(m.View()), skull) {
			t.Fatal("kindlog shows the skull")
		}
		m.stage = "kind"

		m = pressSettle(t, m, "esc")
		if m.stage == "kind" || m.stage == "kindlog" {
			t.Fatalf("split %v: esc stayed in kind", split)
		}
		if m.kubeconfig != kc || m.context != ctx {
			t.Fatalf("split %v: esc lost the prod context: %q %q", split, m.kubeconfig, m.context)
		}
		if !m.dangerous() || !m.paneHot(m.focus) {
			t.Fatalf("split %v: prod styling not restored", split)
		}
		if !strings.Contains(ansi.Strip(m.View()), skull+" prod-eu-1") {
			t.Fatalf("split %v: prod context not shown again:\n%s", split, ansi.Strip(m.View()))
		}
		label, style = m.ctxLabel()
		if !strings.Contains(label, skull) || style.GetForeground() != th.Danger {
			t.Fatalf("split %v: bottom label %q color %v", split, label, style.GetForeground())
		}
		if split {
			if m.paneStrip(m.focus) != th.Danger {
				t.Fatalf("prod streak %q want red", m.paneStrip(m.focus))
			}
			if !sameColor(logoColorOf(m), sgr(th.Danger)) {
				t.Fatalf("prod logo %q want red", logoColorOf(m))
			}
		}
	}
}

func TestUnfocusedKindPaneInProdTabIsLocal(t *testing.T) {
	m := prodKindModel(t, true)
	m = pressSettle(t, m, "E")
	m.focusPane(1)
	m.syncTheme()
	if m.paneHot(0) || !m.paneLocal(0) {
		t.Fatal("unfocused kind pane is still prod")
	}
	top := paneTopLine(t, m, "local · kind")
	if strings.Contains(ansi.Strip(top), "prod-eu-1") {
		t.Fatalf("unfocused kind title shows prod:\n%s", ansi.Strip(top))
	}
	if m.context != "kind-dev" || m.dangerous() {
		t.Fatalf("focused dev pane: %q dangerous %v", m.context, m.dangerous())
	}
}

func TestEnterOnKindClusterFromProdStillSwitchesContext(t *testing.T) {
	m := prodKindModel(t, false)
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".kube"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"dev", "lab"} {
		if err := os.WriteFile(kube.KindKubeconfig(n, home), []byte("apiVersion: v1\nkind: Config\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m = pressSettle(t, m, "E")
	if m.stage != "kind" || m.context != "prod-eu-1" {
		t.Fatalf("stage %q context %q", m.stage, m.context)
	}
	name, ok := m.selectedKind()
	if !ok {
		t.Fatal("no kind cluster selected")
	}
	m = pressSettle(t, m, "enter")
	if m.context != kube.KindContext(name) {
		t.Fatalf("enter did not switch to the kind cluster %q: context %q stage %q status %q", name, m.context, m.stage, m.status)
	}
	if m.dangerous() {
		t.Fatal("kind cluster counts as prod")
	}
}
