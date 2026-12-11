package kube

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"k2/internal/shell"

	"gopkg.in/yaml.v3"
)

const (
	SealStrict        = "strict"
	SealNamespaceWide = "namespace-wide"
	SealClusterWide   = "cluster-wide"

	sealSessionKeyBytes = 32
	sealedAPIVersion    = "bitnami.com/v1alpha1"
	sealNamespaceWide   = "sealedsecrets.bitnami.com/namespace-wide"
	sealClusterWide     = "sealedsecrets.bitnami.com/cluster-wide"
	sealManaged         = "sealedsecrets.bitnami.com/managed"
	lastApplied         = "kubectl.kubernetes.io/last-applied-configuration"
)

var SealScopes = []string{SealStrict, SealNamespaceWide, SealClusterWide}

const SealCertHint = "sealed_secrets.cert (or sealed_secrets.certs for this context) to a local certificate file (kubeseal --fetch-cert > cert.pem)"

func sealAEAD(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func sealLabel(scope, ns, name string) []byte {
	switch scope {
	case SealClusterWide:
		return nil
	case SealNamespaceWide:
		return []byte(ns)
	}
	return []byte(ns + "/" + name)
}

func HybridEncrypt(rnd io.Reader, pub *rsa.PublicKey, plaintext, label []byte) ([]byte, error) {
	session := make([]byte, sealSessionKeyBytes)
	if _, err := io.ReadFull(rnd, session); err != nil {
		return nil, err
	}
	wrapped, err := rsa.EncryptOAEP(sha256.New(), rnd, pub, session, label)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 2, 2+len(wrapped)+len(plaintext)+32)
	binary.BigEndian.PutUint16(out, uint16(len(wrapped)))
	out = append(out, wrapped...)
	aead, err := sealAEAD(session)
	if err != nil {
		return nil, err
	}
	return aead.Seal(out, make([]byte, aead.NonceSize()), plaintext, nil), nil
}

func ParseSealCert(data []byte) (*rsa.PublicKey, error) {
	rest := data
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			break
		}
		var pub any
		var err error
		switch block.Type {
		case "CERTIFICATE":
			var cert *x509.Certificate
			if cert, err = x509.ParseCertificate(block.Bytes); err == nil {
				pub = cert.PublicKey
			}
		case "PUBLIC KEY":
			pub, err = x509.ParsePKIXPublicKey(block.Bytes)
		case "RSA PUBLIC KEY":
			pub, err = x509.ParsePKCS1PublicKey(block.Bytes)
		default:
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("cannot read the certificate: %v", err)
		}
		if key, ok := pub.(*rsa.PublicKey); ok {
			return key, nil
		}
		return nil, fmt.Errorf("the certificate has no RSA key (sealed-secrets uses RSA)")
	}
	return nil, fmt.Errorf("no PEM certificate found")
}

func ValidSealScope(s string) bool {
	for _, v := range SealScopes {
		if s == v {
			return true
		}
	}
	return false
}

func SealSecret(raw []byte, ns string, pub *rsa.PublicKey, scope string, rnd io.Reader) (string, error) {
	return SealSecretAs(raw, ns, "", "", "", pub, scope, rnd)
}

func SealSecretAs(raw []byte, ns, targetNS, targetName, targetSecretName string, pub *rsa.PublicKey, scope string, rnd io.Reader) (string, error) {
	var sec struct {
		Kind       string `json:"kind"`
		Type       string `json:"type"`
		Immutable  bool   `json:"immutable"`
		Data       map[string]string
		StringData map[string]string `json:"stringData"`
		Metadata   struct {
			Name        string            `json:"name"`
			Namespace   string            `json:"namespace"`
			Labels      map[string]string `json:"labels"`
			Annotations map[string]string `json:"annotations"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(raw, &sec); err != nil {
		return "", fmt.Errorf("cannot read secret")
	}
	if sec.Kind != "" && sec.Kind != "Secret" {
		return "", fmt.Errorf("not a secret: %s", sec.Kind)
	}
	name := sec.Metadata.Name
	if sec.Metadata.Namespace != "" {
		ns = sec.Metadata.Namespace
	}
	if targetNS != "" {
		ns = targetNS
	}
	if targetName != "" {
		name = targetName
	}
	secretName := name
	if targetSecretName != "" {
		secretName = targetSecretName
	}
	if name == "" || ns == "" {
		return "", fmt.Errorf("the secret has no name or namespace")
	}
	if scope == "" {
		scope = SealStrict
	}
	if !ValidSealScope(scope) {
		return "", fmt.Errorf("unknown scope %q (have %s)", scope, strings.Join(SealScopes, ", "))
	}
	plain := map[string][]byte{}
	for k, v := range sec.Data {
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			return "", fmt.Errorf("data %q is not base64", k)
		}
		plain[k] = b
	}
	for k, v := range sec.StringData {
		plain[k] = []byte(v)
	}
	if len(plain) == 0 {
		return "", fmt.Errorf("the secret has no data to seal")
	}
	label := sealLabel(scope, ns, name)
	enc := map[string]any{}
	for k, v := range plain {
		ct, err := HybridEncrypt(rnd, pub, v, label)
		if err != nil {
			return "", fmt.Errorf("cannot encrypt %q: %v", k, err)
		}
		enc[k] = base64.StdEncoding.EncodeToString(ct)
	}
	ann := map[string]any{}
	for k, v := range sec.Metadata.Annotations {
		if k != lastApplied && k != sealManaged {
			ann[k] = v
		}
	}
	scopeKey := ""
	switch scope {
	case SealNamespaceWide:
		scopeKey = sealNamespaceWide
	case SealClusterWide:
		scopeKey = sealClusterWide
	}
	if scopeKey != "" {
		ann[scopeKey] = "true"
	}
	tmplMeta := map[string]any{"name": secretName, "namespace": ns}
	if len(sec.Metadata.Labels) > 0 {
		tmplMeta["labels"] = sec.Metadata.Labels
	}
	if len(ann) > 0 {
		tmplMeta["annotations"] = ann
	}
	tmpl := map[string]any{"metadata": tmplMeta}
	if sec.Type != "" {
		tmpl["type"] = sec.Type
	}
	if sec.Immutable {
		tmpl["immutable"] = true
	}
	meta := map[string]any{"name": name, "namespace": ns}
	if scopeKey != "" {
		meta["annotations"] = map[string]any{scopeKey: "true"}
	}
	doc := map[string]any{
		"apiVersion": sealedAPIVersion,
		"kind":       "SealedSecret",
		"metadata":   meta,
		"spec":       map[string]any{"encryptedData": enc, "template": tmpl},
	}
	var buf bytes.Buffer
	e := yaml.NewEncoder(&buf)
	e.SetIndent(2)
	if err := e.Encode(doc); err != nil {
		return "", err
	}
	if err := e.Close(); err != nil {
		return "", err
	}
	return buf.String(), nil
}

type SealController struct {
	Namespace, Name, Port string
}

func (s SealController) String() string { return s.Namespace + "/" + s.Name }

func (s SealController) CertPath() string {
	return "/api/v1/namespaces/" + s.Namespace + "/services/http:" + s.Name + ":" + s.Port + "/proxy/v1/cert.pem"
}

func (s SealController) known() bool { return s.Name != "" }

type sealService struct {
	Metadata struct {
		Name      string            `json:"name"`
		Namespace string            `json:"namespace"`
		Labels    map[string]string `json:"labels"`
	} `json:"metadata"`
	Spec struct {
		Ports []struct {
			Name string `json:"name"`
			Port int    `json:"port"`
		} `json:"ports"`
	} `json:"spec"`
}

func parseSealServices(raw []byte) ([]sealService, error) {
	var list struct {
		Items []sealService `json:"items"`
		sealService
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("cannot read services")
	}
	if list.Items != nil {
		return list.Items, nil
	}
	if list.Metadata.Name != "" {
		return []sealService{list.sealService}, nil
	}
	return nil, nil
}

func (s sealService) port() string {
	for _, p := range s.Spec.Ports {
		if p.Name == "http" {
			return "http"
		}
	}
	for _, p := range s.Spec.Ports {
		if p.Port == 8080 {
			return "8080"
		}
	}
	if len(s.Spec.Ports) > 0 {
		return fmt.Sprint(s.Spec.Ports[0].Port)
	}
	return ""
}

func (s sealService) rank() int {
	name := s.Metadata.Name
	if strings.Contains(name, "metrics") || s.port() == "" {
		return -1
	}
	switch {
	case name == "sealed-secrets-controller":
		return 3
	case name == "sealed-secrets":
		return 2
	case s.Metadata.Labels["app.kubernetes.io/name"] == "sealed-secrets" || s.Metadata.Labels["name"] == "sealed-secrets-controller":
		return 1
	}
	return -1
}

func sealRanked(items []sealService, ns, name string) []SealController {
	type ranked struct {
		ctl  SealController
		rank int
	}
	var list []ranked
	for i := range items {
		it := &items[i]
		if (ns != "" && it.Metadata.Namespace != ns) || (name != "" && it.Metadata.Name != name) {
			continue
		}
		r := it.rank()
		if name != "" && r < 0 && !strings.Contains(it.Metadata.Name, "metrics") && it.port() != "" {
			r = 1
		}
		if r < 0 {
			continue
		}
		list = append(list, ranked{SealController{Namespace: it.Metadata.Namespace, Name: it.Metadata.Name, Port: it.port()}, r})
	}
	sort.SliceStable(list, func(a, b int) bool {
		if list[a].rank != list[b].rank {
			return list[a].rank > list[b].rank
		}
		return list[a].ctl.String() < list[b].ctl.String()
	})
	out := make([]SealController, len(list))
	for i, r := range list {
		out[i] = r.ctl
	}
	return out
}

type SealConfig struct {
	Cert                 SealCertSource
	Scope                string
	TargetNS, TargetName string
	TargetSecretName     string
}

type SealResult struct {
	YAML   string
	Source string
}

func (c Client) kubectlOut(args ...string) ([]byte, error) {
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: args})
	if res.Err != nil {
		return nil, fmt.Errorf("%s", shell.FailText(append(append([]byte(nil), res.Stderr...), res.Stdout...), res.Err))
	}
	return res.Stdout, nil
}

type SealDiscovery struct {
	Found     []SealController
	Forbidden bool
	Err       error
}

func sealForbidden(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "forbidden") || strings.Contains(s, "(403)")
}

func (c Client) sealServices(kubeconfig, context, ns string, labeled bool) ([]sealService, error) {
	args := []string{"get", "services", "--all-namespaces"}
	if ns != "" {
		args = []string{"get", "services", "-n", ns}
	}
	if labeled {
		args = append(args, "-l", "app.kubernetes.io/name=sealed-secrets")
	}
	out, err := c.kubectlOut(append(args, "-o", "json", "--kubeconfig", kubeconfig, "--context", context)...)
	if err != nil {
		return nil, err
	}
	return parseSealServices(out)
}

func (c Client) DiscoverSealControllers(kubeconfig, context string) SealDiscovery {
	items, err := c.sealServices(kubeconfig, context, "", true)
	if err != nil {
		return SealDiscovery{Forbidden: sealForbidden(err), Err: err}
	}
	return SealDiscovery{Found: sealRanked(items, "", "")}
}

func (c Client) hasSealKeys(kubeconfig, context, ns string) bool {
	out, err := c.kubectlOut("get", "secrets", "-n", ns, "-l", "sealedsecrets.bitnami.com/sealed-secrets-key", "-o", "name",
		"--kubeconfig", kubeconfig, "--context", context)
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func (c Client) SealControllerIn(kubeconfig, context, ns, name string) (SealController, error) {
	if ns == "" {
		return SealController{}, fmt.Errorf("no namespace")
	}
	items, err := c.sealServices(kubeconfig, context, ns, false)
	if err != nil {
		return SealController{}, fmt.Errorf("services in %s: %v", ns, err)
	}
	found := sealRanked(items, ns, name)
	if len(found) == 0 && name == "" && c.hasSealKeys(kubeconfig, context, ns) {
		return SealController{Namespace: ns}, nil
	}
	if len(found) == 0 {
		if name != "" {
			return SealController{}, fmt.Errorf("no sealed-secrets controller service %s in namespace %s", name, ns)
		}
		return SealController{}, fmt.Errorf("no sealed-secrets controller service in namespace %s", ns)
	}
	return found[0], nil
}

func (c Client) FetchSealCert(kubeconfig, context string, ctl SealController) ([]byte, error) {
	out, err := c.kubectlOut("get", "--raw", ctl.CertPath(), "--kubeconfig", kubeconfig, "--context", context)
	if err != nil {
		return nil, fmt.Errorf("cannot fetch the certificate from %s: %v (set %s)", ctl, err, SealCertHint)
	}
	return out, nil
}

type SealCertSource struct {
	PEM     []byte
	Kind    string
	Desc    string
	Reason  string
	Brief   string
	Name    string
	Created time.Time
	Newest  bool
}

const (
	SealCertKey     = "key"
	SealCertService = "service"
	SealCertLocal   = "local"
)

func (s SealCertSource) Line() string {
	switch s.Kind {
	case SealCertKey:
		return "sealing key " + s.Desc
	case SealCertService:
		return "controller " + s.Desc + " /v1/cert.pem"
	}
	return "local certificate " + s.Desc
}

type sealKeySecret struct {
	Metadata struct {
		Name              string `json:"name"`
		Namespace         string `json:"namespace"`
		CreationTimestamp string `json:"creationTimestamp"`
	} `json:"metadata"`
	Data map[string]string `json:"data"`
}

func (c Client) NewestSealKey(kubeconfig, context, ns string) (SealCertSource, error) {
	keys, err := c.SealKeys(kubeconfig, context, ns)
	if err != nil {
		return SealCertSource{}, err
	}
	return keys[0], nil
}

type sealKeyEntry struct {
	src SealCertSource
	at  time.Time
}

func (c Client) SealKeys(kubeconfig, context, ns string) ([]SealCertSource, error) {
	out, err := c.kubectlOut("get", "secrets", "-n", ns, "-l", "sealedsecrets.bitnami.com/sealed-secrets-key", "-o", "json",
		"--kubeconfig", kubeconfig, "--context", context)
	if err != nil {
		return nil, err
	}
	var list struct {
		Items []sealKeySecret `json:"items"`
	}
	if err := json.Unmarshal(out, &list); err != nil {
		return nil, fmt.Errorf("cannot read sealing keys")
	}
	var entries []sealKeyEntry
	for i := range list.Items {
		it := &list.Items[i]
		if it.Data["tls.crt"] == "" {
			continue
		}
		pemBytes, err := base64.StdEncoding.DecodeString(it.Data["tls.crt"])
		if err != nil {
			continue
		}
		if _, err := ParseSealCert(pemBytes); err != nil {
			continue
		}
		at, _ := time.Parse(time.RFC3339, it.Metadata.CreationTimestamp)
		entries = append(entries, sealKeyEntry{src: SealCertSource{PEM: pemBytes, Kind: SealCertKey, Name: ns + "/" + it.Metadata.Name, Created: at}, at: at})
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("no sealing key secret in namespace %s", ns)
	}
	sort.SliceStable(entries, func(a, b int) bool {
		if !entries[a].at.Equal(entries[b].at) {
			return entries[a].at.After(entries[b].at)
		}
		return entries[a].src.Name > entries[b].src.Name
	})
	keys := make([]SealCertSource, len(entries))
	for i, e := range entries {
		src := e.src
		src.Newest = i == 0
		src.Desc = src.Name
		if !e.at.IsZero() {
			src.Desc += " (created " + e.at.UTC().Format("2006-01-02 15:04 UTC") + ")"
		}
		src.Brief = src.Name
		if !e.at.IsZero() {
			src.Brief += ", " + e.at.UTC().Format("2006-01-02")
		}
		keys[i] = src
	}
	return keys, nil
}

func SealAge(at, now time.Time) string {
	if at.IsZero() {
		return ""
	}
	d := now.Sub(at)
	switch {
	case d < time.Minute:
		return "0m"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d/time.Minute))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	return fmt.Sprintf("%dd", int(d/(24*time.Hour)))
}

func (c Client) ClusterSealCerts(kubeconfig, context string, ctl SealController) ([]SealCertSource, []string) {
	var why []string
	keys, err := c.SealKeys(kubeconfig, context, ctl.Namespace)
	if err == nil {
		return keys, nil
	}
	why = append(why, "sealing key secrets: "+shortSealErr(err))
	src, rest := c.serviceSealCert(kubeconfig, context, ctl)
	why = append(why, rest...)
	if src.Kind == "" {
		return nil, why
	}
	return []SealCertSource{src}, why
}

func (c Client) ClusterSealCert(kubeconfig, context string, ctl SealController) (SealCertSource, []string) {
	srcs, why := c.ClusterSealCerts(kubeconfig, context, ctl)
	if len(srcs) == 0 {
		return SealCertSource{}, why
	}
	return srcs[0], why
}

func (c Client) serviceSealCert(kubeconfig, context string, ctl SealController) (SealCertSource, []string) {
	var why []string
	if !ctl.known() {
		why = append(why, "no controller service in namespace "+ctl.Namespace)
		return SealCertSource{}, why
	}
	pemBytes, err := c.FetchSealCert(kubeconfig, context, ctl)
	if err == nil {
		_, perr := ParseSealCert(pemBytes)
		if perr == nil {
			brief := ctl.String() + " /v1/cert.pem"
			if at, ok := SealCertStart(pemBytes); ok {
				brief += ", " + at.UTC().Format("2006-01-02")
			}
			src := SealCertSource{PEM: pemBytes, Kind: SealCertService, Desc: ctl.String(), Brief: brief}
			if at, ok := SealCertStart(pemBytes); ok {
				src.Created = at
			}
			return src, why
		}
		why = append(why, "controller /v1/cert.pem: "+perr.Error())
	} else {
		why = append(why, "controller /v1/cert.pem: "+shortSealErr(err))
	}
	return SealCertSource{}, why
}

func SealCertStart(pemBytes []byte) (time.Time, bool) {
	rest := pemBytes
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return time.Time{}, false
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return time.Time{}, false
		}
		return cert.NotBefore, true
	}
}

func shortSealErr(err error) string {
	return shell.OneLine(err.Error())
}

func LocalSealCert(path, label string) (SealCertSource, error) {
	pemBytes, err := os.ReadFile(path)
	if err != nil {
		return SealCertSource{}, err
	}
	if _, err := ParseSealCert(pemBytes); err != nil {
		return SealCertSource{}, fmt.Errorf("%s: %v", label, err)
	}
	return SealCertSource{PEM: pemBytes, Kind: SealCertLocal, Desc: label}, nil
}

func (c Client) SealSecretFor(kubeconfig, context, ns, name string, cfg SealConfig) (SealResult, error) {
	raw, err := c.kubectlOut("get", "secret", name, "-n", ns, "-o", "json", "--kubeconfig", kubeconfig, "--context", context)
	if err != nil {
		return SealResult{}, err
	}
	pub, err := ParseSealCert(cfg.Cert.PEM)
	if err != nil {
		return SealResult{}, fmt.Errorf("%s: %v", cfg.Cert.Line(), err)
	}
	doc, err := SealSecretAs(raw, ns, cfg.TargetNS, cfg.TargetName, cfg.TargetSecretName, pub, cfg.Scope, rand.Reader)
	return SealResult{YAML: doc, Source: cfg.Cert.Line()}, err
}

func (c Client) ApplyYAML(kubeconfig, context, doc string) (string, error) {
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: []string{"apply", "-f", "-", "--kubeconfig", kubeconfig, "--context", context},
		Stdin: doc, Combined: true})
	if res.Err != nil {
		return "", fmt.Errorf("%s", shell.FailText(res.Stdout, res.Err))
	}
	return strings.TrimSpace(string(res.Stdout)), nil
}

func SealShort(err error) string {
	return shell.OneLine(err.Error())
}
