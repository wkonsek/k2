package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
)

func TestListShowsLoadingBeforeFirstSync(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", ""
	m.stage, m.kind = "res", "secrets"
	m.vs.listed = false
	plain := ansi.Strip(m.View())
	if strings.Contains(plain, "no secrets") {
		t.Fatalf("empty hint before first sync:\n%s", plain)
	}
	if !strings.Contains(plain, "loading") {
		t.Fatalf("missing loading state:\n%s", plain)
	}
	m.vs.listed = true
	plain = ansi.Strip(m.View())
	if !strings.Contains(plain, "no secrets in all namespaces") {
		t.Fatalf("empty hint after sync:\n%s", plain)
	}
}

func selectPulseTile(t *testing.T, m *model, id string) {
	t.Helper()
	m.vs.pulseSel = -1
	for i, tile := range m.pulseTiles() {
		if tile.ID == id {
			m.vs.pulseSel = i
			return
		}
	}
	t.Fatalf("no %s tile", id)
}

func TestTLSTileOpensSingleCert(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	m := pulseShotModel(t, shopPulse(), "shop", end)
	selectPulseTile(t, &m, "tls")
	next, _ := m.openPulseTile()
	nm, ok := next.(model)
	if !ok {
		t.Fatalf("model %T", next)
	}
	if nm.stage != "view" || nm.vs.secret != "decoded" || nm.subject != "shop/api-tls" || nm.namespace != "" {
		t.Fatalf("single cert: stage=%s subject=%q ns=%q secret=%q", nm.stage, nm.subject, nm.namespace, nm.vs.secret)
	}
}

func TestTLSTileFiltersExpiringCerts(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	m := pulseShotModel(t, shopPulse(), "shop", end)
	m.pulse.Cluster.TLSExpiring = 2
	m.pulse.Cluster.TLSNames = []string{"shop/api-tls", "other/soon"}
	m.pulse.Cluster.TLSCaption = "today shop/api-tls"
	selectPulseTile(t, &m, "tls")
	next, _ := m.openPulseTile()
	nm, ok := next.(model)
	if !ok {
		t.Fatalf("model %T", next)
	}
	if nm.stage != "res" || nm.kind != "secrets" || nm.namespace != "" {
		t.Fatalf("tls list: stage=%s kind=%s ns=%q", nm.stage, nm.kind, nm.namespace)
	}
	if !nm.vs.listed && (nm.load.active() || !nm.vs.listed) {
		plain := ansi.Strip(nm.View())
		if strings.Contains(plain, "no secrets") {
			t.Fatalf("empty hint while loading:\n%s", plain)
		}
		if !strings.Contains(plain, "loading") {
			t.Fatalf("missing loading:\n%s", plain)
		}
	}
	if len(nm.vs.failIDs) != 2 || nm.vs.failIDs[0] != "shop/api-tls" || nm.vs.failIDs[1] != "other/soon" {
		t.Fatalf("failIDs %v", nm.vs.failIDs)
	}
}

func TestVersionAndAgeTilesOpenNodes(t *testing.T) {
	end := time.Date(2026, 12, 3, 22, 40, 0, 0, time.Local)
	for _, id := range []string{"version", "age"} {
		m := pulseShotModel(t, shopPulse(), "shop", end)
		selectPulseTile(t, &m, id)
		next, _ := m.openPulseTile()
		nm, ok := next.(model)
		if !ok {
			t.Fatalf("%s: model %T", id, next)
		}
		if nm.stage != "res" || nm.kind != "nodes" {
			t.Fatalf("%s: stage=%s kind=%s", id, nm.stage, nm.kind)
		}
	}
}
