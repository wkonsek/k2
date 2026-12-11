package kube

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"k2/internal/shell"

	"gopkg.in/yaml.v3"
)

func controllerDecrypt(priv *rsa.PrivateKey, ciphertext, label []byte) ([]byte, error) {
	if len(ciphertext) < 2 {
		return nil, fmt.Errorf("short ciphertext")
	}
	rsaLen := int(binary.BigEndian.Uint16(ciphertext))
	if len(ciphertext) < rsaLen+2 {
		return nil, fmt.Errorf("short ciphertext")
	}
	rsaCiphertext := ciphertext[2 : rsaLen+2]
	aesCiphertext := ciphertext[rsaLen+2:]
	session, err := rsa.DecryptOAEP(sha256.New(), nil, priv, rsaCiphertext, label)
	if err != nil {
		return nil, err
	}
	aead, err := sealAEAD(session)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), aesCiphertext, nil)
}

func sealTestKey(t *testing.T) (*rsa.PrivateKey, string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "sealed-secret", Organization: []string{"sealed-secret"}},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageEncipherOnly,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatal(err)
	}
	return priv, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

const sealInput = `{"apiVersion":"v1","kind":"Secret","type":"kubernetes.io/basic-auth","immutable":true,
 "metadata":{"name":"db","namespace":"shop","uid":"u-1","resourceVersion":"9","creationTimestamp":"2026-10-22T10:00:00Z",
  "labels":{"app":"web"},
  "annotations":{"kubectl.kubernetes.io/last-applied-configuration":"{}","sealedsecrets.bitnami.com/managed":"true","team":"core"}},
 "data":{"username":"YWRtaW4=","password":"aHVudGVyMg==","blob":"AAEC/w=="}}`

type sealedDoc struct {
	APIVersion string `yaml:"apiVersion"`
	Kind       string `yaml:"kind"`
	Metadata   struct {
		Name        string            `yaml:"name"`
		Namespace   string            `yaml:"namespace"`
		Annotations map[string]string `yaml:"annotations"`
	} `yaml:"metadata"`
	Spec struct {
		EncryptedData map[string]string `yaml:"encryptedData"`
		Template      struct {
			Metadata struct {
				Name        string            `yaml:"name"`
				Namespace   string            `yaml:"namespace"`
				Labels      map[string]string `yaml:"labels"`
				Annotations map[string]string `yaml:"annotations"`
			} `yaml:"metadata"`
			Type      string `yaml:"type"`
			Immutable bool   `yaml:"immutable"`
		} `yaml:"template"`
	} `yaml:"spec"`
}

func sealAndParse(t *testing.T, scope string) (*rsa.PrivateKey, sealedDoc, string) {
	t.Helper()
	priv, _ := sealTestKey(t)
	out, err := SealSecret([]byte(sealInput), "", &priv.PublicKey, scope, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return priv, doc, out
}

func TestSealSecretControllerCanDecryptStrict(t *testing.T) {
	priv, doc, out := sealAndParse(t, "")
	if doc.APIVersion != "bitnami.com/v1alpha1" || doc.Kind != "SealedSecret" || doc.Metadata.Name != "db" || doc.Metadata.Namespace != "shop" {
		t.Fatalf("header %+v", doc)
	}
	if len(doc.Metadata.Annotations) != 0 {
		t.Fatalf("strict scope has annotations %v", doc.Metadata.Annotations)
	}
	want := map[string]string{"username": "admin", "password": "hunter2", "blob": "\x00\x01\x02\xff"}
	if len(doc.Spec.EncryptedData) != len(want) {
		t.Fatalf("keys %v", doc.Spec.EncryptedData)
	}
	for k, plain := range want {
		ct, err := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData[k])
		if err != nil {
			t.Fatalf("%s: %v", k, err)
		}
		got, err := controllerDecrypt(priv, ct, []byte("shop/db"))
		if err != nil || string(got) != plain {
			t.Fatalf("%s: got %q err %v", k, got, err)
		}
		if _, err := controllerDecrypt(priv, ct, []byte("shop/other")); err == nil {
			t.Fatalf("%s decrypts under another name", k)
		}
		if _, err := controllerDecrypt(priv, ct, []byte("shop")); err == nil {
			t.Fatalf("%s decrypts with the namespace-wide label", k)
		}
		if binary.BigEndian.Uint16(ct) != 256 || len(ct) != 2+256+len(plain)+16 {
			t.Fatalf("%s layout: len %d prefix %d", k, len(ct), binary.BigEndian.Uint16(ct))
		}
	}
	tm := doc.Spec.Template
	if tm.Type != "kubernetes.io/basic-auth" || !tm.Immutable || tm.Metadata.Name != "db" || tm.Metadata.Namespace != "shop" || tm.Metadata.Labels["app"] != "web" {
		t.Fatalf("template %+v", tm)
	}
	if len(tm.Metadata.Annotations) != 1 || tm.Metadata.Annotations["team"] != "core" {
		t.Fatalf("template annotations %v", tm.Metadata.Annotations)
	}
	for _, leak := range []string{"hunter2", "YWRtaW4", "resourceVersion", "uid", "last-applied"} {
		if strings.Contains(out, leak) {
			t.Fatalf("output leaks %q:\n%s", leak, out)
		}
	}
}

func TestSealSecretScopes(t *testing.T) {
	priv, doc, _ := sealAndParse(t, SealNamespaceWide)
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("shop")); err != nil || string(got) != "hunter2" {
		t.Fatalf("namespace-wide: %q %v", got, err)
	}
	if doc.Metadata.Annotations["sealedsecrets.bitnami.com/namespace-wide"] != "true" || len(doc.Metadata.Annotations) != 1 {
		t.Fatalf("annotations %v", doc.Metadata.Annotations)
	}
	if got := doc.Spec.Template.Metadata.Annotations; got["sealedsecrets.bitnami.com/namespace-wide"] != "true" || got["team"] != "core" {
		t.Fatalf("template annotations %v", got)
	}
	priv, doc, _ = sealAndParse(t, SealClusterWide)
	ct, _ = base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, nil); err != nil || string(got) != "hunter2" {
		t.Fatalf("cluster-wide: %q %v", got, err)
	}
	if doc.Metadata.Annotations["sealedsecrets.bitnami.com/cluster-wide"] != "true" || len(doc.Metadata.Annotations) != 1 {
		t.Fatalf("annotations %v", doc.Metadata.Annotations)
	}
}

func TestSealSecretUsesFreshSessionKeys(t *testing.T) {
	_, doc, _ := sealAndParse(t, "")
	seen := map[string]bool{}
	for _, v := range doc.Spec.EncryptedData {
		seen[v[:40]] = true
	}
	if len(seen) != len(doc.Spec.EncryptedData) {
		t.Fatal("two values share a prefix")
	}
}

func TestSealSecretStringDataAndFallbackNamespace(t *testing.T) {
	priv, _ := sealTestKey(t)
	in := `{"kind":"Secret","metadata":{"name":"cfg"},"stringData":{"token":"abc"}}`
	out, err := SealSecret([]byte(in), "ops", &priv.PublicKey, "", rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["token"])
	if got, err := controllerDecrypt(priv, ct, []byte("ops/cfg")); err != nil || string(got) != "abc" || doc.Metadata.Namespace != "ops" {
		t.Fatalf("got %q %v ns %q", got, err, doc.Metadata.Namespace)
	}
}

func TestSealSecretRejects(t *testing.T) {
	priv, _ := sealTestKey(t)
	for name, in := range map[string]string{
		"junk":      "nope",
		"configmap": `{"kind":"ConfigMap","metadata":{"name":"a","namespace":"b"}}`,
		"no data":   `{"kind":"Secret","metadata":{"name":"a","namespace":"b"}}`,
		"no name":   `{"kind":"Secret","metadata":{"namespace":"b"},"data":{"a":"Yg=="}}`,
		"bad b64":   `{"kind":"Secret","metadata":{"name":"a","namespace":"b"},"data":{"a":"!!"}}`,
	} {
		if _, err := SealSecret([]byte(in), "", &priv.PublicKey, "", rand.Reader); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	if _, err := SealSecret([]byte(sealInput), "", &priv.PublicKey, "everywhere", rand.Reader); err == nil {
		t.Error("unknown scope accepted")
	}
}

func TestParseSealCert(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	pub, err := ParseSealCert([]byte("junk before\n" + certPEM))
	if err != nil || !pub.Equal(&priv.PublicKey) {
		t.Fatalf("certificate: %v", err)
	}
	der, _ := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	pub, err = ParseSealCert(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	if err != nil || !pub.Equal(&priv.PublicKey) {
		t.Fatalf("public key: %v", err)
	}
	for _, bad := range []string{"", "not pem", "-----BEGIN CERTIFICATE-----\nAAAA\n-----END CERTIFICATE-----\n"} {
		if _, err := ParseSealCert([]byte(bad)); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func sealSvc(ns, name string, labels map[string]string, ports ...string) string {
	var ps []string
	for _, p := range ports {
		n, port, _ := strings.Cut(p, ":")
		ps = append(ps, fmt.Sprintf(`{"name":%q,"port":%s}`, n, port))
	}
	lb := "{}"
	if labels != nil {
		parts := []string{}
		for k, v := range labels {
			parts = append(parts, fmt.Sprintf("%q:%q", k, v))
		}
		lb = "{" + strings.Join(parts, ",") + "}"
	}
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":%q,"labels":%s},"spec":{"ports":[%s]}}`, name, ns, lb, strings.Join(ps, ","))
}

func sealCluster(t *testing.T, certPEM string, svcs map[string][]string) (*shell.Fake, Client) {
	t.Helper()
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		j := strings.Join(r.Args, " ")
		switch {
		case strings.HasPrefix(j, "get secret db "):
			return shell.OK(sealInput)
		case strings.HasPrefix(j, "get --raw "):
			path := r.Args[2]
			if strings.Contains(path, "/services/http:sealed-secrets-controller:http/proxy/v1/cert.pem") ||
				strings.Contains(path, "/namespaces/sealed/services/http:ss:8080/proxy/v1/cert.pem") {
				return shell.OK(certPEM)
			}
			return shell.Fail(1, "Error from server (NotFound): "+path)
		case strings.HasPrefix(j, "get services "):
			key := "all"
			for _, sel := range []string{"app.kubernetes.io/name=sealed-secrets", "name=sealed-secrets-controller"} {
				if strings.Contains(j, "-l "+sel) {
					key = sel
				}
			}
			if strings.Contains(j, "-n ") {
				key += "@" + r.Args[3]
			}
			return shell.OK(`{"items":[` + strings.Join(svcs[key], ",") + `]}`)
		case strings.HasPrefix(j, "get service "):
			ns, name := r.Args[4], r.Args[2]
			for _, group := range svcs {
				for _, s := range group {
					if strings.Contains(s, fmt.Sprintf(`"name":%q,"namespace":%q`, name, ns)) {
						return shell.OK(s)
					}
				}
			}
			return shell.Fail(1, `Error from server (NotFound): services "`+name+`" not found`)
		case strings.HasPrefix(j, "get deployments "):
			return shell.OK(svcs["deployments"][0])
		}
		return shell.Fail(1, "not in this test: "+j)
	}}
	return f, New(f)
}

func TestApplyYAML(t *testing.T) {
	var got shell.Request
	c := New(&shell.Fake{Handler: func(r shell.Request) shell.Result {
		got = r
		return shell.OK("sealedsecret.bitnami.com/db created\n")
	}})
	out, err := c.ApplyYAML("/kc", "kind-dev", "kind: SealedSecret\n")
	if err != nil || out != "sealedsecret.bitnami.com/db created" {
		t.Fatalf("%q %v", out, err)
	}
	if got.Stdin != "kind: SealedSecret\n" || strings.Join(got.Args, " ") != "apply -f - --kubeconfig /kc --context kind-dev" {
		t.Fatalf("request %+v", got)
	}
}

type keyCluster struct {
	keys     string
	keysErr  string
	proxy    string
	proxyErr string
	calls    []string
	svcByNS  map[string]string
}

func (c *keyCluster) client() Client {
	return New(&shell.Fake{Handler: func(r shell.Request) shell.Result {
		j := strings.Join(r.Args, " ")
		c.calls = append(c.calls, j)
		switch {
		case strings.HasPrefix(j, "get secrets ") && strings.Contains(j, "sealed-secrets-key"):
			if c.keysErr != "" {
				return shell.Fail(1, c.keysErr)
			}
			if strings.Contains(j, "-o name") {
				if c.keys == "" || c.keys == `{"items":[]}` {
					return shell.OK("")
				}
				return shell.OK("secret/sealed-secrets-key1")
			}
			return shell.OK(c.keys)
		case strings.HasPrefix(j, "get secret db "):
			return shell.OK(sealInput)
		case strings.HasPrefix(j, "get --raw "):
			if c.proxyErr != "" {
				return shell.Fail(1, c.proxyErr)
			}
			return shell.OK(c.proxy)
		case strings.HasPrefix(j, "get services "):
			for ns, body := range c.svcByNS {
				if strings.Contains(j, "-n "+ns+" ") {
					return shell.OK(body)
				}
			}
			return shell.OK(`{"items":[]}`)
		}
		return shell.Fail(1, "not in this test: "+j)
	}})
}

func keySecret(name, created, certPEM string) string {
	return fmt.Sprintf(`{"metadata":{"name":%q,"namespace":"sealed-ns","creationTimestamp":%q},"data":{"tls.crt":%q,"tls.key":%q}}`,
		name, created, base64.StdEncoding.EncodeToString([]byte(certPEM)), base64.StdEncoding.EncodeToString([]byte("PRIVATE KEY MUST NOT BE USED")))
}

func TestNewestSealKeyPicksNewestAndOnlyPublicCert(t *testing.T) {
	privOld, oldPEM := sealTestKey(t)
	privNew, newPEM := sealTestKey(t)
	_ = privOld
	c := &keyCluster{keys: `{"items":[` + strings.Join([]string{
		keySecret("sealed-secrets-keyaaaa", "2026-01-01T00:00:00Z", oldPEM),
		keySecret("sealed-secrets-keycccc", "2026-12-01T10:00:00Z", newPEM),
		keySecret("sealed-secrets-keybbbb", "2026-06-01T00:00:00Z", oldPEM),
	}, ",") + `]}`}
	src, err := c.client().NewestSealKey("/kc", "kind-dev", "sealed-ns")
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ParseSealCert(src.PEM)
	if err != nil || !pub.Equal(&privNew.PublicKey) {
		t.Fatalf("not the newest key: %v", err)
	}
	if src.Kind != SealCertKey || src.Desc != "sealed-ns/sealed-secrets-keycccc (created 2026-12-01 10:00 UTC)" {
		t.Fatalf("desc %q kind %q", src.Desc, src.Kind)
	}
	if strings.Contains(string(src.PEM), "PRIVATE") {
		t.Fatal("private key leaked into the certificate")
	}
}

func TestClusterSealCertFallsBackToServiceProxy(t *testing.T) {
	_, certPEM := sealTestKey(t)
	ctl := SealController{Namespace: "kube-system", Name: "sealed-secrets-controller", Port: "http"}
	c := &keyCluster{keysErr: `Error from server (Forbidden): secrets is forbidden`, proxy: certPEM}
	src, why := c.client().ClusterSealCert("/kc", "kind-dev", ctl)
	if src.Kind != SealCertService || len(why) != 1 || !strings.Contains(why[0], "forbidden") {
		t.Fatalf("%+v %v", src, why)
	}
	if src.Line() != "controller kube-system/sealed-secrets-controller /v1/cert.pem" {
		t.Fatalf("line %q", src.Line())
	}
	c = &keyCluster{keys: `{"items":[]}`, proxyErr: "Error from server (NotFound): services"}
	src, why = c.client().ClusterSealCert("/kc", "kind-dev", ctl)
	if src.Kind != "" || len(why) != 2 {
		t.Fatalf("%+v %v", src, why)
	}
}

func TestClusterSealCertPrefersKeySecret(t *testing.T) {
	_, keyPEM := sealTestKey(t)
	_, proxyPEM := sealTestKey(t)
	c := &keyCluster{keys: `{"items":[` + keySecret("sealed-secrets-keyx", "2026-12-01T10:00:00Z", keyPEM) + `]}`, proxy: proxyPEM}
	src, why := c.client().ClusterSealCert("/kc", "kind-dev", SealController{Namespace: "sealed-ns", Name: "sealed-secrets", Port: "http"})
	if src.Kind != SealCertKey || len(why) != 0 {
		t.Fatalf("%+v %v", src, why)
	}
	for _, call := range c.calls {
		if strings.HasPrefix(call, "get --raw") {
			t.Fatal("asked the service proxy although the key secret worked")
		}
	}
}

func TestDiscoverSealControllersSingleLabelList(t *testing.T) {
	lbl := map[string]string{"app.kubernetes.io/name": "sealed-secrets"}
	c := &keyCluster{}
	f := &shell.Fake{Handler: func(r shell.Request) shell.Result {
		c.calls = append(c.calls, strings.Join(r.Args, " "))
		return shell.OK(`{"items":[` + strings.Join([]string{
			sealSvc("kube-system", "sealed-secrets-controller-metrics", lbl, "metrics:8081"),
			sealSvc("kube-system", "sealed-secrets-controller", lbl, "http:8080"),
			sealSvc("extra", "sealed-secrets", lbl, "http:8080"),
		}, ",") + `]}`)
	}}
	d := New(f).DiscoverSealControllers("/kc", "kind-dev")
	if d.Err != nil || len(d.Found) != 2 || d.Found[0].String() != "kube-system/sealed-secrets-controller" {
		t.Fatalf("%+v", d)
	}
	if len(c.calls) != 1 || !strings.Contains(c.calls[0], "--all-namespaces -l app.kubernetes.io/name=sealed-secrets") {
		t.Fatalf("calls %v", c.calls)
	}
	f = &shell.Fake{Handler: func(r shell.Request) shell.Result {
		return shell.Fail(1, `Error from server (Forbidden): services is forbidden: User cannot list resource "services" at the cluster scope`)
	}}
	d = New(f).DiscoverSealControllers("/kc", "kind-dev")
	if !d.Forbidden || d.Err == nil {
		t.Fatalf("%+v", d)
	}
}

func TestSealControllerInNamespace(t *testing.T) {
	c := &keyCluster{svcByNS: map[string]string{
		"platform": `{"items":[` + sealSvc("platform", "sealed-secrets", nil, "http:8080") + `]}`,
		"keys":     `{"items":[]}`,
		"empty":    `{"items":[` + sealSvc("empty", "web", nil, "http:80") + `]}`,
	}, keys: `{"items":[` + keySecret("sealed-secrets-keyx", "2026-12-01T10:00:00Z", "x") + `]}`}
	ctl, err := c.client().SealControllerIn("/kc", "kind-dev", "platform", "")
	if err != nil || ctl.String() != "platform/sealed-secrets" {
		t.Fatalf("%v %v", ctl, err)
	}
	ctl, err = c.client().SealControllerIn("/kc", "kind-dev", "keys", "")
	if err != nil || ctl.Namespace != "keys" || ctl.known() {
		t.Fatalf("namespace with only key secrets: %v %v", ctl, err)
	}
	c.keys = ""
	if _, err = c.client().SealControllerIn("/kc", "kind-dev", "empty", ""); err == nil || !strings.Contains(err.Error(), "no sealed-secrets controller service in namespace empty") {
		t.Fatalf("got %v", err)
	}
}

func TestSealSecretForUsesCertAndTarget(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	c := &keyCluster{}
	src, err := LocalSealCert(writeTemp(t, certPEM), "~/prod.crt")
	if err != nil {
		t.Fatal(err)
	}
	res, err := c.client().SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{Cert: src, Scope: SealStrict, TargetNS: "payments", TargetName: "db-prod"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Source != "local certificate ~/prod.crt" {
		t.Fatalf("source %q", res.Source)
	}
	var doc sealedDoc
	if err := yaml.Unmarshal([]byte(res.YAML), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Metadata.Namespace != "payments" || doc.Metadata.Name != "db-prod" || doc.Spec.Template.Metadata.Namespace != "payments" || doc.Spec.Template.Metadata.Name != "db-prod" {
		t.Fatalf("target not applied:\n%s", res.YAML)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("payments/db-prod")); err != nil || string(got) != "hunter2" {
		t.Fatalf("strict label should be target ns/name: %q %v", got, err)
	}
	if _, err := controllerDecrypt(priv, ct, []byte("shop/db")); err == nil {
		t.Fatal("decrypts with the source namespace/name")
	}
	res, err = c.client().SealSecretFor("/kc", "kind-dev", "shop", "db", SealConfig{Cert: src, Scope: SealNamespaceWide, TargetNS: "payments"})
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal([]byte(res.YAML), &doc); err != nil {
		t.Fatal(err)
	}
	ct, _ = base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("payments")); err != nil || string(got) != "hunter2" {
		t.Fatalf("namespace-wide label should be target ns: %q %v", got, err)
	}
	if !strings.Contains(res.YAML, "sealedsecrets.bitnami.com/namespace-wide") {
		t.Fatal("missing scope annotation")
	}
}

func TestSealSecretTargetSecretNameIsIndependent(t *testing.T) {
	priv, certPEM := sealTestKey(t)
	c := &keyCluster{}
	src, err := LocalSealCert(writeTemp(t, certPEM), "cert")
	if err != nil {
		t.Fatal(err)
	}
	var doc sealedDoc
	seal := func(cfg SealConfig) string {
		t.Helper()
		cfg.Cert = src
		res, err := c.client().SealSecretFor("/kc", "kind-dev", "shop", "db", cfg)
		if err != nil {
			t.Fatal(err)
		}
		if err := yaml.Unmarshal([]byte(res.YAML), &doc); err != nil {
			t.Fatal(err)
		}
		return res.YAML
	}
	seal(SealConfig{Scope: SealStrict, TargetNS: "payments", TargetName: "db-prod"})
	if doc.Metadata.Name != "db-prod" || doc.Spec.Template.Metadata.Name != "db-prod" {
		t.Fatalf("secret name should follow the sealed name: %+v", doc)
	}
	seal(SealConfig{Scope: SealStrict, TargetNS: "payments", TargetName: "db-prod", TargetSecretName: "db"})
	if doc.Metadata.Name != "db-prod" || doc.Spec.Template.Metadata.Name != "db" {
		t.Fatalf("names not independent: sealed %q template %q", doc.Metadata.Name, doc.Spec.Template.Metadata.Name)
	}
	ct, _ := base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("payments/db-prod")); err != nil || string(got) != "hunter2" {
		t.Fatalf("strict label must use the SealedSecret name: %q %v", got, err)
	}
	if _, err := controllerDecrypt(priv, ct, []byte("payments/db")); err == nil {
		t.Fatal("label must not follow the secret name")
	}
	seal(SealConfig{Scope: SealNamespaceWide, TargetNS: "payments", TargetSecretName: "other"})
	if doc.Metadata.Name != "db" || doc.Spec.Template.Metadata.Name != "other" {
		t.Fatalf("defaults wrong: sealed %q template %q", doc.Metadata.Name, doc.Spec.Template.Metadata.Name)
	}
	ct, _ = base64.StdEncoding.DecodeString(doc.Spec.EncryptedData["password"])
	if got, err := controllerDecrypt(priv, ct, []byte("payments")); err != nil || string(got) != "hunter2" {
		t.Fatalf("namespace-wide label: %q %v", got, err)
	}
}

func TestSealCertStartAndBrief(t *testing.T) {
	_, certPEM := sealTestKey(t)
	at, ok := SealCertStart([]byte(certPEM))
	if !ok || at.IsZero() {
		t.Fatalf("no start date: %v %v", at, ok)
	}
	if _, ok := SealCertStart([]byte("nope")); ok {
		t.Fatal("garbage should not parse")
	}
}

func writeTemp(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "cert.pem")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSealKeysSortedNewestFirst(t *testing.T) {
	_, certPEM := sealTestKey(t)
	enc := base64.StdEncoding.EncodeToString([]byte(certPEM))
	item := func(name, created, data string) string {
		return `{"metadata":{"name":"` + name + `","namespace":"sealed-secrets","creationTimestamp":"` + created + `"},"data":{` + data + `}}`
	}
	kc := &keyCluster{keys: `{"items":[` +
		item("sealed-secrets-keyb", "2026-02-13T00:00:00Z", `"tls.crt":"`+enc+`"`) + `,` +
		item("sealed-secrets-keyc", "2025-09-20T00:00:00Z", `"tls.crt":"`+enc+`"`) + `,` +
		item("sealed-secrets-keya", "2026-08-12T12:35:00Z", `"tls.crt":"`+enc+`"`) + `,` +
		item("sealed-secrets-keybad", "2026-10-01T00:00:00Z", `"tls.crt":"bm90IGEgY2VydA=="`) + `,` +
		item("sealed-secrets-keynone", "2026-10-02T00:00:00Z", ``) + `]}`}
	c := kc.client()
	keys, err := c.SealKeys("/kc", "kind-dev", "sealed-secrets")
	if err != nil {
		t.Fatal(err)
	}
	gets := 0
	for _, call := range kc.calls {
		if strings.HasPrefix(call, "get secrets ") {
			gets++
		}
	}
	if gets != 1 {
		t.Fatalf("kubectl calls %d", gets)
	}
	want := []string{"sealed-secrets/sealed-secrets-keya", "sealed-secrets/sealed-secrets-keyb", "sealed-secrets/sealed-secrets-keyc"}
	if len(keys) != len(want) {
		t.Fatalf("keys %d want %d", len(keys), len(want))
	}
	for i, w := range want {
		if keys[i].Name != w || keys[i].Newest != (i == 0) || keys[i].Kind != SealCertKey {
			t.Errorf("key %d: %+v want %s", i, keys[i], w)
		}
	}
	if !strings.Contains(keys[0].Desc, "created 2026-08-12 12:35 UTC") {
		t.Fatalf("desc %q", keys[0].Desc)
	}
	newest, err := c.NewestSealKey("/kc", "kind-dev", "sealed-secrets")
	if err != nil || newest.Name != want[0] {
		t.Fatalf("newest %+v %v", newest, err)
	}
	list, _ := c.ClusterSealCerts("/kc", "kind-dev", SealController{Namespace: "sealed-secrets"})
	if len(list) != 3 {
		t.Fatalf("cluster certs %d", len(list))
	}
}

func TestSealAgeFormats(t *testing.T) {
	now := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	if got := SealAge(now.Add(-300*24*time.Hour), now); got != "300d" {
		t.Fatalf("age %q", got)
	}
	if got := SealAge(now.Add(-90*time.Minute), now); got != "1h" {
		t.Fatalf("age %q", got)
	}
}
