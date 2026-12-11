package ui

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"
	"gopkg.in/yaml.v3"

	"k2/internal/shell"
)

type sealCluster struct {
	secretCluster
	priv     *rsa.PrivateKey
	certPEM  string
	services string
	keys     string
	projects string
	applied  []string
	calls    []string
}

func newSealCluster(t *testing.T) *sealCluster {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "sealed-secret"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return &sealCluster{
		secretCluster: secretCluster{data: map[string]map[string]string{"db": {"password": "hunter2"}}},
		priv:          priv,
		certPEM:       string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		services:      `{"items":[{"metadata":{"name":"sealed-secrets-controller","namespace":"kube-system","labels":{"app.kubernetes.io/name":"sealed-secrets"}},"spec":{"ports":[{"name":"http","port":8080}]}}]}`,
	}
}

func (c *sealCluster) fake() *shell.Fake {
	base := c.secretCluster.fake()
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		j := strings.Join(r.Args, " ")
		c.calls = append(c.calls, j)
		switch {
		case strings.HasPrefix(j, "get services "):
			return shell.OK(c.services)
		case strings.HasPrefix(j, "get secrets ") && strings.Contains(j, "sealed-secrets-key"):
			if strings.Contains(j, "-o name") {
				if c.keys == "" || strings.Contains(c.keys, `"items":[]`) {
					return shell.OK("")
				}
				return shell.OK("secret/sealed-secrets-key1")
			}
			if c.keys == "" {
				return shell.OK(`{"items":[]}`)
			}
			return shell.OK(c.keys)
		case strings.Contains(j, "get projects") || strings.Contains(j, "get ns -o"):
			return shell.OK(c.projects)
		case strings.HasPrefix(j, "get --raw "):
			if strings.Contains(j, "/proxy/v1/cert.pem") {
				return shell.OK(c.certPEM)
			}
			return shell.Fail(1, "NotFound")
		case strings.HasPrefix(j, "get deployments "):
			return shell.OK("")
		case r.Args[0] == "apply":
			c.applied = append(c.applied, r.Stdin)
			return shell.OK("sealedsecret.bitnami.com/db created")
		}
		return base.Handler(r)
	}}
}

func (c *sealCluster) open(t *testing.T) model {
	t.Helper()
	m := newTestModel(t, testEnv(t), c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = settle(t, next.(model), cmd)
	return selectSecret(t, m, "db")
}

func (c *sealCluster) decrypt(t *testing.T, doc, key, label string) string {
	t.Helper()
	var sealed struct {
		Spec struct {
			EncryptedData map[string]string `yaml:"encryptedData"`
		} `yaml:"spec"`
	}
	if err := yaml.Unmarshal([]byte(doc), &sealed); err != nil {
		t.Fatal(err)
	}
	ct, err := base64.StdEncoding.DecodeString(sealed.Spec.EncryptedData[key])
	if err != nil || len(ct) < 2 {
		t.Fatalf("encryptedData[%s]: %v", key, err)
	}
	n := int(binary.BigEndian.Uint16(ct))
	session, err := rsa.DecryptOAEP(sha256.New(), nil, c.priv, ct[2:2+n], []byte(label))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := sealOpen(session, ct[2+n:])
	if err != nil {
		t.Fatal(err)
	}
	return plain
}

func sealOpen(session, sealed []byte) (string, error) {
	block, err := aes.NewCipher(session)
	if err != nil {
		return "", err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	plain, err := aead.Open(nil, make([]byte, aead.NonceSize()), sealed, nil)
	return string(plain), err
}

func TestSealFromListPreviewsSealedSecret(t *testing.T) {
	c := newSealCluster(t)
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	if m.stage != "view" || !m.sealPreview() || m.subject != "sealed shop/db" {
		t.Fatalf("stage %q subject %q status %q", m.stage, m.subject, m.status)
	}
	for _, want := range []string{"apiVersion: bitnami.com/v1alpha1", "kind: SealedSecret", "name: db", "namespace: shop", "encryptedData:", "password: "} {
		if !strings.Contains(m.logText, want) {
			t.Errorf("preview misses %q:\n%s", want, m.logText)
		}
	}
	if strings.Contains(m.logText, "hunter2") {
		t.Fatalf("plaintext in preview:\n%s", m.logText)
	}
	if got := c.decrypt(t, m.logText, "password", ""); got != "hunter2" {
		t.Fatalf("decrypted %q", got)
	}
	if !strings.Contains(m.status, "controller kube-system/sealed-secrets-controller /v1/cert.pem") || !strings.Contains(m.status, "cluster-wide") {
		t.Fatalf("status %q", m.status)
	}
	legend := ansi.Strip(m.legend())
	for _, want := range []string{"s save", "Y copy", "A apply"} {
		if !strings.Contains(legend, want) {
			t.Errorf("legend %q misses %q", legend, want)
		}
	}
	if !strings.Contains(ansi.Strip(m.View()), "sealed with controller kube-system/sealed-secrets-controller") {
		t.Fatalf("view lacks the source:\n%s", ansi.Strip(m.View()))
	}
	if back := press(t, m, "q"); back.stage != "res" || back.sealPreview() {
		t.Fatalf("back: stage %q", back.stage)
	}
}

func TestSealFromDecodedView(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "x")
	if m.secretMode() != "decoded" || !strings.Contains(ansi.Strip(m.legend()), "I seal") {
		t.Fatalf("mode %q legend %q", m.secretMode(), ansi.Strip(m.legend()))
	}
	m = confirmSeal(t, sealThrough(t, m))
	if !m.sealPreview() || m.secretMode() != "" || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("stage %q preview %v status %q", m.stage, m.sealPreview(), m.status)
	}
}

func TestSealWithLocalCertSkipsCluster(t *testing.T) {
	c := newSealCluster(t)
	path := filepath.Join(t.TempDir(), "pub.pem")
	if err := os.WriteFile(path, []byte(c.certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testEnv(t)
	cfg.SealedSecrets.Cert = path
	cfg.SealedSecrets.Scope = "namespace-wide"
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	m = pressSettle(t, m, "I")
	c.calls = nil
	m = pressSettle(t, m, "tab", "right", "enter")
	m = confirmSeal(t, m)
	if !m.sealPreview() || !strings.Contains(m.status, "certificate "+path) || !strings.Contains(m.status, "namespace-wide") {
		t.Fatalf("status %q", m.status)
	}
	for _, call := range c.calls {
		if strings.HasPrefix(call, "get services") || strings.HasPrefix(call, "get --raw") {
			t.Fatalf("asked the cluster for the certificate: %s", call)
		}
	}
	if got := c.decrypt(t, m.logText, "password", "shop"); got != "hunter2" {
		t.Fatalf("decrypted %q", got)
	}
	if !strings.Contains(m.logText, "sealedsecrets.bitnami.com/namespace-wide") {
		t.Fatalf("missing scope annotation:\n%s", m.logText)
	}
}

func TestSealWithoutControllerStaysOnListAndSuggestsConfig(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	m := sealThrough(t, c.open(t))
	if m.stage != "res" || m.sealPreview() || m.load.active() {
		t.Fatalf("stage %q preview %v loading %v", m.stage, m.sealPreview(), m.load.active())
	}
	if m.dlg == nil || m.dlg.act != "sealns" || !strings.Contains(m.status, "controller not found") {
		t.Errorf("dlg %v status %q", m.dlg != nil && m.dlg.act == "sealns", m.status)
	}
}

func TestSealIgnoredOutsideSecrets(t *testing.T) {
	c := newSealCluster(t)
	m := newTestModel(t, testEnv(t), c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("configmaps")
	m = press(t, settle(t, next.(model), cmd), "I")
	if m.sealPreview() || m.load.active() {
		t.Fatal("I sealed something that is not a secret")
	}
}

func TestSealSaveWritesDefaultFileThenAsksBeforeOverwriting(t *testing.T) {
	c := newSealCluster(t)
	dir := t.TempDir()
	t.Chdir(dir)
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	m = pressSettle(t, m, "s")
	if m.dlg == nil || m.dlg.act != "sealsave" || m.dlg.input.Value() != "db-sealed.yaml" {
		t.Fatalf("dialog %+v", m.dlg)
	}
	m = press(t, m, "enter")
	if m.dlg != nil || !strings.HasPrefix(m.status, "saved ") {
		t.Fatalf("dlg %v status %q", m.dlg, m.status)
	}
	got, err := os.ReadFile(filepath.Join(dir, "db-sealed.yaml"))
	if err != nil || string(got) != m.logText {
		t.Fatalf("file %v: %q", err, got)
	}

	m = press(t, m, "s", "enter")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "overwrite") {
		t.Fatalf("no overwrite question: %+v", m.dlg)
	}
	if again := press(t, m, "esc"); again.dlg == nil || again.dlg.act != "sealsave" {
		t.Fatalf("esc did not return to the path: %+v", again.dlg)
	}
	if err := os.WriteFile(filepath.Join(dir, "db-sealed.yaml"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	m = press(t, m, "y")
	if got, _ := os.ReadFile(filepath.Join(dir, "db-sealed.yaml")); string(got) != m.logText {
		t.Fatalf("not overwritten: %q", got)
	}
}

func TestSealSaveToTypedPath(t *testing.T) {
	c := newSealCluster(t)
	home := t.TempDir()
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	m = pressSettle(t, m, "s")
	t.Setenv("HOME", home)
	m.dlg.input.SetValue("~/out/sealed.yaml")
	m = press(t, m, "enter")
	if _, err := os.Stat(filepath.Join(home, "out", "sealed.yaml")); err != nil {
		t.Fatalf("%v (status %q)", err, m.status)
	}
	m = confirmSeal(t, sealThrough(t, c.open(t)))
	m = pressSettle(t, m, "s")
	m.dlg.input.SetValue("   ")
	if m = press(t, m, "enter"); m.dlg == nil || m.dlg.msg == "" {
		t.Fatal("blank path accepted")
	}
}

func TestSealCopySendsTheYAML(t *testing.T) {
	c := newSealCluster(t)
	var got string
	old := clipboardRun
	t.Cleanup(func() { clipboardRun = old })
	clipboardRun = func(mode, text string) (string, error) { got = text; return "test", nil }
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	next, cmd := m.Update(key(t, "Y"))
	m = settle(t, next.(model), cmd)
	if got != m.logText || !strings.Contains(m.status, "copied sealed secret db") {
		t.Fatalf("copied %q status %q", got, m.status)
	}
}

func TestSealApplyAsksThenApplies(t *testing.T) {
	c := newSealCluster(t)
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	m = press(t, m, "A")
	if m.dlg == nil || !strings.Contains(m.dlg.ask, "apply SealedSecret shop/db") {
		t.Fatalf("dialog %+v", m.dlg)
	}
	if len(c.applied) != 0 {
		t.Fatal("applied before confirming")
	}
	next, cmd := m.Update(key(t, "y"))
	m = settle(t, next.(model), cmd)
	if len(c.applied) != 1 || !strings.Contains(c.applied[0], "kind: SealedSecret") {
		t.Fatalf("applied %v", c.applied)
	}
	if !strings.Contains(m.status, "sealedsecret.bitnami.com/db created") {
		t.Fatalf("status %q", m.status)
	}
}

func TestSealApplyBlockedInReadOnly(t *testing.T) {
	c := newSealCluster(t)
	m := confirmSeal(t, sealThrough(t, c.open(t)))
	m.readOnly = true
	m = press(t, m, "A")
	if m.dlg != nil || !strings.Contains(m.status, "read-only") {
		t.Fatalf("dlg %v status %q", m.dlg, m.status)
	}
	m = press(t, m, "s")
	if m.dlg == nil || m.dlg.act != "sealsave" {
		t.Fatal("saving a local file is blocked in read-only")
	}
}

func TestSealKeyIsRebindable(t *testing.T) {
	c := newSealCluster(t)
	cfg := testEnv(t)
	cfg.Keys.Seal = []string{"ctrl+e"}
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	if got := press(t, m, "I"); got.load.active() || got.sealPreview() {
		t.Fatal("old key still seals")
	}
	m = pressSettle(t, m, "ctrl+e")
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("new key did not seal: stage %q status %q", m.stage, m.status)
	}
}

func sealTestKeyFor(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "sealed-secret"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func sealKeyItem(name, created, certPEM string) string {
	return `{"metadata":{"name":"` + name + `","namespace":"kube-system","creationTimestamp":"` + created + `"},"data":{"tls.crt":"` + base64.StdEncoding.EncodeToString([]byte(certPEM)) + `"}}`
}

func sealThrough(t *testing.T, m model, keys ...string) model {
	t.Helper()
	m = pressSettle(t, m, "I")
	m = pressSettle(t, m, keys...)
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("no seal form: dlg %v status %q", m.dlg != nil, m.status)
	}
	m = pressSettle(t, m, "enter")
	return m
}

func confirmSeal(t *testing.T, m model) model {
	t.Helper()
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm dialog: status %q", m.status)
	}
	return pressSettle(t, m, "y")
}

func TestSealFormDefaultsToClusterWideAndShowsRows(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.seal.scope() != "cluster-wide" {
		t.Fatalf("form %+v", m.dlg)
	}
	view := ansi.Strip(m.View())
	for _, want := range []string{"scope", "cluster-wide", "certificate", "current cluster", "target namespace", "target name"} {
		if !strings.Contains(view, want) {
			t.Errorf("form misses %q:\n%s", want, view)
		}
	}
	m = press(t, m, "right")
	if m.dlg.seal.scope() != "strict" {
		t.Fatalf("right did not cycle scope: %q", m.dlg.seal.scope())
	}
	m = press(t, m, "left", "left")
	if m.dlg.seal.scope() != "namespace-wide" {
		t.Fatalf("left did not cycle scope: %q", m.dlg.seal.scope())
	}
}

func TestSealFormScopeStrictUsesTargetLabel(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I", "right")
	m = press(t, m, "tab", "tab")
	for range "shop" {
		m = press(t, m, "backspace")
	}
	m = press(t, m, "p", "a", "y", "m", "e", "n", "t", "s")
	m = press(t, m, "tab")
	m = press(t, m, "-", "p", "r", "o", "d")
	if got := m.dlg.seal.ns.Value() + "/" + m.dlg.seal.name.Value(); got != "payments/db-prod" {
		t.Fatalf("target %q", got)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	for _, want := range []string{"target", "payments/db-prod", "scope", "strict", "certificate", "controller kube-system/sealed-secrets-controller /v1/cert.pem", "source", "shop/db"} {
		if !strings.Contains(details, want) {
			t.Errorf("confirm misses %q:\n%s", want, details)
		}
	}
	m = pressSettle(t, m, "y")
	if !m.sealPreview() || m.subject != "sealed payments/db-prod" {
		t.Fatalf("preview %v subject %q status %q", m.sealPreview(), m.subject, m.status)
	}
	if !strings.Contains(m.logText, "namespace: payments") || !strings.Contains(m.logText, "name: db-prod") {
		t.Fatalf("yaml:\n%s", m.logText)
	}
	if got := c.decrypt(t, m.logText, "password", "payments/db-prod"); got != "hunter2" {
		t.Fatalf("decrypted %q", got)
	}
}

func TestSealUsesNewestKeySecretBeforeServiceProxy(t *testing.T) {
	c := newSealCluster(t)
	c.keys = `{"items":[` + sealKeyItem("sealed-secrets-keyold", "2026-01-01T00:00:00Z", c.certPEM) + `,` + sealKeyItem("sealed-secrets-keynew", "2026-11-01T00:00:00Z", c.certPEM) + `]}`
	m := sealThrough(t, c.open(t))
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "sealing key kube-system/sealed-secrets-keynew (created 2026-11-01 00:00 UTC, ") || !strings.Contains(details, "newest)") {
		t.Fatalf("confirm details:\n%s", details)
	}
	for _, call := range c.calls {
		if strings.HasPrefix(call, "get --raw") {
			t.Fatal("used the service proxy although a key secret was readable")
		}
	}
	m = pressSettle(t, m, "y")
	if !m.sealPreview() || !strings.Contains(m.status, "sealing key kube-system/sealed-secrets-keynew") {
		t.Fatalf("status %q", m.status)
	}
}

func TestSealClusterFailsFallsBackToLocalCert(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	path := filepath.Join(t.TempDir(), "prod.crt")
	if err := os.WriteFile(path, []byte(c.certPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testEnv(t)
	cfg.SealedSecrets.Certs = map[string]string{"prod-eu-1": path}
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	m = sealThrough(t, m)
	if m.dlg == nil || m.dlg.act != "sealns" {
		t.Fatalf("expected namespace picker, dlg %v", m.dlg != nil)
	}
	c.keys = `{"items":[{"metadata":{"name":"sealed-secrets-key1","namespace":"kube-system","creationTimestamp":"2026-11-01T00:00:00Z"},"data":{}}]}`
	m.dlg.input.SetValue("kube-system")
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" || m.dlg.seal.probe.state != probeNoKey {
		t.Fatalf("expected the seal form with the key error: dlg %v status %q", m.dlg != nil, m.status)
	}
	if !strings.Contains(m.dlg.seal.certLabel(), "no readable sealing key in kube-system") {
		t.Fatalf("cert row %q", m.dlg.seal.certLabel())
	}
	m = gotoRow(t, m, "cert")
	for i := 0; i < 4 && m.dlg.seal.cert().cluster; i++ {
		m = press(t, m, "right")
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm for the local cert: status %q", m.status)
	}
	details := strings.Join(m.dlg.details, "\n")
	if !strings.Contains(details, "local certificate "+path) {
		t.Fatalf("confirm details:\n%s", details)
	}
	m = pressSettle(t, m, "y")
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("preview %v status %q", m.sealPreview(), m.status)
	}
}

func TestSealPicksLocalCertFromAnotherContext(t *testing.T) {
	c := newSealCluster(t)
	prodPriv, prodPEM := sealTestKeyFor(t)
	path := filepath.Join(t.TempDir(), "prod.crt")
	if err := os.WriteFile(path, []byte(prodPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := testEnv(t)
	cfg.SealedSecrets.Certs = map[string]string{"prod-eu-1": path}
	m := newTestModel(t, cfg, c.fake())
	m.kubeconfig, m.context, m.namespace = "/kc", "kind-dev", "shop"
	next, cmd := m.openResource("secrets")
	m = selectSecret(t, settle(t, next.(model), cmd), "db")
	m = pressSettle(t, m, "I", "tab", "right")
	if got := m.dlg.seal.cert().label; !strings.HasPrefix(got, "prod-eu-1: ") {
		t.Fatalf("cert row %q", got)
	}
	c.calls = nil
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" || !strings.Contains(strings.Join(m.dlg.details, "\n"), "local certificate "+path) {
		t.Fatalf("confirm %v", m.dlg != nil)
	}
	for _, call := range c.calls {
		if strings.HasPrefix(call, "get services") || strings.HasPrefix(call, "get secrets") {
			t.Fatalf("looked at the cluster although a local cert was chosen: %s", call)
		}
	}
	m = pressSettle(t, m, "y")
	c.priv = prodPriv
	if !m.sealPreview() || c.decrypt(t, m.logText, "password", "") != "hunter2" {
		t.Fatalf("preview %v", m.sealPreview())
	}
}

func TestSealNamespacePickerRemembersPerContext(t *testing.T) {
	c := newSealCluster(t)
	c.services = `{"items":[]}`
	c.projects = "default\nkube-system\nshop\n"
	m := sealThrough(t, c.open(t))
	if m.dlg == nil || m.dlg.act != "sealns" || strings.Join(m.dlg.options, ",") != "default,kube-system,shop" {
		t.Fatalf("picker %+v", m.dlg)
	}
	m = press(t, m, "k", "u", "b", "e")
	if got := strings.Join(m.dlg.options, ","); got != "kube-system" {
		t.Fatalf("filtered %q", got)
	}
	c.services = `{"items":[{"metadata":{"name":"sealed-secrets","namespace":"kube-system"},"spec":{"ports":[{"name":"http","port":8080}]}}]}`
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.act != "sealform" {
		t.Fatalf("namespace pick did not return to the seal form: status %q", m.status)
	}
	m = pressSettle(t, m, "enter")
	if m.dlg == nil || m.dlg.ask == "" {
		t.Fatalf("no confirm: status %q", m.status)
	}
	if m.sealCtl["kind-dev"] != "kube-system/sealed-secrets" {
		t.Fatalf("remembered %v", m.sealCtl)
	}
}

func TestSealReadOnlyStillSeals(t *testing.T) {
	c := newSealCluster(t)
	m := c.open(t)
	m.readOnly = true
	m = confirmSeal(t, sealThrough(t, m))
	if !m.sealPreview() {
		t.Fatalf("read-only blocked sealing: status %q", m.status)
	}
}

func TestZoomKeepsTheViewLegendAndSwapsFullForSplit(t *testing.T) {
	c := newSealCluster(t)
	m := c.open(t)
	if m.stage != "res" {
		t.Fatalf("stage %q", m.stage)
	}
	m.width = 400
	split := ansi.Strip(m.legend())
	for _, want := range []string{"describe", "decode", "I seal", "copy to ns", "Z full", "? help"} {
		if !strings.Contains(split, want) {
			t.Fatalf("split legend %q misses %q", split, want)
		}
	}
	m.zoom = true
	zoomed := ansi.Strip(m.legend())
	for _, want := range []string{"describe", "decode", "I seal", "copy to ns", "edit", "delete", "/ filter", "Z split", "? help", "Q quit"} {
		if !strings.Contains(zoomed, want) {
			t.Errorf("zoom legend %q misses %q", zoomed, want)
		}
	}
	if strings.Contains(zoomed, "Z full") {
		t.Errorf("zoom legend still offers full: %q", zoomed)
	}
}

func TestZoomKeepsThePodListLegend(t *testing.T) {
	m := newTestModel(t, testEnv(t), nil)
	m.stage = "workpods"
	m.width = 400
	split := ansi.Strip(m.legend())
	m.zoom = true
	zoomed := ansi.Strip(m.legend())
	for _, want := range []string{"describe", "forward", "scale", "shell", "delete", "xray", "Z split"} {
		if !strings.Contains(zoomed, want) {
			t.Errorf("zoom legend %q misses %q (split: %q)", zoomed, want, split)
		}
	}
}

func TestZoomLegendKeepsSplitWhenNarrow(t *testing.T) {
	c := newSealCluster(t)
	m := c.open(t)
	m.zoom = true
	for _, w := range []int{50, 60, 80, 100, 140} {
		m.width = w
		leg := ansi.Strip(m.legend())
		for _, want := range []string{"Z split", "move"} {
			if !strings.Contains(leg, want) {
				t.Errorf("width %d: legend %q misses %q", w, leg, want)
			}
		}
		if ansi.StringWidth(leg) > w {
			t.Errorf("width %d: legend is %d wide", w, ansi.StringWidth(leg))
		}
	}
	m.width = 400
	if leg := ansi.Strip(m.legend()); !strings.Contains(leg, "? help") || !strings.Contains(leg, "Q quit") {
		t.Errorf("wide legend %q", leg)
	}
}
