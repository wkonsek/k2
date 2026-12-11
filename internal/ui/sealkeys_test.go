package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"

	"k2/internal/kube"
)

func daysAgo(days int) string {
	return time.Now().Add(-time.Duration(days)*24*time.Hour - time.Hour).UTC().Format(time.RFC3339)
}

func rotatedKeys(c *sealCluster, oldPEM string) {
	c.keys = `{"items":[` +
		sealKeyItem("sealed-secrets-keymid", daysAgo(300), c.certPEM) + `,` +
		sealKeyItem("sealed-secrets-keyold", daysAgo(445), oldPEM) + `,` +
		sealKeyItem("sealed-secrets-keynew", daysAgo(120), c.certPEM) + `]}`
}

func TestSealFormListsAllClusterKeysNewestFirst(t *testing.T) {
	c := newSealCluster(t)
	_, oldPEM := sealTestKeyFor(t)
	rotatedKeys(c, oldPEM)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	if f.probe.state != probeFound {
		t.Fatalf("probe %q %q", f.probe.state, f.probe.text)
	}
	var labels []string
	for _, o := range f.certs {
		if o.cluster {
			labels = append(labels, f.certs[0].src.Name)
		}
	}
	if len(f.certs) != 4 || !f.certs[3].file {
		t.Fatalf("options %d", len(f.certs))
	}
	want := []string{"kube-system/sealed-secrets-keynew", "kube-system/sealed-secrets-keymid", "kube-system/sealed-secrets-keyold"}
	for i, w := range want {
		if f.certs[i].src.Name != w {
			t.Fatalf("key %d is %q want %q (%v)", i, f.certs[i].src.Name, w, labels)
		}
	}
	if f.certAt != 0 || !f.certs[0].src.Newest {
		t.Fatal("newest key not selected by default")
	}
	newest := f.certLabel()
	if !strings.HasPrefix(newest, "current cluster (kube-system/sealed-secrets-keynew, 20") || !strings.HasSuffix(newest, ", 120d, newest)") {
		t.Fatalf("newest label %q", newest)
	}
	m = press(t, m, "tab", "right")
	mid := f.certLabel()
	if !strings.Contains(mid, "sealed-secrets-keymid") || !strings.HasSuffix(mid, ", 300d)") || strings.Contains(mid, "newest") {
		t.Fatalf("middle label %q", mid)
	}
	m = press(t, m, "right")
	if old := f.certLabel(); !strings.Contains(old, "sealed-secrets-keyold") || !strings.HasSuffix(old, ", 445d)") {
		t.Fatalf("old label %q", old)
	}
	m = press(t, m, "right")
	if f.cert().cluster {
		t.Fatalf("after the keys comes the presets and local file, got %+v", f.cert())
	}
	view := ansi.Strip(m.View())
	if !strings.Contains(view, "local file") {
		t.Fatalf("view:\n%s", view)
	}
}

func TestSealWithOlderSelectedClusterKey(t *testing.T) {
	c := newSealCluster(t)
	oldPriv, oldPEM := sealTestKeyFor(t)
	rotatedKeys(c, oldPEM)
	m := pressSettle(t, c.open(t), "I", "tab", "right", "right", "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "sealing key kube-system/sealed-secrets-keyold (created ") || !strings.Contains(details, ", 445d ago)") {
		t.Fatalf("confirm details:\n%s", details)
	}
	if strings.Contains(details, "newest") {
		t.Fatalf("older key marked newest:\n%s", details)
	}
	m = confirmSeal(t, m)
	c.priv = oldPriv
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("older key did not seal: status %q", m.status)
	}
}

func TestSealConfirmForNewestKeyShowsAgeAndNewest(t *testing.T) {
	c := newSealCluster(t)
	_, oldPEM := sealTestKeyFor(t)
	rotatedKeys(c, oldPEM)
	m := sealThrough(t, c.open(t))
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "sealing key kube-system/sealed-secrets-keynew (created ") || !strings.Contains(details, ", 120d ago, newest)") {
		t.Fatalf("confirm details:\n%s", details)
	}
	m = confirmSeal(t, m)
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("newest key did not seal: status %q", m.status)
	}
}

func TestSealServiceProxyCertShowsDateAndAge(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	if len(f.certs) != 2 || !f.certs[0].hasSrc || f.certs[0].src.Kind != kube.SealCertService {
		t.Fatalf("options %+v", f.certs)
	}
	if label := f.certLabel(); !strings.Contains(label, "/v1/cert.pem, 20") || !strings.HasSuffix(label, "1h)") {
		t.Fatalf("service label %q", label)
	}
}

func TestSealNamespacePickReturnsToFormWithKeysAndKeepsInputs(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	c.projects = "default\nkube-system\nshop\n"
	_, oldPEM := sealTestKeyFor(t)
	rotatedKeys(c, oldPEM)
	m := pressSettle(t, c.open(t), "I")
	if m.dlg.seal.probe.state != probePick {
		t.Fatalf("probe %q", m.dlg.seal.probe.state)
	}
	m = press(t, m, "right")
	if m.dlg.seal.scope() != "strict" {
		t.Fatalf("scope %q", m.dlg.seal.scope())
	}
	m = gotoRow(t, m, "ns")
	for i := 0; i < 4; i++ {
		m = press(t, m, "backspace")
	}
	m = typeInto(t, m, "payments")
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "-prod")
	m = gotoRow(t, m, "secret")
	m = typeInto(t, m, "-x")
	m = gotoRow(t, m, "cert")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealns" || m.dlg.parent == nil {
		t.Fatalf("no namespace picker tied to the form: %+v", m.dlg)
	}
	m = pressSettle(t, m, "esc")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.seal.name.Value() != "db-prod" {
		t.Fatalf("esc did not return to the form: %+v", m.dlg)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg.act != "sealns" {
		t.Fatalf("picker not reopened: %q", m.dlg.act)
	}
	c.services = `{"items":[{"metadata":{"name":"sealed-secrets","namespace":"kube-system"},"spec":{"ports":[{"name":"http","port":8080}]}}]}`
	m = press(t, m, "k", "u", "b", "e")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("did not return to the seal form: dlg %v status %q", m.dlg != nil, m.status)
	}
	f := m.dlg.seal
	if f.scope() != "strict" || f.ns.Value() != "payments" || f.name.Value() != "db-prod" || f.secret.Value() != "db-prod-x" {
		t.Fatalf("inputs lost: scope %q ns %q name %q secret %q", f.scope(), f.ns.Value(), f.name.Value(), f.secret.Value())
	}
	if f.probe.state != probeFound || f.certAt != 0 || !strings.Contains(f.certLabel(), "sealed-secrets-keynew") || !strings.Contains(f.certLabel(), "newest") {
		t.Fatalf("keys not loaded: %q", f.certLabel())
	}
	cluster := 0
	for _, o := range f.certs {
		if o.cluster {
			cluster++
		}
	}
	if cluster != 3 {
		t.Fatalf("cluster keys %d", cluster)
	}
	if f.at() != "cert" {
		t.Fatalf("focus row %q", f.at())
	}
	if m.sealCtl["kind-dev"] == "" {
		t.Fatal("namespace not remembered")
	}
	m = press(t, m, "right")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "payments/db-prod") || !strings.Contains(details, "db-prod-x") || !strings.Contains(details, "sealed-secrets-keymid") {
		t.Fatalf("details:\n%s", details)
	}
	m = confirmSeal(t, m)
	var doc sealedSecretDoc
	if err := yaml.Unmarshal([]byte(m.logText), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Metadata.Name != "db-prod" || doc.Spec.Template.Metadata.Name != "db-prod-x" {
		t.Fatalf("names %q %q", doc.Metadata.Name, doc.Spec.Template.Metadata.Name)
	}
}

func TestSealNamespacePickWithoutKeysReturnsToFormWithError(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	c.projects = "default\nkube-system\nshop\n"
	m := pressSettle(t, c.open(t), "I", "enter")
	if m.dlg == nil || m.dlg.act != "sealns" {
		t.Fatalf("no picker: %v", m.dlg != nil)
	}
	m.dlg.input.SetValue("shop")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("not back on the form: status %q", m.status)
	}
	f := m.dlg.seal
	if f.probe.state == probeFound || !strings.Contains(f.certLabel(), "enter to") {
		t.Fatalf("cert row %q state %q", f.certLabel(), f.probe.state)
	}
	if !strings.Contains(ansi.Strip(m.View()), "enter to") {
		t.Fatalf("error not visible:\n%s", ansi.Strip(m.View()))
	}
	if m.sealCtl["kind-dev"] != "" {
		t.Fatalf("failed namespace remembered: %v", m.sealCtl)
	}
	m = gotoRow(t, m, "cert")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealns" {
		t.Fatalf("enter did not offer the picker again: dlg %v", m.dlg != nil)
	}
	c.keys = `{"items":[` + sealKeyItem("sealed-secrets-keynew", daysAgo(3), c.certPEM) + `]}`
	m.dlg.input.SetValue("kube-system")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.seal.probe.state != probeFound {
		t.Fatalf("second pick did not load keys: status %q", m.status)
	}
}

func TestSealSubmitWhileCheckingThatNeedsNamespaceReturnsToForm(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	m, probe := openSealPending(t, c.open(t))
	msg := runProbe(t, probe)
	m = press(t, m, "enter")
	m = deliver(t, m, msg)
	if m.dlg == nil || m.dlg.act != "sealns" || m.dlg.parent == nil {
		t.Fatalf("picker not tied to the form: status %q", m.status)
	}
	m = pressSettle(t, m, "esc")
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatal("esc did not return to the form")
	}
}

func TestSealPreviewConfirmIsLocalAndNotDanger(t *testing.T) {
	c := newSealCluster(t)
	m := c.open(t)
	m.cfg.Prod = []string{"kind-dev"}
	if !m.dangerous() {
		t.Fatal("context not treated as prod")
	}
	m = sealThrough(t, m)
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	if m.dlg.danger || !m.dlg.local {
		t.Fatalf("preview confirm danger %v local %v", m.dlg.danger, m.dlg.local)
	}
	if !strings.HasPrefix(m.dlg.ask, "generate SealedSecret YAML locally for shop/db?") || strings.Contains(m.dlg.ask, "create SealedSecret") {
		t.Fatalf("question %q", m.dlg.ask)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "local preview only — nothing is applied to the cluster or saved to disk") {
		t.Fatalf("details:\n%s", details)
	}
	view := ansi.Strip(m.View())
	if strings.Contains(view, "default no · enter does nothing") || strings.Contains(view, skull+" ▣ seal secret") || !strings.Contains(view, "y generates the local preview") {
		t.Fatalf("preview confirm still looks like a prod mutation:\n%s", view)
	}
	m = confirmSeal(t, m)
	if !m.sealPreview() {
		t.Fatalf("no preview: %q", m.status)
	}
	m = press(t, m, "A")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "apply SealedSecret") || !m.dlg.danger {
		t.Fatalf("apply confirm danger %v ask %q", m.dlg != nil && m.dlg.danger, m.dlg.ask)
	}
	if !strings.Contains(ansi.Strip(m.View()), "default no · enter does nothing") {
		t.Fatalf("apply confirm lost prod warning:\n%s", ansi.Strip(m.View()))
	}
}

func TestSealAgeUnits(t *testing.T) {
	now := time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		d    time.Duration
		want string
	}{{30 * time.Second, "0m"}, {5 * time.Minute, "5m"}, {5 * time.Hour, "5h"}, {30 * time.Hour, "30h"}, {120 * 24 * time.Hour, "120d"}, {445 * 24 * time.Hour, "445d"}} {
		if got := kube.SealAge(now.Add(-tc.d), now); got != tc.want {
			t.Errorf("%v: %q want %q", tc.d, got, tc.want)
		}
	}
	if kube.SealAge(time.Time{}, now) != "" {
		t.Fatal("zero time has an age")
	}
	_ = fmt.Sprint()
}
