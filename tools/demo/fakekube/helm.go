package main

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type revision struct {
	chartVersion string
	appVersion   string
	values       map[string]any
	ago          time.Duration
	desc         string
}

type release struct {
	ns, name, chart string
	defaults        map[string]any
	revs            []revision
}

func demoReleases(env string) []release {
	h := time.Hour
	d := 24 * time.Hour
	return []release{
		{ns: "shop", name: "web", chart: "web",
			defaults: map[string]any{"replicaCount": 1, "image": map[string]any{"repository": "nginx", "tag": "1.25-alpine", "pullPolicy": "IfNotPresent"},
				"service": map[string]any{"type": "ClusterIP", "port": 80}, "ingress": map[string]any{"enabled": false},
				"resources": map[string]any{"limits": map[string]any{"cpu": "200m", "memory": "128Mi"}}},
			revs: []revision{
				{"1.2.0", "1.25", map[string]any{"replicaCount": 2, "image": map[string]any{"tag": "1.25-alpine"}, "ingress": map[string]any{"enabled": true, "host": "shop." + env + ".example.com"}}, 41 * d, "Install complete"},
				{"1.3.0", "1.26", map[string]any{"replicaCount": 2, "image": map[string]any{"tag": "1.26-alpine"}, "ingress": map[string]any{"enabled": true, "host": "shop." + env + ".example.com"}}, 20 * d, "Upgrade complete"},
				{"1.3.1", "1.26", map[string]any{"replicaCount": 2, "image": map[string]any{"tag": "1.26-alpine"}, "ingress": map[string]any{"enabled": true, "host": "shop." + env + ".example.com", "tls": true}}, 6 * d, "Upgrade complete"},
				{"1.4.0", "1.27", map[string]any{"replicaCount": 2, "image": map[string]any{"tag": "1.27-alpine"}, "ingress": map[string]any{"enabled": true, "host": "shop." + env + ".example.com", "tls": true}, "featureFlags": map[string]any{"newCheckout": true}}, 13 * h, "Upgrade complete"},
			}},
		{ns: "shop", name: "redis", chart: "redis",
			defaults: map[string]any{"architecture": "replication", "auth": map[string]any{"enabled": true}, "master": map[string]any{"persistence": map[string]any{"size": "8Gi"}}},
			revs: []revision{
				{"20.1.3", "7.4.0", map[string]any{"architecture": "standalone", "master": map[string]any{"persistence": map[string]any{"size": "20Gi"}}}, 41 * d, "Install complete"},
				{"20.1.7", "7.4.1", map[string]any{"architecture": "standalone", "master": map[string]any{"persistence": map[string]any{"size": "20Gi"}}}, 9 * d, "Upgrade complete"},
			}},
		{ns: "monitoring", name: "kube-prometheus-stack", chart: "kube-prometheus-stack",
			defaults: map[string]any{"grafana": map[string]any{"enabled": true}, "alertmanager": map[string]any{"enabled": true}, "prometheus": map[string]any{"prometheusSpec": map[string]any{"retention": "10d"}}},
			revs: []revision{
				{"62.7.0", "v0.76.1", map[string]any{"prometheus": map[string]any{"prometheusSpec": map[string]any{"retention": "15d"}}}, 120 * d, "Install complete"},
				{"65.1.0", "v0.77.1", map[string]any{"prometheus": map[string]any{"prometheusSpec": map[string]any{"retention": "15d"}}, "alertmanager": map[string]any{"enabled": false}}, 8 * d, "Upgrade complete"},
			}},
		{ns: "argocd", name: "argo-cd", chart: "argo-cd",
			defaults: map[string]any{"server": map[string]any{"replicas": 1}, "dex": map[string]any{"enabled": true}},
			revs: []revision{
				{"7.6.8", "v2.12.4", map[string]any{"server": map[string]any{"replicas": 2}, "dex": map[string]any{"enabled": false}}, 17 * d, "Install complete"},
			}},
	}
}

func (r release) manifest(v revision) string {
	vals := mergeValues(r.defaults, v.values)
	var b strings.Builder
	switch r.name {
	case "web":
		img := get(vals, "image")
		fmt.Fprintf(&b, "---\n# Source: web/templates/service.yaml\napiVersion: v1\nkind: Service\nmetadata:\n  name: web\n  labels:\n    app.kubernetes.io/name: web\n    helm.sh/chart: web-%s\nspec:\n  type: ClusterIP\n  ports:\n    - port: 80\n      targetPort: http\n  selector:\n    app: web\n", v.chartVersion)
		fmt.Fprintf(&b, "---\n# Source: web/templates/deployment.yaml\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  labels:\n    app.kubernetes.io/name: web\n    helm.sh/chart: web-%s\nspec:\n  replicas: %v\n  selector:\n    matchLabels:\n      app: web\n  template:\n    metadata:\n      labels:\n        app: web\n    spec:\n      containers:\n        - name: nginx\n          image: \"%s:%s\"\n          ports:\n            - name: http\n              containerPort: 8080\n          resources:\n            limits:\n              cpu: 200m\n              memory: 128Mi\n",
			v.chartVersion, get(vals, "replicaCount"), str(img, "repository"), str(img, "tag"))
		if get(vals, "ingress", "enabled") == true {
			fmt.Fprintf(&b, "---\n# Source: web/templates/ingress.yaml\napiVersion: networking.k8s.io/v1\nkind: Ingress\nmetadata:\n  name: web\nspec:\n  ingressClassName: nginx\n")
			if get(vals, "ingress", "tls") == true {
				fmt.Fprintf(&b, "  tls:\n    - hosts:\n        - %s\n      secretName: web-tls\n", str(vals, "ingress", "host"))
			}
			fmt.Fprintf(&b, "  rules:\n    - host: %s\n      http:\n        paths:\n          - path: /\n            pathType: Prefix\n            backend:\n              service:\n                name: web\n                port:\n                  number: 80\n", str(vals, "ingress", "host"))
		}
		if get(vals, "featureFlags", "newCheckout") == true {
			fmt.Fprintf(&b, "---\n# Source: web/templates/configmap.yaml\napiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: web-flags\ndata:\n  FEATURE_NEW_CHECKOUT: \"true\"\n")
		}
	default:
		fmt.Fprintf(&b, "---\n# Source: %s/templates/statefulset.yaml\napiVersion: apps/v1\nkind: StatefulSet\nmetadata:\n  name: %s\n  labels:\n    helm.sh/chart: %s-%s\n    app.kubernetes.io/version: %q\nspec:\n  replicas: 1\n", r.chart, r.name, r.chart, v.chartVersion, v.appVersion)
	}
	return b.String()
}

func mergeValues(base, over map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range over {
		if bm, ok := out[k].(map[string]any); ok {
			if om, ok := v.(map[string]any); ok {
				out[k] = mergeValues(bm, om)
				continue
			}
		}
		out[k] = v
	}
	return out
}

func (r release) releaseJSON(rev int, v revision, status string, now time.Time) map[string]any {
	deployed := now.Add(-v.ago)
	notes := fmt.Sprintf("%s is deployed.\n\nGet the application URL by running:\n  kubectl -n %s port-forward svc/%s 8080:80\n  open http://127.0.0.1:8080\n", r.name, r.ns, r.name)
	return map[string]any{
		"name": r.name, "namespace": r.ns, "version": rev,
		"info": map[string]any{"first_deployed": ts(now.Add(-r.revs[0].ago)), "last_deployed": ts(deployed), "deleted": "",
			"description": v.desc, "status": status, "notes": notes},
		"chart": map[string]any{
			"metadata": map[string]any{"name": r.chart, "version": v.chartVersion, "appVersion": v.appVersion, "apiVersion": "v2",
				"description": "A Helm chart for " + r.name, "type": "application"},
			"values": r.defaults,
		},
		"config":   v.values,
		"manifest": r.manifest(v),
	}
}

func encodeRelease(rel map[string]any) string {
	js, _ := json.Marshal(rel)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(js)
	zw.Close()
	return base64.StdEncoding.EncodeToString(gz.Bytes())
}

func decodeRelease(s string) (map[string]any, error) {
	raw, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	js, err := io.ReadAll(zr)
	if err != nil {
		return nil, err
	}
	var rel map[string]any
	return rel, json.Unmarshal(js, &rel)
}

func releaseSecret(ctx string, rel map[string]any, created time.Time) obj {
	n, ns := str(rel, "name"), str(rel, "namespace")
	rev := num(rel, "version")
	status := str(rel, "info", "status")
	sn := fmt.Sprintf("sh.helm.release.v1.%s.v%d", n, rev)
	return obj{"apiVersion": "v1", "kind": "Secret", "type": "helm.sh/release.v1",
		"metadata": obj{"name": sn, "namespace": ns, "uid": uid(ctx, "helm", ns, sn), "creationTimestamp": ts(created),
			"labels": obj{"owner": "helm", "name": n, "status": status, "version": strconv.Itoa(rev), "modifiedAt": strconv.FormatInt(created.Unix(), 10)}},
		"data": obj{"release": b64(encodeRelease(rel))}}
}

func (b *builder) helmReleases() {
	for _, r := range demoReleases(b.env()) {
		for i, v := range r.revs {
			status := "superseded"
			if i == len(r.revs)-1 {
				status = "deployed"
			}
			rel := r.releaseJSON(i+1, v, status, b.now)
			b.c.add(releaseSecret(b.spec.name, rel, b.now.Add(-v.ago)))
		}
	}
}

type helmFlags struct {
	ns, kubeconfig, ctx string
	pos                 []string
	version, values     string
	output              string
	createNS            bool
}

func parseHelm(args []string) helmFlags {
	var f helmFlags
	for i := 0; i < len(args); i++ {
		a := args[i]
		val := func() string {
			if _, v, ok := strings.Cut(a, "="); ok {
				return v
			}
			if i+1 < len(args) {
				i++
				return args[i]
			}
			return ""
		}
		switch {
		case a == "-n" || a == "--namespace" || strings.HasPrefix(a, "--namespace="):
			f.ns = val()
		case a == "--kubeconfig" || strings.HasPrefix(a, "--kubeconfig="):
			f.kubeconfig = val()
		case a == "--kube-context" || strings.HasPrefix(a, "--kube-context="):
			f.ctx = val()
		case a == "--version" || strings.HasPrefix(a, "--version="):
			f.version = val()
		case a == "-f" || a == "--values" || strings.HasPrefix(a, "--values="):
			f.values = val()
		case a == "--create-namespace":
			f.createNS = true
		case a == "-o" || a == "--output" || strings.HasPrefix(a, "--output="):
			f.output = val()
		case a == "--versions":
			f.pos = append(f.pos, a)
		case strings.HasPrefix(a, "-"):
		default:
			f.pos = append(f.pos, a)
		}
	}
	return f
}

func helmMain(args []string) int {
	if len(args) == 0 {
		return unknown("helm", args)
	}
	f := parseHelm(args[1:])
	if f.ctx == "" {
		f.ctx = currentContext(kubeconfigPath(f.kubeconfig))
	}
	if f.ns == "" {
		f.ns = "default"
	}
	switch args[0] {
	case "version":
		fmt.Println(`version.BuildInfo{Version:"v3.16.2", GitCommit:"13654a52f7c70a143b1dd51416d633e1071faffb", GitTreeState:"clean", GoVersion:"go1.22.7"}`)
		return 0
	case "rollback":
		if len(f.pos) == 0 {
			fmt.Fprintln(os.Stderr, "Error: \"helm rollback\" requires at least 1 argument")
			return 1
		}
		time.Sleep(900 * time.Millisecond)
		return mutate(func(w *world) int { return helmRollback(newCl(w, f.ctx), f) })
	case "repo":
		fmt.Println("Hang tight while we grab the latest from your chart repositories...")
		fmt.Println("Update Complete. ⎈Happy Helming!⎈")
		return 0
	case "search":
		return helmSearch(f)
	case "show":
		return helmShow(f)
	case "template":
		return helmTemplate(f)
	case "install":
		if len(f.pos) < 2 {
			fmt.Fprintln(os.Stderr, "Error: \"helm install\" requires at least 2 arguments")
			return 1
		}
		time.Sleep(400 * time.Millisecond)
		return mutate(func(w *world) int { return helmInstall(newCl(w, f.ctx), f, false) })
	case "upgrade":
		if len(f.pos) < 1 {
			fmt.Fprintln(os.Stderr, "Error: \"helm upgrade\" requires at least 1 argument")
			return 1
		}
		time.Sleep(400 * time.Millisecond)
		return mutate(func(w *world) int { return helmInstall(newCl(w, f.ctx), f, true) })
	case "uninstall":
		if len(f.pos) == 0 {
			fmt.Fprintln(os.Stderr, "Error: \"helm uninstall\" requires at least 1 argument")
			return 1
		}
		time.Sleep(700 * time.Millisecond)
		return mutate(func(w *world) int {
			c := newCl(w, f.ctx)
			found := false
			for _, s := range helmSecrets(c, f.ns, f.pos[0]) {
				c.remove(s)
				found = true
			}
			if !found {
				fmt.Fprintf(os.Stderr, "Error: uninstall: Release not loaded: %s: release: not found\n", f.pos[0])
				return 1
			}
			fmt.Printf("release \"%s\" uninstalled\n", f.pos[0])
			return 0
		})
	}
	return unknown("helm", args)
}

func helmSecrets(c *cl, ns, rel string) []obj {
	var out []obj
	for _, o := range c.objs() {
		if str(o, "kind") == "Secret" && nsOf(o) == ns && str(o, "metadata", "labels", "owner") == "helm" && str(o, "metadata", "labels", "name") == rel {
			out = append(out, o)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, _ := strconv.Atoi(str(out[i], "metadata", "labels", "version"))
		b, _ := strconv.Atoi(str(out[j], "metadata", "labels", "version"))
		return a < b
	})
	return out
}

func secretRelease(s obj) map[string]any {
	inner, _ := base64.StdEncoding.DecodeString(str(s, "data", "release"))
	rel, _ := decodeRelease(string(inner))
	return rel
}

func helmRollback(c *cl, f helmFlags) int {
	name := f.pos[0]
	secs := helmSecrets(c, f.ns, name)
	if len(secs) == 0 {
		fmt.Fprintf(os.Stderr, "Error: release: not found\n")
		return 1
	}
	last := secretRelease(secs[len(secs)-1])
	target := num(last, "version") - 1
	if len(f.pos) > 1 {
		target, _ = strconv.Atoi(f.pos[1])
	}
	var src map[string]any
	for _, s := range secs {
		if r := secretRelease(s); num(r, "version") == target {
			src = r
		}
	}
	if src == nil || target < 1 {
		fmt.Fprintf(os.Stderr, "Error: release has no %d version\n", target)
		return 1
	}
	for _, s := range secs {
		if str(s, "metadata", "labels", "status") == "deployed" {
			r := secretRelease(s)
			sub(r, "info")["status"] = "superseded"
			sub(s, "metadata", "labels")["status"] = "superseded"
			sub(s, "data")["release"] = b64(encodeRelease(r))
		}
	}
	next := num(last, "version") + 1
	src["version"] = next
	info := sub(src, "info")
	info["status"] = "deployed"
	info["description"] = fmt.Sprintf("Rollback to %d", target)
	info["last_deployed"] = ts(c.now)
	c.add(releaseSecret(c.ctx, src, c.now))

	if d := c.find("deploy", f.ns, name); d != nil {
		if tag := str(src, "config", "image", "tag"); tag != "" {
			if cs := list(d, "spec", "template", "spec", "containers"); len(cs) > 0 {
				img := str(cs[0], "image")
				if i := strings.LastIndex(img, ":"); i > 0 {
					cs[0].(obj)["image"] = img[:i+1] + tag
				}
			}
		}
		if rc := num(src, "config", "replicaCount"); rc > 0 {
			sub(d, "spec")["replicas"] = rc
		}
		c.reconcile()
	}
	fmt.Println("Rollback was a success! Happy Helming!")
	return 0
}

func yamlText(v any) string {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	_ = enc.Encode(v)
	return b.String()
}

type repoChart struct {
	name, version, app, desc string
	values                   map[string]any
}

func repoCharts() []repoChart {
	return []repoChart{
		{"kafbat-ui/kafka-ui", "1.4.0", "v1.2.0", "A UI for Apache Kafka", map[string]any{"replicaCount": 1, "service": map[string]any{"type": "ClusterIP", "port": 8080}, "image": map[string]any{"repository": "ghcr.io/kafbat/kafka-ui", "tag": "v1.2.0"}}},
		{"kafbat-ui/kafka-ui", "1.3.1", "v1.1.0", "A UI for Apache Kafka", map[string]any{"replicaCount": 1, "service": map[string]any{"type": "ClusterIP", "port": 8080}, "image": map[string]any{"repository": "ghcr.io/kafbat/kafka-ui", "tag": "v1.1.0"}}},
		{"bitnami/nginx", "18.2.0", "1.27.0", "nginx", map[string]any{"replicaCount": 1, "image": map[string]any{"registry": "docker.io", "repository": "bitnami/nginx", "tag": "1.27.0"}}},
		{"bitnami/nginx", "18.1.0", "1.26.0", "nginx", map[string]any{"replicaCount": 1, "image": map[string]any{"registry": "docker.io", "repository": "bitnami/nginx", "tag": "1.26.0"}}},
		{"jetstack/cert-manager", "v1.17.1", "v1.17.1", "cert-manager", map[string]any{"crds": map[string]any{"enabled": true}}},
		{"jetstack/cert-manager", "v1.16.2", "v1.16.2", "cert-manager", map[string]any{"crds": map[string]any{"enabled": true}}},
		{"metrics-server/metrics-server", "3.12.2", "0.7.2", "metrics-server", map[string]any{}},
		{"metallb/metallb", "0.14.9", "v0.14.9", "metallb", map[string]any{}},
		{"sealed-secrets/sealed-secrets", "2.17.2", "0.28.0", "sealed-secrets", map[string]any{}},
		{"argo/argo-cd", "7.8.0", "v2.14.0", "argo-cd", map[string]any{}},
		{"prometheus-community/kube-prometheus-stack", "70.4.1", "v0.80.0", "kube-prometheus-stack", map[string]any{}},
		{"prometheus-community/kube-prometheus-stack", "65.1.0", "v0.77.1", "kube-prometheus-stack", map[string]any{}},
		{"istio/base", "1.24.2", "1.24.2", "istio base", map[string]any{}},
		{"istio/istiod", "1.24.2", "1.24.2", "istiod", map[string]any{}},
	}
}

func helmSearch(f helmFlags) int {
	query := ""
	versions := false
	for _, a := range f.pos {
		if a == "repo" {
			continue
		}
		if a == "--versions" {
			versions = true
			continue
		}
		if query == "" {
			query = a
		}
	}
	type row struct {
		Name        string `json:"name"`
		Version     string `json:"version"`
		AppVersion  string `json:"app_version"`
		Description string `json:"description"`
	}
	var rows []row
	seen := map[string]bool{}
	for _, c := range repoCharts() {
		if query != "" && !strings.Contains(c.name, query) {
			continue
		}
		if !versions && seen[c.name] {
			continue
		}
		seen[c.name] = true
		rows = append(rows, row{Name: c.name, Version: c.version, AppVersion: c.app, Description: c.desc})
	}
	if f.output == "json" {
		enc := json.NewEncoder(os.Stdout)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(rows)
		return 0
	}
	fmt.Println("NAME                   \tCHART VERSION\tAPP VERSION\tDESCRIPTION")
	for _, r := range rows {
		fmt.Printf("%-22s\t%-13s\t%-11s\t%s\n", r.Name, r.Version, r.AppVersion, r.Description)
	}
	return 0
}

func chartBase(name string) string {
	if i := strings.LastIndex(name, "/"); i >= 0 {
		return name[i+1:]
	}
	return name
}

func chartMatch(c repoChart, name string) bool {
	return c.name == name || strings.HasSuffix(c.name, "/"+name) || chartBase(c.name) == name
}

func findChart(name, version string) (repoChart, bool) {
	var latest repoChart
	found := false
	for _, c := range repoCharts() {
		if !chartMatch(c, name) {
			continue
		}
		if version != "" {
			if c.version == version {
				return c, true
			}
			continue
		}
		if !found {
			latest, found = c, true
		}
	}
	return latest, found
}

func helmShow(f helmFlags) int {
	if len(f.pos) < 2 || (f.pos[0] != "values" && f.pos[0] != "chart") {
		fmt.Fprintln(os.Stderr, "Error: helm show values|chart CHART")
		return 1
	}
	c, ok := findChart(f.pos[1], f.version)
	if !ok {
		fmt.Fprintf(os.Stderr, "Error: chart %q not found\n", f.pos[1])
		return 1
	}
	if f.pos[0] == "chart" {
		fmt.Printf("apiVersion: v2\nname: %s\nversion: %s\nappVersion: %s\n", chartBase(c.name), c.version, c.app)
		return 0
	}
	fmt.Print(yamlText(c.values))
	return 0
}

func loadValuesFile(path string) map[string]any {
	if path == "" {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var v map[string]any
	if yaml.Unmarshal(b, &v) != nil {
		return nil
	}
	return v
}

func chartManifest(c repoChart, name, ns string, vals map[string]any) string {
	img := "app:latest"
	if im, ok := vals["image"].(map[string]any); ok {
		repo, _ := im["repository"].(string)
		tag, _ := im["tag"].(string)
		if repo != "" {
			img = repo
			if tag != "" {
				img += ":" + tag
			}
		}
	}
	reps := 1
	switch n := vals["replicaCount"].(type) {
	case int:
		reps = n
	case int64:
		reps = int(n)
	case float64:
		reps = int(n)
	}
	chart := chartBase(c.name) + "-" + c.version
	var b strings.Builder
	fmt.Fprintf(&b, "---\napiVersion: v1\nkind: Service\nmetadata:\n  name: %s\n  namespace: %s\n  labels:\n    app.kubernetes.io/name: %s\n    helm.sh/chart: %s\nspec:\n  type: ClusterIP\n  ports:\n    - port: 80\n      targetPort: http\n  selector:\n    app: %s\n", name, ns, name, chart, name)
	fmt.Fprintf(&b, "---\napiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: %s\n  namespace: %s\n  labels:\n    app.kubernetes.io/name: %s\n    helm.sh/chart: %s\nspec:\n  replicas: %d\n  selector:\n    matchLabels:\n      app: %s\n  template:\n    metadata:\n      labels:\n        app: %s\n    spec:\n      containers:\n        - name: app\n          image: %q\n          ports:\n            - name: http\n              containerPort: 8080\n", name, ns, name, chart, reps, name, name, img)
	return b.String()
}

func helmTemplate(f helmFlags) int {
	if len(f.pos) < 2 {
		fmt.Fprintln(os.Stderr, "Error: \"helm template\" requires at least 2 arguments")
		return 1
	}
	c, ok := findChart(f.pos[1], f.version)
	if ok {
		vals := mergeValues(c.values, loadValuesFile(f.values))
		fmt.Print(chartManifest(c, f.pos[0], f.ns, vals))
		return 0
	}
	for _, r := range demoReleases("dev") {
		if r.chart != f.pos[1] && r.chart != chartBase(f.pos[1]) && r.name != f.pos[0] {
			continue
		}
		ver, app := f.version, ""
		if ver == "" && len(r.revs) > 0 {
			ver = r.revs[len(r.revs)-1].chartVersion
		}
		for _, v := range r.revs {
			if v.chartVersion == ver {
				app = v.appVersion
				break
			}
		}
		fmt.Print(r.manifest(revision{chartVersion: ver, appVersion: app, values: loadValuesFile(f.values)}))
		return 0
	}
	fmt.Fprintf(os.Stderr, "Error: chart %q not found\n", f.pos[1])
	return 1
}

func ensureNS(c *cl, ns string) {
	if c.find("namespaces", "", ns) == nil {
		c.add(obj{"apiVersion": "v1", "kind": "Namespace",
			"metadata": obj{"name": ns, "uid": uid(c.ctx, "ns", ns), "creationTimestamp": ts(c.now),
				"labels": obj{"kubernetes.io/metadata.name": ns}},
			"spec":   obj{"finalizers": []any{"kubernetes"}},
			"status": obj{"phase": "Active"}})
	}
}

func helmInstall(c *cl, f helmFlags, upgrade bool) int {
	name := f.pos[0]
	chart := ""
	if len(f.pos) > 1 {
		chart = f.pos[1]
	}
	secs := helmSecrets(c, f.ns, name)
	if !upgrade && len(secs) > 0 {
		fmt.Fprintln(os.Stderr, "Error: cannot re-use a name that is still in use")
		return 1
	}
	if upgrade && len(secs) == 0 {
		fmt.Fprintln(os.Stderr, "Error: release: not found")
		return 1
	}
	if upgrade && chart == "" {
		last := secretRelease(secs[len(secs)-1])
		chart = str(last, "chart", "metadata", "name")
	}
	rc, ok := findChart(chart, f.version)
	if !ok && !upgrade {
		fmt.Fprintf(os.Stderr, "Error: chart %q not found\n", chart)
		return 1
	}
	vals := map[string]any{}
	rev := 1
	if len(secs) > 0 {
		prev := secretRelease(secs[len(secs)-1])
		rev = num(prev, "version") + 1
		if rc.name == "" {
			rc = repoChart{name: str(prev, "chart", "metadata", "name"), version: str(prev, "chart", "metadata", "version"), app: str(prev, "chart", "metadata", "appVersion"), values: asMap(asMap(prev["chart"])["values"])}
		}
		vals = mergeValues(asMap(prev["config"]), loadValuesFile(f.values))
	} else {
		vals = mergeValues(rc.values, loadValuesFile(f.values))
	}
	if f.createNS {
		ensureNS(c, f.ns)
	}
	if f.version != "" {
		rc.version = f.version
	}
	man := chartManifest(rc, name, f.ns, vals)
	status, desc := "deployed", "Install complete"
	if upgrade {
		desc = "Upgrade complete"
		for _, s := range secs {
			if str(s, "metadata", "labels", "status") == "deployed" {
				r := secretRelease(s)
				sub(r, "info")["status"] = "superseded"
				sub(s, "metadata", "labels")["status"] = "superseded"
				sub(s, "data")["release"] = b64(encodeRelease(r))
			}
		}
	}
	base := chartBase(rc.name)
	rel := map[string]any{
		"name": name, "namespace": f.ns, "version": rev,
		"info": map[string]any{"first_deployed": ts(c.now), "last_deployed": ts(c.now), "deleted": "",
			"description": desc, "status": status, "notes": name + " is deployed.\n\nGet the application URL by running:\n  kubectl -n " + f.ns + " port-forward svc/" + name + " 8080:80\n"},
		"chart": map[string]any{
			"metadata": map[string]any{"name": base, "version": rc.version, "appVersion": rc.app, "apiVersion": "v2"},
			"values":   rc.values,
		},
		"config":   vals,
		"manifest": man,
	}
	c.add(releaseSecret(c.ctx, rel, c.now))
	if upgrade {
		fmt.Printf("Release %q has been upgraded. Happy Helming!\nNOTES:\n%s is deployed.\n", name, name)
	} else {
		fmt.Printf("NAME: %s\nNAMESPACE: %s\nSTATUS: deployed\nNOTES:\n%s is deployed.\n  kubectl -n %s port-forward svc/%s 8080:80\n", name, f.ns, name, f.ns, name)
	}
	return 0
}
