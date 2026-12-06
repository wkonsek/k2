package ui

import (
	"time"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

type homeStat struct {
	pods, ready                      int
	nodes, nodeReady                 int
	cpuUsed, memUsed, cpuOf, memOf   float64
	havePods, haveNodes, haveMetrics bool
	at                               time.Time
	loading                          bool
}

type homeStatsMsg struct {
	key, kc, ctx string
	stat         homeStat
	since        time.Time
}

func homeStatKey(kc, ctx, ns string) string { return metricsKey(kc, ctx, ns) }

func (m *model) setHomeStat(key string, st homeStat) {
	next := make(map[string]homeStat, len(m.homeStats)+1)
	for k, v := range m.homeStats {
		next[k] = v
	}
	next[key] = st
	m.homeStats = next
}

func (m model) currentHomeStat() (homeStat, bool) {
	if m.kubeconfig == "" || m.context == "" {
		return homeStat{}, false
	}
	st, ok := m.homeStats[homeStatKey(m.kubeconfig, m.context, m.namespace)]
	return st, ok
}

func (m *model) homeStatsCmds() []tea.Cmd {
	force := m.homeStatsForce
	m.homeStatsForce = false
	var cmds []tea.Cmd
	seen := map[string]bool{}
	try := func(id, stage, kc, ctx, ns string) {
		if stage != "nav" || kc == "" || ctx == "" {
			return
		}
		key := homeStatKey(kc, ctx, ns)
		if seen[key] {
			return
		}
		seen[key] = true
		cur := m.homeStats[key]
		fresh := cur.havePods || cur.haveNodes
		if cur.loading || (!force && fresh && !cur.at.IsZero() && now().Sub(cur.at) < time.Duration(max(5, m.cfg.UI.RefreshEvery))*time.Second) {
			return
		}
		cur.loading = true
		m.setHomeStat(key, cur)
		k := m.k
		cmds = append(cmds, func() tea.Msg {
			ch := make(chan homeStatsMsg, 1)
			go func() {
				st, since := fetchHomeStat(k, kc, ctx, ns)
				ch <- homeStatsMsg{key: key, kc: kc, ctx: ctx, stat: st, since: since}
			}()
			select {
			case msg := <-ch:
				return msg
			case <-time.After(kube.InfoTimeout + infoGrace):
				return homeStatsMsg{key: key, kc: kc, ctx: ctx, stat: homeStat{at: now()}}
			}
		})
	}
	m.visitVisible(func(id, stage, kc, ctx, ns string, _ viewState, _ load) {
		try(id, stage, kc, ctx, ns)
	})
	return cmds
}

func fetchHomeStat(k kube.Client, kc, ctx, ns string) (homeStat, time.Time) {
	st := homeStat{at: now()}
	var since time.Time
	if o, err := k.Object(kc, ctx, "namespace", "", "kube-system"); err == nil && !o.Metadata.CreationTimestamp.IsZero() {
		since = o.Metadata.CreationTimestamp
	}
	var objs []kube.Object
	if pods, err := k.Objects(kc, ctx, "pods", ns); err == nil {
		st.havePods = true
		objs = append(objs, pods...)
	}
	if nodes, err := k.Objects(kc, ctx, "nodes", ""); err == nil {
		st.haveNodes = true
		objs = append(objs, nodes...)
		for _, o := range nodes {
			if v, ok := kube.ParseCPU(o.Str("status", "allocatable", "cpu")); ok {
				st.cpuOf += v
			}
			if v, ok := kube.ParseMem(o.Str("status", "allocatable", "memory")); ok {
				st.memOf += v
			}
		}
	}
	if len(objs) > 0 {
		p := kube.BuildPulse(objs, nil, nil)
		if st.havePods {
			st.pods, st.ready = p.Pods, p.Ready
		}
		if st.haveNodes {
			st.nodes, st.nodeReady = p.Nodes, p.Nodes-p.NodeNotReady
		}
	}
	if usage, err := k.TopNodes(kc, ctx); err == nil && len(usage) > 0 {
		var cpu, mem float64
		ok := false
		for _, u := range usage {
			if v, parsed := kube.ParseCPU(u.CPU); parsed {
				cpu += v
				ok = true
			}
			if v, parsed := kube.ParseMem(u.Mem); parsed {
				mem += v
				ok = true
			}
		}
		if ok {
			st.haveMetrics = true
			st.cpuUsed, st.memUsed = cpu, mem
		}
	}
	return st, since
}

func (m *model) applyHomeStats(msg homeStatsMsg) {
	st := msg.stat
	st.loading = false
	if st.at.IsZero() {
		st.at = now()
	}
	m.setHomeStat(msg.key, st)
	m.noteClusterSince(msg.kc, msg.ctx, msg.since)
	if st.haveMetrics {
		m.noteHomeSample(msg.key, st, st.at)
	}
}

func (m *model) noteHomeSample(key string, st homeStat, at time.Time) {
	if !st.haveMetrics {
		return
	}
	s := pulseSample{at: at, cpuUsed: st.cpuUsed, cpuOf: st.cpuOf, memUsed: st.memUsed, memOf: st.memOf, ok: true}
	if m.homeLog == nil {
		m.homeLog = map[string][]pulseSample{}
	}
	hist := append([]pulseSample{}, m.homeLog[key]...)
	hist = append(hist, s)
	m.homeLog[key] = trimPulseHist(hist, at, m.histRetain())
}
