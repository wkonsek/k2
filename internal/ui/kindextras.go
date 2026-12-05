package ui

import (
	"time"

	"k2/internal/config"
	"k2/internal/kube"
	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
)

type kindUsageMsg struct {
	usage map[string]kube.KindUsage
}

type kindCatalogMsg struct {
	charts map[string][]string
}

const kindExtrasEvery = 15 * time.Second

type kindSnap struct {
	names []string
	nodes map[string]kube.KindNodes
	kc    map[string]string
	sel   int
}

func (m model) shownIDs() map[string]bool {
	out := map[string]bool{}
	for _, id := range m.tabIDs() {
		out[id] = true
	}
	return out
}

func (m model) visitVisible(fn func(id, stage, kc, ctx, ns string, vs viewState, l load)) {
	shown := m.shownIDs()
	if shown[m.logID] {
		fn(m.logID, m.stage, m.kubeconfig, m.context, m.namespace, m.vs, m.load)
	}
	for i, p := range m.panes {
		if i != m.focus && shown[p.logID] {
			fn(p.logID, p.stage, p.kubeconfig, p.context, p.namespace, p.vs, p.load)
		}
	}
}

func (m model) kindVisible() bool {
	visible := false
	m.visitVisible(func(_, stage, _, _, _ string, _ viewState, _ load) {
		if stage == "kind" || stage == "kindlog" {
			visible = true
		}
	})
	return visible
}

func (m model) visibleKindTargets() (names []string, nodes map[string]kube.KindNodes) {
	nodes = map[string]kube.KindNodes{}
	seen := map[string]bool{}
	add := func(vs viewState) {
		for _, name := range vs.kindNames {
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			names = append(names, name)
		}
		for k, v := range vs.kindNodes {
			if _, ok := nodes[k]; !ok {
				nodes[k] = v
			}
		}
	}
	m.visitVisible(func(_, stage string, _ string, _ string, _ string, vs viewState, _ load) {
		if stage == "kind" || stage == "kindlog" {
			add(vs)
		}
	})
	if len(names) == 0 {
		for _, name := range m.kindSnap.names {
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	if len(nodes) == 0 && m.kindSnap.nodes != nil {
		nodes = cloneKindNodes(m.kindSnap.nodes)
	}
	return names, nodes
}

func cloneKindNodes(in map[string]kube.KindNodes) map[string]kube.KindNodes {
	if in == nil {
		return nil
	}
	out := make(map[string]kube.KindNodes, len(in))
	for k, v := range in {
		v.Containers = append([]string{}, v.Containers...)
		out[k] = v
	}
	return out
}

func (m *model) storeKindSnap() {
	m.kindSnap.names = append([]string{}, m.vs.kindNames...)
	m.kindSnap.nodes = cloneKindNodes(m.vs.kindNodes)
	m.kindSnap.sel = m.vs.kindSel
	if m.kindSnap.kc == nil {
		m.kindSnap.kc = map[string]string{}
	}
}

func (m *model) restoreKindSnap() {
	if m.kindSnap.names == nil && m.kindSnap.nodes == nil {
		return
	}
	m.vs.kindNames = append([]string{}, m.kindSnap.names...)
	m.vs.kindNodes = cloneKindNodes(m.kindSnap.nodes)
	if m.kindSnap.sel >= 0 {
		m.vs.kindSel = m.kindSnap.sel
	}
}

func (m model) kindExtrasDue() bool {
	if m.kindExtrasForce {
		return true
	}
	if !m.kindVisible() {
		return false
	}
	if m.kindExtrasAt.IsZero() {
		return true
	}
	return now().Sub(m.kindExtrasAt) >= kindExtrasEvery
}

func (m *model) kindExtrasCmds() tea.Cmd {
	if !m.kindExtrasDue() {
		return nil
	}
	var cmds []tea.Cmd
	if !m.kindUsageBusy {
		m.kindUsageBusy = true
		cmds = append(cmds, m.kindUsageCmd())
	}
	if !m.kindCatalogBusy {
		m.kindCatalogBusy = true
		cmds = append(cmds, m.kindCatalogCmd())
	}
	if !m.kindPodsBusy {
		m.kindPodsBusy = true
		cmds = append(cmds, m.kindPodsCmd())
	}
	if !m.kindProxyUseBusy {
		m.kindProxyUseBusy = true
		cmds = append(cmds, m.kindClusterProxyCmd())
	}
	if nodes := m.kindNodesCmd(); nodes != nil {
		cmds = append(cmds, nodes)
	}
	if proxy := m.kindProxyCmd(); proxy != nil {
		cmds = append(cmds, proxy)
	}
	if len(cmds) == 0 {
		return nil
	}
	m.kindExtrasAt = now()
	m.kindExtrasForce = false
	return tea.Batch(cmds...)
}

func (m model) kindUsageCmd() tea.Cmd {
	docker := m.dockerCLI()
	run := m.run
	_, nodes := m.visibleKindTargets()
	ids := runningKindIDs(nodes)
	return func() tea.Msg {
		if docker == "" || len(ids) == 0 {
			return kindUsageMsg{usage: map[string]kube.KindUsage{}}
		}
		out, err := shell.Combined(run, docker, kube.DockerStatsArgs(ids)...)
		if err != nil {
			return kindUsageMsg{}
		}
		return kindUsageMsg{usage: kube.UsageByCluster(kube.ParseDockerStats(string(out)), nodes)}
	}
}

func runningKindIDs(nodes map[string]kube.KindNodes) []string {
	var ids []string
	seen := map[string]bool{}
	for _, n := range nodes {
		for _, id := range n.Containers {
			if id == "" || seen[id] {
				continue
			}
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids
}

func (m *model) applyKindUsage(msg kindUsageMsg) {
	m.kindUsageBusy = false
	if msg.usage == nil {
		return
	}
	if m.kindUsage == nil {
		m.kindUsage = map[string]kube.KindUsage{}
	}
	at := now()
	for name, u := range msg.usage {
		m.kindUsage[name] = u
		if u.OK {
			m.noteKindUsage(name, u, at)
		}
	}
	for name, n := range m.vs.kindNodes {
		if n.Running == 0 {
			delete(m.kindUsage, name)
			delete(m.kindUsageLog, name)
		}
	}
}

func (m *model) noteKindUsage(name string, u kube.KindUsage, at time.Time) {
	if name == "" || !u.OK {
		return
	}
	if at.IsZero() {
		at = now()
	}
	var memOf float64
	if u.MemPct > 0 && u.MemUsed > 0 {
		memOf = float64(u.MemUsed) * 100 / u.MemPct
	}
	s := pulseSample{at: at, cpuUsed: u.CPU, cpuOf: float64(hostCPUs()), memUsed: float64(u.MemUsed), memOf: memOf, ok: true}
	if m.kindUsageLog == nil {
		m.kindUsageLog = map[string][]pulseSample{}
	}
	hist := append([]pulseSample{}, m.kindUsageLog[name]...)
	hist = append(hist, s)
	m.kindUsageLog[name] = trimPulseHist(hist, at, m.histRetain())
	m.persistMetricHistSoon()
}

type kindCatalogTarget struct {
	name, kubeconfig string
}

func (m model) kindCatalogCmd() tea.Cmd {
	k := m.k
	charts := m.cfg.Charts()
	var targets []kindCatalogTarget
	seen := map[string]bool{}
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		t := m.kindTileFor(name)
		if t.status != "running" || !t.kcOK {
			return
		}
		seen[name] = true
		targets = append(targets, kindCatalogTarget{name: name, kubeconfig: t.kubeconfig})
	}
	names, _ := m.visibleKindTargets()
	for _, name := range names {
		add(name)
	}
	return func() tea.Msg {
		out := map[string][]string{}
		for _, t := range targets {
			secrets, err := k.HelmSecrets(t.kubeconfig, kube.KindContext(t.name), "")
			if err != nil {
				continue
			}
			out[t.name] = installedCatalogNames(charts, secrets)
		}
		return kindCatalogMsg{charts: out}
	}
}

func installedCatalogNames(charts []config.Chart, secrets []kube.Object) []string {
	have := kindReleaseSet(secrets)
	var names []string
	for _, c := range charts {
		if catalogChartOn(have, c) {
			names = append(names, c.Name)
		}
	}
	return names
}

func (m *model) applyKindCatalog(msg kindCatalogMsg) {
	m.kindCatalogBusy = false
	if msg.charts == nil {
		return
	}
	if m.kindCatalog == nil {
		m.kindCatalog = map[string][]string{}
	}
	for name, charts := range msg.charts {
		m.kindCatalog[name] = charts
	}
}

type kindPodsMsg struct {
	pods map[string]kube.KindPods
}

func (m model) kindPodsCmd() tea.Cmd {
	k := m.k
	var targets []kindCatalogTarget
	seen := map[string]bool{}
	add := func(name string) {
		if name == "" || seen[name] {
			return
		}
		t := m.kindTileFor(name)
		if t.status != "running" || !t.kcOK {
			return
		}
		seen[name] = true
		targets = append(targets, kindCatalogTarget{name: name, kubeconfig: t.kubeconfig})
	}
	names, _ := m.visibleKindTargets()
	for _, name := range names {
		add(name)
	}
	return func() tea.Msg {
		out := map[string]kube.KindPods{}
		for _, t := range targets {
			raw, err := shell.Combined(k.Run, "kubectl", kube.KubectlPodCountArgs(t.kubeconfig, kube.KindContext(t.name))...)
			if err != nil {
				continue
			}
			out[t.name] = kube.ParsePodCounts(string(raw))
		}
		return kindPodsMsg{pods: out}
	}
}

func (m *model) applyKindPods(msg kindPodsMsg) {
	m.kindPodsBusy = false
	if msg.pods == nil {
		return
	}
	if m.kindPods == nil {
		m.kindPods = map[string]kube.KindPods{}
	}
	for name, p := range msg.pods {
		m.kindPods[name] = p
	}
	for name := range m.kindPods {
		t := m.kindTileFor(name)
		if t.status != "running" || !t.kcOK {
			delete(m.kindPods, name)
		}
	}
}

type kindClusterProxyMsg struct {
	use map[string]kube.KindProxyUse
}

func (m model) kindClusterProxyCmd() tea.Cmd {
	docker := m.dockerCLI()
	run := m.run
	type target struct{ name, node string }
	var targets []target
	names, _ := m.visibleKindTargets()
	for _, name := range names {
		t := m.kindTileFor(name)
		if t.status != "running" || t.nodes.Running == 0 {
			continue
		}
		node := name + "-control-plane"
		if len(t.nodes.Containers) > 0 {
			node = t.nodes.Containers[0]
		}
		targets = append(targets, target{name: name, node: node})
	}
	return func() tea.Msg {
		out := map[string]kube.KindProxyUse{}
		for _, t := range targets {
			out[t.name] = kube.DetectKindClusterProxy(run, docker, t.node)
		}
		return kindClusterProxyMsg{use: out}
	}
}

func (m *model) applyKindClusterProxy(msg kindClusterProxyMsg) {
	m.kindProxyUseBusy = false
	if msg.use == nil {
		return
	}
	if m.kindProxyUse == nil {
		m.kindProxyUse = map[string]kube.KindProxyUse{}
	}
	for name, use := range msg.use {
		if use == kube.KindProxyUnknown {
			continue
		}
		m.kindProxyUse[name] = use
	}
}
