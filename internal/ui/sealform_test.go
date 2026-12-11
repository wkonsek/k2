package ui

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"

	"k2/internal/config"
	"k2/internal/kube"
	"k2/internal/shell"
)

func sealFormText(m model) string {
	return ansi.Strip(m.View())
}

func writeSealCert(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func openSealPending(t *testing.T, m model) (model, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(key(t, "I"))
	m = next.(model)
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("no seal form: status %q", m.status)
	}
	return m, cmd
}

func runProbe(t *testing.T, cmd tea.Cmd) sealProbeMsg {
	t.Helper()
	if cmd == nil {
		t.Fatal("opening the seal form started no probe")
	}
	var find func(tea.Msg) (sealProbeMsg, bool)
	find = func(msg tea.Msg) (sealProbeMsg, bool) {
		switch v := msg.(type) {
		case sealProbeMsg:
			return v, true
		case tea.BatchMsg:
			for _, c := range v {
				if c == nil {
					continue
				}
				if got, ok := find(c()); ok {
					return got, true
				}
			}
		}
		return sealProbeMsg{}, false
	}
	got, ok := find(cmd())
	if !ok {
		t.Fatal("no probe message")
	}
	return got
}

func deliver(t *testing.T, m model, msg tea.Msg) model {
	t.Helper()
	next, cmd := m.Update(msg)
	return settle(t, next.(model), cmd)
}

func typeInto(t *testing.T, m model, text string) model {
	t.Helper()
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(text)})
	return next.(model)
}

func gotoRow(t *testing.T, m model, row string) model {
	t.Helper()
	for i := 0; i < 8; i++ {
		if m.dlg.seal.at() == row {
			return m
		}
		m = press(t, m, "tab")
		if m.dlg.seal.at() == "file" && row != "file" {
			m = press(t, m, "down")
		}
	}
	t.Fatalf("row %q not reachable", row)
	return m
}

func selectLocalFile(t *testing.T, m model) model {
	t.Helper()
	m = gotoRow(t, m, "cert")
	for i := 0; i < 6 && !m.dlg.seal.cert().file; i++ {
		m = press(t, m, "right")
	}
	if !m.dlg.seal.cert().file {
		t.Fatal("no local file option")
	}
	return m
}

func TestSealLocalFileOptionAlwaysPresentWithoutConfiguredCerts(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	if len(f.certs) != 2 || !f.certs[0].cluster || !f.certs[1].file {
		t.Fatalf("options %+v", f.certs)
	}
	m = press(t, m, "tab")
	if f.at() != "cert" || f.cert().file {
		t.Fatalf("row %q", f.at())
	}
	if view := sealFormText(m); !strings.Contains(view, "←→ changes") || strings.Contains(view, "certificate file") {
		t.Fatalf("view:\n%s", view)
	}
	m = press(t, m, "right")
	if !f.cert().file || f.certLabel() != "local file" {
		t.Fatalf("right did not reach local file: %+v", f.cert())
	}
	view := sealFormText(m)
	for _, want := range []string{"‹ local file ›", "certificate file", "target secret name"} {
		if !strings.Contains(view, want) {
			t.Errorf("view misses %q:\n%s", want, view)
		}
	}
	if hint := sealFormText(gotoRow(t, m, "file")); !strings.Contains(hint, "ctrl+p browses") {
		t.Fatalf("no browse hint:\n%s", hint)
	}
	m = gotoRow(t, m, "cert")
	m = press(t, m, "right")
	if !f.cert().cluster || strings.Contains(sealFormText(m), "certificate file") {
		t.Fatal("right did not wrap back to the cluster")
	}
	m = press(t, m, "left")
	if !f.cert().file {
		t.Fatal("left did not wrap to local file")
	}
	m = press(t, m, " ")
	if !f.cert().cluster {
		t.Fatal("space did not cycle")
	}
}

func TestSealLocalFileIsLastNextToConfiguredCerts(t *testing.T) {
	c := newSealCluster(t)
	path := writeSealCert(t, t.TempDir(), "prod.crt", c.certPEM)
	cfg := testEnv(t)
	cfg.SealedSecrets.Certs = map[string]string{"prod-eu-1": path}
	cfg.SealedSecrets.Cert = path
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = pressSettle(t, selectSecret(t, settle(t, next.(model), cmd), "db"), "I")
	f := m.dlg.seal
	if len(f.certs) != 4 || !f.certs[0].cluster || !f.certs[3].file || f.certs[1].file || f.certs[2].file {
		t.Fatalf("options %+v", f.certs)
	}
	for _, o := range m.sealLocalOptions() {
		if o.file || o.cluster || o.path == "" {
			t.Fatalf("fallback options must be configured paths only: %+v", o)
		}
	}
}

func TestSealLocalFileTypedPathWithTildeSeals(t *testing.T) {
	c := newSealCluster(t)
	home := t.TempDir()
	m := c.open(t)
	t.Setenv("HOME", home)
	writeSealCert(t, home, "certs/pub.pem", c.certPEM)
	m = pressSettle(t, m, "I")
	m = selectLocalFile(t, m)
	m = press(t, m, "tab")
	if m.dlg.seal.at() != "file" {
		t.Fatalf("row %q", m.dlg.seal.at())
	}
	m = typeInto(t, m, "~/certs/pub.pem")
	c.calls = nil
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: msg %q status %q", m.dlg.msg, m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	want := "local certificate " + config.HomePath(filepath.Join(home, "certs", "pub.pem"))
	if !strings.Contains(details, want) {
		t.Fatalf("details:\n%s\nwant %q", details, want)
	}
	m = confirmSeal(t, m)
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("preview %v status %q", m.sealPreview(), m.status)
	}
	for _, call := range c.calls {
		if strings.HasPrefix(call, "get services") || strings.HasPrefix(call, "get --raw") || strings.HasPrefix(call, "get secrets") && strings.Contains(call, "sealed-secrets-key") {
			t.Fatalf("local file touched the cluster: %s", call)
		}
	}
}

func TestSealLocalFileValidationKeepsTheFormOpen(t *testing.T) {
	c := newSealCluster(t)
	dir := t.TempDir()
	bad := writeSealCert(t, dir, "bad.pem", "not a certificate")
	m := pressSettle(t, c.open(t), "I")
	m = selectLocalFile(t, m)
	m = press(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || !strings.Contains(m.dlg.msg, "ctrl+p") {
		t.Fatalf("empty path: dlg %+v", m.dlg)
	}
	m = gotoRow(t, m, "file")
	m = typeInto(t, m, filepath.Join(dir, "missing.pem"))
	m = press(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || !strings.Contains(m.dlg.msg, "no such file") {
		t.Fatalf("missing file: msg %q", m.dlg.msg)
	}
	if !strings.Contains(sealFormText(m), "no such file") {
		t.Fatal("error not shown in the form")
	}
	m.dlg.seal.file.SetValue(bad)
	m = press(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.msg == "" || strings.Contains(m.dlg.msg, "no such file") {
		t.Fatalf("invalid certificate: msg %q", m.dlg.msg)
	}
	m = typeInto(t, m, "x")
	if m.dlg.msg != "" {
		t.Fatal("message survived typing")
	}
	m.dlg.seal.file.SetValue(dir)
	m = press(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.msg == "" {
		t.Fatalf("directory accepted: %+v", m.dlg)
	}
	good := writeSealCert(t, dir, "good.pem", c.certPEM)
	m.dlg.seal.file.SetValue(good)
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("valid file rejected: %+v", m.dlg)
	}
}

func TestSealConfiguredCertErrorsStayInTheForm(t *testing.T) {
	c := newSealCluster(t)
	path := writeSealCert(t, t.TempDir(), "prod.crt", "garbage")
	cfg := testEnv(t)
	cfg.SealedSecrets.Cert = path
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = pressSettle(t, selectSecret(t, settle(t, next.(model), cmd), "db"), "I", "tab", "right", "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.msg == "" {
		t.Fatalf("dlg %+v status %q", m.dlg, m.status)
	}
}

func TestSealLocalFileTabCompletesCertificates(t *testing.T) {
	c := newSealCluster(t)
	home := t.TempDir()
	m := c.open(t)
	t.Setenv("HOME", home)
	writeSealCert(t, home, "certs/alpha.pem", c.certPEM)
	writeSealCert(t, home, "certs/alpine.crt", c.certPEM)
	writeSealCert(t, home, "certs/zulu.pem", c.certPEM)
	writeSealCert(t, home, "certs/notes.txt", "x")
	m = pressSettle(t, m, "I")
	m = gotoRow(t, selectLocalFile(t, m), "file")
	f := m.dlg.seal

	m = typeInto(t, m, "~/certs/z")
	m = press(t, m, "tab")
	if f.file.Value() != "~/certs/zulu.pem" || f.at() != "file" {
		t.Fatalf("single completion: %q row %q", f.file.Value(), f.at())
	}

	f.file.SetValue("~/certs/al")
	m = press(t, m, "tab")
	if f.file.Value() != "~/certs/alp" || len(m.dlg.cands) != 2 {
		t.Fatalf("ambiguous: %q cands %v", f.file.Value(), m.dlg.cands)
	}
	if view := sealFormText(m); !strings.Contains(view, "alpha.pem") || !strings.Contains(view, "alpine.crt") {
		t.Fatalf("candidates not shown:\n%s", view)
	}
	m = press(t, m, "tab")
	first := f.file.Value()
	m = press(t, m, "tab")
	if second := f.file.Value(); first == second || !strings.HasPrefix(second, "~/certs/al") {
		t.Fatalf("tab did not cycle: %q then %q", first, second)
	}

	m.dlg.cands = nil
	f.file.SetValue("~/certs/n")
	m = press(t, m, "tab")
	if m.dlg.msg == "" || f.file.Value() != "~/certs/n" {
		t.Fatalf("txt files must not complete: %q msg %q", f.file.Value(), m.dlg.msg)
	}
	if m = typeInto(t, m, "o"); len(m.dlg.cands) != 0 {
		t.Fatal("candidates survived typing")
	}
}

func TestSealLocalFilePickerReturnsThePickedPath(t *testing.T) {
	c := newSealCluster(t)
	home := t.TempDir()
	m := c.open(t)
	t.Setenv("HOME", home)
	cert := writeSealCert(t, home, "certs/pub.pem", c.certPEM)
	writeSealCert(t, home, "certs/readme.txt", "text")
	m = pressSettle(t, m, "I")
	m = gotoRow(t, selectLocalFile(t, m), "file")
	form := m.dlg
	m = press(t, m, "ctrl+p")
	if m.dlg == nil || m.dlg.act != "fpath" || m.dlg.parent == nil || m.dlg.parent.seal != form.seal || m.dlg.what != "certificate" {
		t.Fatalf("picker %+v", m.dlg)
	}
	if !strings.Contains(sealFormText(m), "sealing certificate file") {
		t.Fatalf("picker not shown:\n%s", sealFormText(m))
	}
	if m.dlg.input.Value() != config.HomePath(home)+"/" {
		t.Fatalf("picker start %q", m.dlg.input.Value())
	}
	m.dlg.input.SetValue("~/certs/pu")
	m = press(t, m, "tab")
	if m.dlg.input.Value() != "~/certs/pub.pem" {
		t.Fatalf("picker completion %q", m.dlg.input.Value())
	}
	m.dlg.input.SetValue("~/certs/")
	m = press(t, m, "tab")
	if len(m.dlg.cands) != 0 && len(m.dlg.cands) != 1 {
		t.Fatalf("cands %v", m.dlg.cands)
	}
	m.dlg.input.SetValue("~/certs")
	m = press(t, m, "enter")
	if m.dlg.act != "fpath" || !strings.Contains(m.dlg.msg, "not a certificate file") {
		t.Fatalf("directory accepted: %+v", m.dlg)
	}
	m.dlg.input.SetValue("~/certs/readme.txt")
	m = press(t, m, "enter")
	if m.dlg.act != "sealform" || form.seal.file.Value() != config.HomePath(filepath.Join(home, "certs", "readme.txt")) {
		t.Fatalf("any existing file is allowed by the picker: %q", form.seal.file.Value())
	}
	m = press(t, m, "ctrl+p")
	m.dlg.input.SetValue("~/certs/pub.pem")
	m = press(t, m, "enter")
	f := m.dlg.seal
	if m.dlg.seal != form.seal || f.at() != "file" || f.file.Value() != config.HomePath(cert) {
		t.Fatalf("picked %q row %q dlg %v", f.file.Value(), f.at(), m.dlg.act)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("picked file did not continue: msg %q", m.dlg.msg)
	}
}

func TestSealLocalFilePickerBackKeepsThePath(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	m = gotoRow(t, selectLocalFile(t, m), "file")
	m = typeInto(t, m, "~/keep.pem")
	form := m.dlg
	m = press(t, m, "ctrl+p")
	if m.dlg.input.Value() != "~/keep.pem" {
		t.Fatalf("picker start %q", m.dlg.input.Value())
	}
	m.dlg.input.SetValue("~/other.pem")
	m = press(t, m, "esc")
	if m.dlg.seal != form.seal || form.seal.file.Value() != "~/keep.pem" || form.seal.at() != "file" {
		t.Fatalf("back changed the form: %q", form.seal.file.Value())
	}
	m = press(t, m, "ctrl+p")
	m.dlg.input.SetValue("")
	m = press(t, m, "enter")
	if m.dlg.seal != form.seal || form.seal.file.Value() != "~/keep.pem" {
		t.Fatalf("empty pick changed the form: %q", form.seal.file.Value())
	}
}

func TestSealCtrlPOnCertRowOnlyBrowsesForLocalFile(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I", "tab")
	if m = press(t, m, "ctrl+p"); m.dlg.act != "sealform" {
		t.Fatal("ctrl+p opened a picker on the cluster option")
	}
	m = press(t, m, "right")
	if m = press(t, m, "ctrl+p"); m.dlg.act != "fpath" {
		t.Fatalf("ctrl+p on the local file option did not browse: %q", m.dlg.act)
	}
}

func TestSealFormRowsGrowWithLocalFile(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	if got := strings.Join(f.rows(), ","); got != "scope,cert,ns,name,secret" {
		t.Fatalf("rows %s", got)
	}
	m = selectLocalFile(t, m)
	if got := strings.Join(f.rows(), ","); got != "scope,cert,file,ns,name,secret" {
		t.Fatalf("rows %s", got)
	}
	m = gotoRow(t, m, "secret")
	m = press(t, m, "tab")
	if f.at() != "scope" {
		t.Fatalf("tab did not wrap: %q", f.at())
	}
	m = press(t, m, "shift+tab")
	if f.at() != "secret" {
		t.Fatalf("shift+tab did not wrap: %q", f.at())
	}
	m = press(t, m, "up", "up", "up")
	if f.at() != "file" {
		t.Fatalf("up: %q", f.at())
	}
	f.row = 5
	m = press(t, m, "left")
	m = gotoRow(t, m, "cert")
	m = press(t, m, "right")
	if f.at() != "cert" || f.cert().file {
		t.Fatal("wrapped back to the cluster")
	}
}

func probeCluster(t *testing.T, c *sealCluster) (model, tea.Cmd) {
	t.Helper()
	return openSealPending(t, c.open(t))
}

func TestSealProbeShowsCheckingThenNewestKey(t *testing.T) {
	c := newSealCluster(t)
	c.keys = `{"items":[` + sealKeyItem("sealed-secrets-keyold", "2026-01-01T00:00:00Z", c.certPEM) + `,` + sealKeyItem("sealed-secrets-keynew", "2026-11-12T10:00:00Z", c.certPEM) + `]}`
	m, cmd := probeCluster(t, c)
	if got := m.dlg.seal.certLabel(); got != "current cluster (checking…)" {
		t.Fatalf("label %q", got)
	}
	if !strings.Contains(sealFormText(m), "current cluster (checking…)") {
		t.Fatalf("view:\n%s", sealFormText(m))
	}
	msg := runProbe(t, cmd)
	m = deliver(t, m, msg)
	want := "current cluster (kube-system/sealed-secrets-keynew, 2026-11-12, " + kube.SealAge(time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC), time.Now()) + ", newest)"
	if got := m.dlg.seal.certLabel(); got != want {
		t.Fatalf("label %q want %q", got, want)
	}
	view := sealFormText(m)
	if !strings.Contains(view, "sealed-secrets-keynew") || !strings.Contains(view, "2026-11-12") || strings.Contains(view, "checking") {
		t.Fatalf("view:\n%s", view)
	}
}

func TestSealProbeFallsBackToServiceCertDate(t *testing.T) {
	c := newSealCluster(t)
	m, cmd := probeCluster(t, c)
	m = deliver(t, m, runProbe(t, cmd))
	got := m.dlg.seal.certLabel()
	if !strings.HasPrefix(got, "current cluster (kube-system/sealed-secrets-controller /v1/cert.pem, 20") || m.dlg.seal.probe.state != probeFound {
		t.Fatalf("label %q", got)
	}
}

func TestSealProbeUsesConfiguredControllerNamespace(t *testing.T) {
	c := newSealCluster(t)
	cfg := testEnv(t)
	cfg.SealedSecrets.ControllerNamespace = "kube-system"
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	c.calls = nil
	m, pcmd := openSealPending(t, m)
	m = deliver(t, m, runProbe(t, pcmd))
	if m.dlg.seal.probe.state != probeFound || !strings.Contains(m.dlg.seal.certLabel(), "kube-system") {
		t.Fatalf("label %q", m.dlg.seal.certLabel())
	}
	for _, call := range c.calls {
		if strings.Contains(call, "--all-namespaces") {
			t.Fatalf("discovery ran although the namespace is configured: %s", call)
		}
	}
}

func TestSealProbeUsesRememberedNamespace(t *testing.T) {
	c := newSealCluster(t)
	m := c.open(t)
	m.sealCtl = map[string]string{"kind-dev": "kube-system"}
	c.calls = nil
	m, cmd := openSealPending(t, m)
	m = deliver(t, m, runProbe(t, cmd))
	if m.dlg.seal.probe.state != probeFound {
		t.Fatalf("label %q", m.dlg.seal.certLabel())
	}
	for _, call := range c.calls {
		if strings.Contains(call, "--all-namespaces") {
			t.Fatalf("discovery ran although a namespace is remembered: %s", call)
		}
	}
}

func TestSealProbeControllerNotFoundOffersNamespacePicker(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	c.projects = `{"items":[{"metadata":{"name":"kube-system"}},{"metadata":{"name":"shop"}}]}`
	m, cmd := probeCluster(t, c)
	m = deliver(t, m, runProbe(t, cmd))
	want := "current cluster (controller not found — enter to pick namespace)"
	if got := m.dlg.seal.certLabel(); got != want {
		t.Fatalf("label %q", got)
	}
	if !strings.Contains(sealFormText(m), "controller not found") {
		t.Fatalf("view:\n%s", sealFormText(m))
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealns" {
		t.Fatalf("enter did not offer the namespace picker: status %q", m.status)
	}
}

func TestSealProbeSeveralControllers(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[{"metadata":{"name":"sealed-secrets-controller","namespace":"kube-system","labels":{"app.kubernetes.io/name":"sealed-secrets"}},"spec":{"ports":[{"name":"http","port":8080}]}},{"metadata":{"name":"sealed-secrets","namespace":"tools","labels":{"app.kubernetes.io/name":"sealed-secrets"}},"spec":{"ports":[{"name":"http","port":8080}]}}]}`
	m, cmd := probeCluster(t, c)
	m = deliver(t, m, runProbe(t, cmd))
	if got := m.dlg.seal.certLabel(); got != "current cluster (several controllers found — enter to pick namespace)" {
		t.Fatalf("label %q", got)
	}
}

func TestSealProbeForbiddenListing(t *testing.T) {
	c := newSealCluster(t)
	base := c.fake()
	fake := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if strings.HasPrefix(strings.Join(r.Args, " "), "get services ") {
			return shell.Fail(1, `Error from server (Forbidden): services is forbidden: User "x" cannot list resource "services" in API group "" at the cluster scope`)
		}
		return base.Handler(r)
	}}
	m := newTestModel(t, testEnv(t), fake)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	m, pcmd := openSealPending(t, m)
	m = deliver(t, m, runProbe(t, pcmd))
	if got := m.dlg.seal.certLabel(); got != "current cluster (controller lookup forbidden — enter to pick namespace)" {
		t.Fatalf("label %q", got)
	}
}

func TestSealProbeRememberedNamespaceGone(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	m := c.open(t)
	m.sealCtl = map[string]string{"kind-dev": "gone"}
	m, cmd := openSealPending(t, m)
	m = deliver(t, m, runProbe(t, cmd))
	if got := m.dlg.seal.certLabel(); got != "current cluster (no controller service in gone — enter to pick namespace)" {
		t.Fatalf("label %q", got)
	}
}

func TestSealProbeControllerWithoutReadableKey(t *testing.T) {
	c := newSealCluster(t)
	base := c.fake()
	fake := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		if strings.HasPrefix(strings.Join(r.Args, " "), "get --raw ") {
			return shell.Fail(1, "denied")
		}
		return base.Handler(r)
	}}
	m := newTestModel(t, testEnv(t), fake)
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	m, pcmd := openSealPending(t, m)
	m = deliver(t, m, runProbe(t, pcmd))
	if got := m.dlg.seal.certLabel(); got != "current cluster (no readable sealing key in kube-system — enter to retry)" {
		t.Fatalf("label %q", got)
	}
}

func TestSealProbeNeverBlocksTypingOrSwitchingToLocalFile(t *testing.T) {
	c := newSealCluster(t)
	m, _ := probeCluster(t, c)
	m = press(t, m, "tab", "right")
	if !m.dlg.seal.cert().file || m.dlg.seal.probe.state != probeChecking {
		t.Fatal("could not switch to the local file while probing")
	}
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "-x")
	if m.dlg.seal.name.Value() != "db-x" {
		t.Fatalf("typing blocked: %q", m.dlg.seal.name.Value())
	}
}

func TestSealLocalFileSubmitDoesNotWaitForTheProbe(t *testing.T) {
	c := newSealCluster(t)
	path := writeSealCert(t, t.TempDir(), "pub.pem", c.certPEM)
	m, probe := probeCluster(t, c)
	c.calls = nil
	m = selectLocalFile(t, m)
	m = gotoRow(t, m, "file")
	m = typeInto(t, m, path)
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" || !strings.Contains(strings.Join(m.dlg.details, "\n"), "local certificate") {
		t.Fatalf("did not proceed with the local file: %+v", m.dlg)
	}
	if len(c.calls) != 0 {
		t.Fatalf("submit contacted the cluster: %v", c.calls)
	}
	ask := m.dlg
	m = deliver(t, m, runProbe(t, probe))
	if m.dlg != ask {
		t.Fatal("the late probe disturbed the confirm dialog")
	}
	m = confirmSeal(t, m)
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("status %q", m.status)
	}
}

func TestSealClusterSubmitWhileProbingResolvesItself(t *testing.T) {
	c := newSealCluster(t)
	m, _ := probeCluster(t, c)
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" || !strings.Contains(strings.Join(m.dlg.details, "\n"), "controller kube-system/sealed-secrets-controller") {
		t.Fatalf("status %q dlg %+v", m.status, m.dlg)
	}
}

func TestSealClusterSubmitReusesTheProbedCertificate(t *testing.T) {
	c := newSealCluster(t)
	c.keys = `{"items":[` + sealKeyItem("sealed-secrets-keynew", "2026-11-12T10:00:00Z", c.certPEM) + `]}`
	m, cmd := probeCluster(t, c)
	m = deliver(t, m, runProbe(t, cmd))
	c.calls = nil
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" || !strings.Contains(strings.Join(m.dlg.details, "\n"), "sealing key kube-system/sealed-secrets-keynew") {
		t.Fatalf("no confirm: %+v", m.dlg)
	}
	if len(c.calls) != 0 {
		t.Fatalf("the cluster was asked again: %v", c.calls)
	}
}

func TestSealProbeIgnoredAfterTheDialogIsClosed(t *testing.T) {
	c := newSealCluster(t)
	m, cmd := probeCluster(t, c)
	msg := runProbe(t, cmd)
	m = press(t, m, "esc")
	if m.dlg != nil {
		t.Fatal("esc did not close the form")
	}
	m = deliver(t, m, msg)
	if m.dlg != nil {
		t.Fatal("a late probe reopened a dialog")
	}
}

func TestSealProbeIgnoredWhenReopenedForAnotherSecret(t *testing.T) {
	c := newSealCluster(t)
	c.secretCluster.data["api"] = map[string]string{"token": "t"}
	m, cmd := probeCluster(t, c)
	stale := runProbe(t, cmd)
	staleSeq := m.dlg.seq
	m = press(t, m, "esc")
	m = selectSecret(t, m, "api")
	m, cmd2 := openSealPending(t, m)
	if m.dlg.name != "api" || m.dlg.seq == staleSeq {
		t.Fatalf("dialog %q seq %d vs %d", m.dlg.name, m.dlg.seq, staleSeq)
	}
	stale.state, stale.src.Brief = probeFound, "kube-system/stale-key, 2000-01-01"
	m = deliver(t, m, stale)
	if m.dlg.seal.probe.state != probeChecking || strings.Contains(sealFormText(m), "stale-key") {
		t.Fatalf("stale probe applied: %q", m.dlg.seal.certLabel())
	}
	m = deliver(t, m, runProbe(t, cmd2))
	if m.dlg.seal.probe.state != probeFound {
		t.Fatalf("fresh probe not applied: %q", m.dlg.seal.certLabel())
	}
}

func TestSealProbeResultLandsInTheFormBehindThePicker(t *testing.T) {
	c := newSealCluster(t)
	m, cmd := probeCluster(t, c)
	msg := runProbe(t, cmd)
	m = gotoRow(t, selectLocalFile(t, m), "file")
	form := m.dlg
	m = press(t, m, "ctrl+p")
	if m.dlg.act != "fpath" {
		t.Fatal("no picker")
	}
	m = deliver(t, m, msg)
	if m.dlg.act != "fpath" || form.seal.probe.state != probeFound {
		t.Fatalf("probe lost while the picker is open: %q", form.seal.probe.state)
	}
	m = press(t, m, "esc")
	m = press(t, m, "shift+tab", "left")
	if !strings.Contains(m.dlg.seal.certLabel(), "kube-system") {
		t.Fatalf("label %q", m.dlg.seal.certLabel())
	}
}

func TestSealProbeLabelSurvivesCyclingTheCertificateOptions(t *testing.T) {
	c := newSealCluster(t)
	c.keys = `{"items":[` + sealKeyItem("sealed-secrets-keya", "2026-11-12T10:00:00Z", c.certPEM) + `]}`
	m, cmd := probeCluster(t, c)
	m = deliver(t, m, runProbe(t, cmd))
	m = press(t, m, "tab", "right", "right")
	if view := sealFormText(m); !strings.Contains(view, "sealed-secrets-keya") || !strings.Contains(view, "2026-11-12") {
		t.Fatalf("label lost after cycling:\n%s", view)
	}
}

func TestSealSecretNameDefaultsToTargetName(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	if f.name.Value() != "db" || f.secret.Value() != "db" || f.secretEdited {
		t.Fatalf("name %q secret %q edited %v", f.name.Value(), f.secret.Value(), f.secretEdited)
	}
	view := sealFormText(m)
	nameAt := strings.Index(view, "target name")
	secretAt := strings.Index(view, "target secret name")
	if nameAt < 0 || secretAt < nameAt {
		t.Fatalf("secret row not below the name row:\n%s", view)
	}
	if strings.Contains(view, "names the Secret") {
		t.Fatal("note shown while the names match")
	}
}

func TestSealSecretNameTracksTargetNameUntilEdited(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	f := m.dlg.seal
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "-prod")
	if f.name.Value() != "db-prod" || f.secret.Value() != "db-prod" {
		t.Fatalf("name %q secret %q", f.name.Value(), f.secret.Value())
	}
	m = press(t, m, "backspace", "backspace")
	if f.secret.Value() != "db-pr" {
		t.Fatalf("secret %q", f.secret.Value())
	}
	m = press(t, m, "left")
	if f.secretEdited {
		t.Fatal("moving the cursor counts as an edit")
	}
	m = gotoRow(t, m, "secret")
	m = press(t, m, "left", "right")
	if f.secretEdited {
		t.Fatal("cursor movement in the secret row counts as an edit")
	}
	m = typeInto(t, m, "!")
	if !f.secretEdited || f.secret.Value() != "db-pr!" {
		t.Fatalf("secret %q edited %v", f.secret.Value(), f.secretEdited)
	}
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "zzz")
	if f.secret.Value() != "db-pr!" {
		t.Fatalf("secret name still tracked after a manual edit: %q", f.secret.Value())
	}
	if view := sealFormText(m); !strings.Contains(view, "names the Secret after target name") {
		t.Fatalf("missing note:\n%s", view)
	}
}

func TestSealSecretNameEmptyFallsBackToTargetName(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "-eu")
	m = gotoRow(t, m, "secret")
	for i := 0; i < 20; i++ {
		m = press(t, m, "backspace")
	}
	if m.dlg.seal.secret.Value() != "" {
		t.Fatalf("secret %q", m.dlg.seal.secret.Value())
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: %+v", m.dlg)
	}
	if !strings.Contains(strings.Join(m.dlg.details, "\n"), "secret name") || !strings.Contains(strings.Join(m.dlg.details, "\n"), "db-eu") {
		t.Fatalf("details %v", m.dlg.details)
	}
	m = confirmSeal(t, m)
	var doc sealedSecretDoc
	if err := yaml.Unmarshal([]byte(m.logText), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Metadata.Name != "db-eu" || doc.Spec.Template.Metadata.Name != "db-eu" {
		t.Fatalf("names %q %q", doc.Metadata.Name, doc.Spec.Template.Metadata.Name)
	}
}

type sealedSecretDoc struct {
	Metadata struct {
		Name      string `yaml:"name"`
		Namespace string `yaml:"namespace"`
	} `yaml:"metadata"`
	Spec struct {
		EncryptedData map[string]string `yaml:"encryptedData"`
		Template      struct {
			Metadata struct {
				Name      string `yaml:"name"`
				Namespace string `yaml:"namespace"`
			} `yaml:"metadata"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

func TestSealSecretNameOverrideIsIndependentInGeneratedYAML(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	m = press(t, m, "right")
	if m.dlg.seal.scope() != "strict" {
		t.Fatalf("scope %q", m.dlg.seal.scope())
	}
	m = gotoRow(t, m, "name")
	m = typeInto(t, m, "-prod")
	m = gotoRow(t, m, "secret")
	for i := 0; i < 10; i++ {
		m = press(t, m, "backspace")
	}
	m = typeInto(t, m, "app-credentials")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: %+v", m.dlg)
	}
	details := strings.Join(m.dlg.details, "\n")
	for _, want := range []string{"shop/db-prod", "app-credentials", "strict"} {
		if !strings.Contains(details, want) {
			t.Errorf("details miss %q:\n%s", want, details)
		}
	}
	m = confirmSeal(t, m)
	var doc sealedSecretDoc
	if err := yaml.Unmarshal([]byte(m.logText), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Metadata.Name != "db-prod" || doc.Metadata.Namespace != "shop" {
		t.Fatalf("sealed secret %q/%q", doc.Metadata.Namespace, doc.Metadata.Name)
	}
	if doc.Spec.Template.Metadata.Name != "app-credentials" {
		t.Fatalf("template name %q", doc.Spec.Template.Metadata.Name)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if len(ct) < 2 {
		t.Fatal("no ciphertext")
	}
	if got := c.decrypt(t, m.logText, "password", "shop/db-prod"); got != "hunter2" {
		t.Fatalf("the strict label must be namespace/SealedSecret name: %q", got)
	}
}

func TestSealSecretNameKeepsNamespaceWideLabelOnNamespace(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I", "right", "right")
	if m.dlg.seal.scope() != "namespace-wide" {
		t.Fatalf("scope %q", m.dlg.seal.scope())
	}
	m = gotoRow(t, m, "secret")
	m = typeInto(t, m, "-copy")
	m = confirmSeal(t, pressSettle(t, m, "enter"))
	var doc sealedSecretDoc
	if err := yaml.Unmarshal([]byte(m.logText), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Metadata.Name != "db" || doc.Spec.Template.Metadata.Name != "db-copy" {
		t.Fatalf("names %q %q", doc.Metadata.Name, doc.Spec.Template.Metadata.Name)
	}
	if got := c.decrypt(t, m.logText, "password", "shop"); got != "hunter2" {
		t.Fatalf("decrypted %q", got)
	}
}
