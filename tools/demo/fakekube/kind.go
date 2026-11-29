package main

import (
	"encoding/json"
	"fmt"
	"hash/fnv"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type kindNodeRec struct {
	Role   string `json:"role"`
	ID     string `json:"id"`
	CPU    string `json:"cpu"`
	Mem    string `json:"mem"`
	MemPct string `json:"memPct"`
}

type kindClusterRec struct {
	Name    string        `json:"name"`
	Image   string        `json:"image"`
	Created time.Time     `json:"created"`
	Nodes   []kindNodeRec `json:"nodes"`
	Proxy   bool          `json:"proxy,omitempty"`
}

type kindState struct {
	Clusters []kindClusterRec `json:"clusters"`
}

func kindStatePath() string { return filepath.Join(demoDir(), "kind.json") }

func lockKind() func() {
	f, err := os.OpenFile(kindStatePath()+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	_ = syscall.Flock(int(f.Fd()), syscall.LOCK_EX)
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}
}

func loadKind() *kindState {
	s := &kindState{}
	b, err := os.ReadFile(kindStatePath())
	if err != nil {
		return s
	}
	_ = json.Unmarshal(b, s)
	return s
}

func (s *kindState) save() error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	tmp := kindStatePath() + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, kindStatePath())
}

func mutateKind(fn func(s *kindState) int) int {
	unlock := lockKind()
	defer unlock()
	s := loadKind()
	code := fn(s)
	if err := s.save(); err != nil {
		return 1
	}
	return code
}

func (s *kindState) find(name string) (int, *kindClusterRec) {
	for i := range s.Clusters {
		if s.Clusters[i].Name == name {
			return i, &s.Clusters[i]
		}
	}
	return -1, nil
}

func kindNodeID(cluster, role string, i int) string {
	h := fnv.New64a()
	fmt.Fprintf(h, "%s/%s/%d", cluster, role, i)
	return fmt.Sprintf("%012x", h.Sum64())[:12]
}

func dockerUpStatus(created, now time.Time) string {
	d := now.Sub(created)
	if d < 0 {
		d = 0
	}
	switch {
	case d < time.Second:
		return "Up Less than a second"
	case d < time.Minute:
		n := int(d.Seconds())
		if n == 1 {
			return "Up 1 second"
		}
		return fmt.Sprintf("Up %d seconds", n)
	case d < time.Hour:
		n := int(d.Minutes())
		if n == 1 {
			return "Up 1 minute"
		}
		return fmt.Sprintf("Up %d minutes", n)
	case d < 24*time.Hour:
		n := int(d.Hours())
		if n == 1 {
			return "Up 1 hour"
		}
		return fmt.Sprintf("Up %d hours", n)
	default:
		n := int(d.Hours()) / 24
		if n == 1 {
			return "Up 1 day"
		}
		return fmt.Sprintf("Up %d days", n)
	}
}

func makeKindNodes(name, image string, planes, workers int, cpu, mem, memPct string) []kindNodeRec {
	if planes < 1 {
		planes = 1
	}
	if workers < 0 {
		workers = 0
	}
	var nodes []kindNodeRec
	n := 0
	add := func(role, c, m, p string) {
		nodes = append(nodes, kindNodeRec{Role: role, ID: kindNodeID(name, role, n), CPU: c, Mem: m, MemPct: p})
		n++
	}
	for i := 0; i < planes; i++ {
		role := "control-plane"
		if i > 0 {
			role = "control-plane" + strconv.Itoa(i+1)
		}
		add(role, cpu, mem, memPct)
	}
	for i := 0; i < workers; i++ {
		role := "worker"
		if i > 0 {
			role = "worker" + strconv.Itoa(i+1)
		}
		add(role, cpu, mem, memPct)
	}
	return nodes
}

func writeKindKubeconfig(path, name, ns string) error {
	if ns == "" {
		ns = "default"
	}
	ctx := "kind-" + name
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	cfg := map[string]any{
		"apiVersion": "v1", "kind": "Config", "preferences": map[string]any{},
		"current-context": ctx,
		"clusters":        []any{cluster(ctx, "https://127.0.0.1:41235")},
		"contexts":        []any{context(ctx, ns)},
		"users": []any{map[string]any{"name": ctx, "user": map[string]any{
			"client-certificate-data": b64("-----BEGIN CERTIFICATE-----\ndemo placeholder, not a certificate\n-----END CERTIFICATE-----\n"),
			"client-key-data":         b64("-----BEGIN PRIVATE KEY-----\ndemo placeholder, not a key\n-----END PRIVATE KEY-----\n"),
		}}},
	}
	return writeKubeconfig(path, cfg)
}

type demoChart struct {
	ns, name, chart, ver string
	ago                  time.Duration
}

func seedKindContext(w *world, name string, workers int, kubelet string, age time.Duration, now time.Time, charts []demoChart) {
	ctx := "kind-" + name
	nodes := []string{name + "-control-plane"}
	for i := 0; i < workers; i++ {
		suffix := "worker"
		if i > 0 {
			suffix = "worker" + strconv.Itoa(i+1)
		}
		nodes = append(nodes, name+"-"+suffix)
	}
	if kubelet == "" {
		kubelet = "v1.31.2"
	}
	if age == 0 {
		age = time.Hour
	}
	c := newCl(w, ctx)
	c.now = now
	b := &builder{c: c, spec: contextSpec{name: ctx, nodes: nodes, kubelet: kubelet, nodeAge: age}, now: now}
	for i, n := range nodes {
		b.node(n, i)
	}
	nss := map[string]bool{"default": true, "kube-system": true}
	for _, ch := range charts {
		if ch.ns != "" {
			nss[ch.ns] = true
		}
	}
	for _, ns := range []string{"default", "kube-system", "metallb-system", "cert-manager"} {
		if nss[ns] {
			b.namespace(ns)
			delete(nss, ns)
		}
	}
	for ns := range nss {
		b.namespace(ns)
	}
	addDemoPod(c, ctx, "kube-system", "coredns-0", "registry.k8s.io/coredns/coredns:v1.11.3", now, age)
	addDemoPod(c, ctx, "kube-system", "coredns-1", "registry.k8s.io/coredns/coredns:v1.11.3", now, age)
	addDemoPod(c, ctx, "kube-system", "kube-proxy-"+name, "registry.k8s.io/kube-proxy:"+kubelet, now, age)
	for _, ch := range charts {
		addDemoPod(c, ctx, ch.ns, ch.name+"-0", ch.chart+":"+ch.ver, now, ch.ago)
		rel := release{
			ns: ch.ns, name: ch.name, chart: ch.chart,
			revs: []revision{{chartVersion: ch.ver, appVersion: ch.ver, values: map[string]any{}, ago: ch.ago, desc: "Install complete"}},
		}
		secret := rel.releaseJSON(1, rel.revs[0], "deployed", now)
		c.add(releaseSecret(ctx, secret, now.Add(-ch.ago)))
	}
}

func addDemoPod(c *cl, ctx, ns, name, image string, now time.Time, age time.Duration) {
	started := ts(now.Add(-age))
	c.add(obj{
		"apiVersion": "v1", "kind": "Pod",
		"metadata": obj{"name": name, "namespace": ns, "uid": uid(ctx, "pod", ns, name), "creationTimestamp": started,
			"labels": obj{"app": name}},
		"spec": obj{"containers": []any{obj{"name": "app", "image": image}}},
		"status": obj{"phase": "Running", "podIP": "10.244.0.8",
			"containerStatuses": []any{obj{"name": "app", "ready": true, "restartCount": 0, "state": obj{"running": obj{"startedAt": started}}}}},
	})
}

func kindHomeKubeconfig(name string) string {
	home, _ := os.UserHomeDir()
	base := "k2"
	if name != "k2" {
		base = "k2-" + name
	}
	return filepath.Join(home, ".kube", base)
}

func initKindDemo(w *world, now time.Time) error {
	dev := kindClusterRec{
		Name: "dev", Image: "kindest/node:v1.31.2", Created: now.Add(-3 * time.Hour),
		Nodes: makeKindNodes("dev", "kindest/node:v1.31.2", 1, 0, "18.40%", "3.200GiB / 16.00GiB", "20.00%"),
		Proxy: true,
	}
	lab := kindClusterRec{
		Name: "lab", Image: "kindest/node:v1.32.2", Created: now.Add(-40 * time.Minute),
		Nodes: makeKindNodes("lab", "kindest/node:v1.32.2", 1, 1, "7.10%", "1.800GiB / 16.00GiB", "11.25%"),
	}
	s := &kindState{Clusters: []kindClusterRec{dev, lab}}
	if err := s.save(); err != nil {
		return err
	}
	if err := writeKindKubeconfig(kindHomeKubeconfig("dev"), "dev", "shop"); err != nil {
		return err
	}
	if err := writeKindKubeconfig(kindHomeKubeconfig("lab"), "lab", "default"); err != nil {
		return err
	}
	seedKindContext(w, "lab", 1, "v1.32.2", 40*time.Minute, now, []demoChart{
		{"metallb-system", "metallb", "metallb", "0.14.9", 40 * time.Minute},
		{"kube-system", "metrics-server", "metrics-server", "3.12.2", 40 * time.Minute},
		{"cert-manager", "cert-manager", "cert-manager", "1.16.2", 40 * time.Minute},
	})
	return nil
}

func kindMain(args []string) int {
	if len(args) == 0 {
		return unknown("kind", args)
	}
	switch {
	case args[0] == "get" && len(args) > 1 && args[1] == "clusters":
		unlock := lockKind()
		defer unlock()
		s := loadKind()
		for _, c := range s.Clusters {
			fmt.Println(c.Name)
		}
		return 0
	case args[0] == "create" && len(args) > 1 && args[1] == "cluster":
		return kindCreate(args[2:])
	case args[0] == "delete" && len(args) > 1 && args[1] == "cluster":
		return kindDelete(args[2:])
	case args[0] == "version":
		fmt.Println("kind v0.27.0 go1.24.0 linux/amd64")
		return 0
	default:
		return unknown("kind", args)
	}
}

func parseKindFlags(args []string) (name, kubeconfig, config, image string) {
	name = "kind"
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
		case a == "--name" || strings.HasPrefix(a, "--name="):
			name = val()
		case a == "--kubeconfig" || strings.HasPrefix(a, "--kubeconfig="):
			kubeconfig = val()
		case a == "--config" || strings.HasPrefix(a, "--config="):
			config = val()
		case a == "--image" || strings.HasPrefix(a, "--image="):
			image = val()
		}
	}
	return
}

func kindConfigInfo(path string) (planes, workers int, image string) {
	planes = 1
	if path == "" {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	planes, workers = 0, 0
	for _, line := range strings.Split(string(b), "\n") {
		l := strings.TrimSpace(line)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		low := strings.ToLower(l)
		if strings.HasPrefix(low, "image:") {
			image = strings.Trim(strings.TrimSpace(l[6:]), `"'`)
			continue
		}
		if !strings.Contains(low, "role:") {
			continue
		}
		switch {
		case strings.Contains(low, "worker"):
			workers++
		case strings.Contains(low, "control-plane"):
			planes++
		}
	}
	if planes == 0 {
		planes = 1
	}
	return
}

func kindImageVersion(image string) string {
	i := strings.LastIndex(image, ":")
	if i < 0 || i == len(image)-1 {
		return "v1.31.2"
	}
	return image[i+1:]
}

func sayKind(line string, wait time.Duration) {
	fmt.Fprintln(os.Stdout, line)
	_ = os.Stdout.Sync()
	if wait > 0 {
		time.Sleep(wait)
	}
}

func kindCreate(args []string) int {
	name, kc, cfg, image := parseKindFlags(args)
	if name == "" {
		name = "kind"
	}
	planes, workers, cfgImage := kindConfigInfo(cfg)
	if image == "" {
		image = cfgImage
	}
	if image == "" {
		image = "kindest/node:v1.31.2"
	}
	if kc == "" {
		kc = kindHomeKubeconfig(name)
	}
	unlock := lockKind()
	s := loadKind()
	if _, hit := s.find(name); hit != nil {
		unlock()
		fmt.Fprintf(os.Stderr, "ERROR: failed to create cluster: node(s) already exist for a cluster with the name %q\n", name)
		return 1
	}
	unlock()

	sayKind(fmt.Sprintf("Creating cluster %q ...", name), 400*time.Millisecond)
	sayKind(fmt.Sprintf(" • Ensuring node image (%s) 🖼", image), 500*time.Millisecond)
	sayKind(fmt.Sprintf(" ✓ Ensuring node image (%s) 🖼", image), 350*time.Millisecond)
	pack := "📦"
	if planes+workers > 1 {
		pack = strings.Repeat("📦", planes+workers)
	}
	sayKind(" • Preparing nodes "+pack, 600*time.Millisecond)
	sayKind(" ✓ Preparing nodes "+pack, 400*time.Millisecond)
	sayKind(" • Writing configuration 📜", 350*time.Millisecond)
	sayKind(" ✓ Writing configuration 📜", 350*time.Millisecond)
	sayKind(" • Starting control-plane 🕹️", 700*time.Millisecond)
	sayKind(" ✓ Starting control-plane 🕹️", 500*time.Millisecond)
	if workers > 0 {
		sayKind(" • Joining worker nodes 🚜", 500*time.Millisecond)
		sayKind(" ✓ Joining worker nodes 🚜", 400*time.Millisecond)
	}
	sayKind(" • Installing CNI 🔌", 450*time.Millisecond)
	sayKind(" ✓ Installing CNI 🔌", 350*time.Millisecond)
	sayKind(" • Installing StorageClass 💾", 400*time.Millisecond)
	sayKind(" ✓ Installing StorageClass 💾", 300*time.Millisecond)
	sayKind(fmt.Sprintf("Set kubectl context to %q", "kind-"+name), 200*time.Millisecond)
	sayKind("", 0)
	sayKind("You can now use your cluster with:", 0)
	sayKind("", 0)
	sayKind("kubectl cluster-info --context kind-"+name, 0)
	sayKind("", 0)
	sayKind("Thanks for using kind! 😊", 200*time.Millisecond)

	now := time.Now()
	rec := kindClusterRec{
		Name: name, Image: image, Created: now,
		Nodes: makeKindNodes(name, image, planes, workers, "4.20%", "420.0MiB / 16.00GiB", "2.56%"),
	}
	return mutateKind(func(s *kindState) int {
		if _, hit := s.find(name); hit != nil {
			fmt.Fprintf(os.Stderr, "ERROR: failed to create cluster: node(s) already exist for a cluster with the name %q\n", name)
			return 1
		}
		s.Clusters = append(s.Clusters, rec)
		if err := writeKindKubeconfig(kc, name, "default"); err != nil {
			fmt.Fprintln(os.Stderr, "ERROR:", err)
			return 1
		}
		return mutate(func(w *world) int {
			if _, ok := w.Contexts["kind-"+name]; !ok {
				seedKindContext(w, name, workers, kindImageVersion(image), time.Second, now, nil)
			}
			return 0
		})
	})
}

func kindDelete(args []string) int {
	name, _, _, _ := parseKindFlags(args)
	if name == "" {
		name = "kind"
	}
	return mutateKind(func(s *kindState) int {
		i, _ := s.find(name)
		if i < 0 {
			fmt.Fprintf(os.Stderr, "ERROR: unknown cluster %q\n", name)
			return 1
		}
		s.Clusters = append(s.Clusters[:i], s.Clusters[i+1:]...)
		_ = os.Remove(kindHomeKubeconfig(name))
		fmt.Printf("Deleting cluster %q ...\n", name)
		return 0
	})
}

func dockerMain(args []string) int {
	if len(args) == 0 {
		return unknown("docker", args)
	}
	switch args[0] {
	case "ps":
		return dockerPS()
	case "stats":
		return dockerStats(args[1:])
	case "inspect":
		return dockerInspect(args[1:])
	case "logs":
		return dockerLogs(args[1:])
	case "exec":
		return dockerExec(args[1:])
	case "network":
		if len(args) > 1 && args[1] == "inspect" {
			fmt.Print("172.18.0.0/16 ")
			return 0
		}
		return unknown("docker", args)
	default:
		return unknown("docker", args)
	}
}

func dockerPS() int {
	unlock := lockKind()
	defer unlock()
	s := loadKind()
	now := time.Now()
	for _, c := range s.Clusters {
		for _, n := range c.Nodes {
			role := n.Role
			if strings.HasPrefix(role, "control-plane") {
				role = "control-plane"
			} else if strings.HasPrefix(role, "worker") {
				role = "worker"
			}
			fmt.Printf("%s\t%s\t%s\trunning\t%s\t%s\n", c.Name, role, c.Image, dockerUpStatus(c.Created, now), n.ID)
		}
	}
	return 0
}

func dockerStats(args []string) int {
	want := map[string]bool{}
	for _, a := range args {
		if strings.HasPrefix(a, "-") {
			continue
		}
		want[a] = true
	}
	unlock := lockKind()
	defer unlock()
	s := loadKind()
	for _, c := range s.Clusters {
		for _, n := range c.Nodes {
			if len(want) > 0 && !want[n.ID] {
				continue
			}
			fmt.Printf("%s\t%s-%s\t%s\t%s\t%s\n", n.ID, c.Name, n.Role, n.CPU, n.Mem, n.MemPct)
		}
	}
	return 0
}

func dockerInspect(args []string) int {
	name := ""
	for _, a := range args {
		if !strings.HasPrefix(a, "-") {
			name = a
		}
	}
	fmt.Fprintf(os.Stderr, "Error: No such object: %s\n", name)
	return 1
}

func dockerLogs(args []string) int {
	fmt.Fprintln(os.Stdout, "I0000 starting kubelet")
	fmt.Fprintln(os.Stdout, "I0001 apiserver is ready")
	_ = os.Stdout.Sync()
	follow := false
	for _, a := range args {
		if a == "-f" || a == "--follow" {
			follow = true
		}
	}
	if follow {
		ch := make(chan os.Signal, 1)
		signal.Notify(ch, os.Interrupt, syscall.SIGTERM)
		select {
		case <-ch:
		case <-time.After(30 * time.Minute):
		}
	}
	return 0
}

func dockerExec(args []string) int {
	container, script := "", ""
	var cmd []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "-i" || a == "--interactive" || a == "-t" || a == "--tty":
		case a == "-c" && i+1 < len(args):
			i++
			cmd = append(cmd, a, args[i])
		case strings.HasPrefix(a, "-"):
		case container == "":
			container = a
		default:
			cmd = append(cmd, a)
		}
	}
	script = strings.Join(cmd, " ")
	unlock := lockKind()
	defer unlock()
	s := loadKind()
	idx := -1
	for i, c := range s.Clusters {
		if container == c.Name+"-control-plane" {
			idx = i
			break
		}
		for _, n := range c.Nodes {
			if n.ID == container || container == c.Name+"-"+n.Role {
				idx = i
				break
			}
		}
		if idx >= 0 {
			break
		}
	}
	if idx < 0 {
		fmt.Fprintf(os.Stderr, "Error: No such container: %s\n", container)
		return 1
	}
	dropIn := "/etc/systemd/system/containerd.service.d/http-proxy.conf"
	if strings.Contains(script, dropIn) && strings.Contains(script, "cat >") {
		body, _ := io.ReadAll(os.Stdin)
		s.Clusters[idx].Proxy = strings.Contains(string(body), "HTTP_PROXY=")
		_ = s.save()
		return 0
	}
	if strings.Contains(script, dropIn) || strings.Contains(script, "k2-proxy-absent") {
		if s.Clusters[idx].Proxy {
			fmt.Print("[Service]\nEnvironment=\"HTTP_PROXY=http://k2-registry-proxy:3128/\"\nEnvironment=\"HTTPS_PROXY=http://k2-registry-proxy:3128/\"\n")
			return 0
		}
		fmt.Println("k2-proxy-absent")
		return 0
	}
	return 0
}
