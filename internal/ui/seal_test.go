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
		case strings.HasPrefix(j, "get --raw "):
			if strings.Contains(j, "/namespaces/kube-system/services/http:sealed-secrets-controller:http/proxy/v1/cert.pem") {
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
	m := pressSettle(t, c.open(t), "I")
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
	if got := c.decrypt(t, m.logText, "password", "shop/db"); got != "hunter2" {
		t.Fatalf("decrypted %q", got)
	}
	if !strings.Contains(m.status, "controller kube-system/sealed-secrets-controller in kind-dev") {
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
	m = pressSettle(t, m, "I")
	if !m.sealPreview() || m.secretMode() != "" || c.decrypt(t, m.logText, "password", "shop/db") != "hunter2" {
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
	c.calls = nil
	m = pressSettle(t, m, "I")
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
	m := pressSettle(t, c.open(t), "I")
	if m.stage != "res" || m.sealPreview() || m.load.active() {
		t.Fatalf("stage %q preview %v loading %v", m.stage, m.sealPreview(), m.load.active())
	}
	for _, want := range []string{"no sealed-secrets controller service found in kind-dev", "sealed_secrets.cert"} {
		if !strings.Contains(m.status, want) {
			t.Errorf("status %q misses %q", m.status, want)
		}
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
	m := pressSettle(t, c.open(t), "I", "s")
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
	m := pressSettle(t, c.open(t), "I", "s")
	t.Setenv("HOME", home)
	m.dlg.input.SetValue("~/out/sealed.yaml")
	m = press(t, m, "enter")
	if _, err := os.Stat(filepath.Join(home, "out", "sealed.yaml")); err != nil {
		t.Fatalf("%v (status %q)", err, m.status)
	}
	m = pressSettle(t, c.open(t), "I", "s")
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
	m := pressSettle(t, c.open(t), "I")
	next, cmd := m.Update(key(t, "Y"))
	m = settle(t, next.(model), cmd)
	if got != m.logText || !strings.Contains(m.status, "copied sealed secret db") {
		t.Fatalf("copied %q status %q", got, m.status)
	}
}

func TestSealApplyAsksThenApplies(t *testing.T) {
	c := newSealCluster(t)
	m := pressSettle(t, c.open(t), "I")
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
	m := pressSettle(t, c.open(t), "I")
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
	if m = pressSettle(t, m, "ctrl+e"); !m.sealPreview() {
		t.Fatalf("new key did not seal: stage %q status %q", m.stage, m.status)
	}
}
