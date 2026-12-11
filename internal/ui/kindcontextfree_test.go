package ui

import (
	"os"
	"strings"
	"testing"
	"time"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/x/ansi"
)

func themedProdKindModel(t *testing.T) model {
	t.Helper()
	trueColor(t)
	withKindCLIs(t)
	cfg := testEnv(t)
	cfg.Prod = []string{"prod-eu-1"}
	cfg.Theme = "nord"
	cfg.ContextThemes = []config.ContextTheme{{Context: "prod-eu-1", Theme: "dracula"}}
	m := newTestModel(t, cfg, kindFake(t, []string{"dev", "lab"}))
	m.kubeconfig, m.context, m.namespace = "/kc/prod.yaml", "prod-eu-1", "shop"
	m.syncTheme()
	return m
}

func TestKindBottomBarHidesUnderlyingContext(t *testing.T) {
	for _, pos := range []string{"bottom", "left"} {
		m := themedProdKindModel(t)
		m.cfg.UI.SidebarPosition = pos
		m.setInfo(infoKey(m.kubeconfig, m.context), clusterInfo{done: true, v: kube.Versions{Client: "v1.31.0", Server: "v1.30.2", Reachable: true}})
		start := time.Now()
		life := kube.TokenLife{Known: true, Start: start.Add(-time.Hour), End: start.Add(time.Hour)}
		m.tok = tokenState{life: life, at: start, seen: life.Start, oshift: true, ctx: infoKey(m.kubeconfig, m.context)}
		side := func() string {
			if pos == "left" {
				return ansi.Strip(m.sidebarBody(26, 40))
			}
			return ansi.Strip(m.sideStrip(m.width, m.stripH()))
		}
		before := side()
		for _, want := range []string{"shop", "/kc/prod.yaml", "k8s server", "token"} {
			if !strings.Contains(before, want) {
				t.Fatalf("%s: prod sidebar lacks %q:\n%s", pos, want, before)
			}
		}

		m = pressSettle(t, m, "E")
		if m.stage != "kind" {
			t.Fatalf("%s: E did not open kind: %q", pos, m.stage)
		}
		for _, stage := range []string{"kind", "kindlog"} {
			m.stage = stage
			got := side()
			if !strings.Contains(got, "local · kind") {
				t.Fatalf("%s %s: sidebar lacks local · kind:\n%s", pos, stage, got)
			}
			for _, leak := range []string{"shop", "/kc/prod.yaml", "prod-eu-1", "k8s server", "token", "all namespaces"} {
				if strings.Contains(got, leak) {
					t.Fatalf("%s %s: sidebar shows %q:\n%s", pos, stage, leak, got)
				}
			}
			for _, keep := range []string{"k2", "kubectl"} {
				if !strings.Contains(got, keep) {
					t.Fatalf("%s %s: sidebar lost %q:\n%s", pos, stage, keep, got)
				}
			}
		}

		m = pressSettle(t, m, "esc")
		if m.stage != "kind" {
			t.Fatalf("%s: esc from kindlog went to %q", pos, m.stage)
		}
		m = pressSettle(t, m, "esc")
		if m.localView() {
			t.Fatalf("%s: esc stayed in kind", pos)
		}
		if after := side(); after != before {
			t.Fatalf("%s: sidebar not restored:\n%s\n---\n%s", pos, before, after)
		}
	}
}

func TestKindUsesDefaultTheme(t *testing.T) {
	m := themedProdKindModel(t)
	if m.themeName != "dracula" {
		t.Fatalf("prod theme %q want dracula", m.themeName)
	}
	m = pressSettle(t, m, "E")
	if m.stage != "kind" || m.themeName != "nord" || th.Name != "nord" {
		t.Fatalf("kind theme %q (%s) stage %q", m.themeName, th.Name, m.stage)
	}
	if !m.dangerous() && m.paneHot(m.focus) {
		t.Fatal("kind pane hot")
	}
	m.stage = "kindlog"
	m.syncTheme()
	if m.themeName != "nord" {
		t.Fatalf("kindlog theme %q want nord", m.themeName)
	}
	m.stage = "kind"
	m = pressSettle(t, m, "esc")
	if m.localView() || m.themeName != "dracula" || th.Name != "dracula" {
		t.Fatalf("esc theme %q (%s) stage %q", m.themeName, th.Name, m.stage)
	}
	if !m.dangerous() || !m.paneHot(m.focus) || m.namespace != "shop" || m.kubeconfig != "/kc/prod.yaml" {
		t.Fatalf("esc did not restore prod: ns %q kc %q", m.namespace, m.kubeconfig)
	}
}

func TestThemePopupInKindSavesDefaultTheme(t *testing.T) {
	m := themedProdKindModel(t)
	m = pressSettle(t, m, "E")
	if m.stage != "kind" {
		t.Fatalf("E did not open kind: %q", m.stage)
	}
	for _, stage := range []string{"kind", "kindlog"} {
		m.stage = stage
		m = pressSettle(t, m, "ctrl+t")
		if m.dlg == nil || m.dlg.act != "theme" {
			t.Fatalf("%s: no theme popup", stage)
		}
		if m.dlg.where != "default" || len(m.dlg.details) != 1 || m.dlg.details[0] != "saved to ui.theme" {
			t.Fatalf("%s: where %q details %v", stage, m.dlg.where, m.dlg.details)
		}
		if m.dlg.picked() != "nord" {
			t.Fatalf("%s: cursor %q want nord", stage, m.dlg.picked())
		}
		view := ansi.Strip(m.View())
		if strings.Contains(view, "prod-eu-1") || strings.Contains(view, "ui.context_themes") {
			t.Fatalf("%s: popup shows the underlying context:\n%s", stage, view)
		}
		m = pressSettle(t, m, "esc")
		if m.dlg != nil || m.stage != stage || m.themeName != "nord" {
			t.Fatalf("%s: esc from popup: dlg %v stage %q theme %q", stage, m.dlg != nil, m.stage, m.themeName)
		}
	}

	m = pressSettle(t, m, "ctrl+t")
	for m.dlg.picked() != "gruvbox" {
		m = press(t, m, "down")
	}
	m = pressSettle(t, m, "enter")
	if m.dlg != nil || m.cfg.Theme != "gruvbox" || m.themeName != "gruvbox" || th.Name != "gruvbox" {
		t.Fatalf("pick: cfg %q theme %q dlg %v", m.cfg.Theme, m.themeName, m.dlg != nil)
	}
	if len(m.cfg.ContextThemes) != 1 || m.cfg.ContextThemes[0].Theme != "dracula" {
		t.Fatalf("context themes changed: %+v", m.cfg.ContextThemes)
	}
	b, err := os.ReadFile(config.Path())
	if err != nil {
		t.Fatal(err)
	}
	c, w := config.Parse(b)
	if len(w) != 0 || c.Theme != "gruvbox" || len(c.ContextThemes) != 0 {
		t.Fatalf("config:\n%s\nwarnings %v", b, w)
	}

	m = pressSettle(t, m, "esc")
	if m.stage != "kind" {
		t.Fatalf("esc from kindlog went to %q", m.stage)
	}
	m = pressSettle(t, m, "esc")
	if m.localView() || m.themeName != "dracula" {
		t.Fatalf("esc theme %q stage %q", m.themeName, m.stage)
	}
	m = pressSettle(t, m, "ctrl+t")
	if m.dlg == nil || !strings.Contains(m.dlg.where, "prod-eu-1") || m.dlg.details[0] != "saved to ui.context_themes" || m.dlg.picked() != "dracula" {
		t.Fatalf("prod popup: where %q details %v", m.dlg.where, m.dlg.details)
	}
}
