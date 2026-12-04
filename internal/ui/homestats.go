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
	key  string
	stat homeStat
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
	shown := map[string]bool{}
	for _, id := range m.tabIDs() {
		shown[id] = true
	}
	var cmds []tea.Cmd
	try := func(id, stage, kc, ctx, ns string) {
		if !shown[id] || stage != "nav" || kc == "" || ctx == "" {
			return
		}
		key := homeStatKey(kc, ctx, ns)
		cur := m.homeStats[key]
		fresh := cur.havePods || cur.haveNodes
		if cur.loading || (fresh && !cur.at.IsZero() && now().Sub(cur.at) < time.Duration(max(5, m.cfg.UI.RefreshEvery))*time.Second) {
			return
		}
		cur.loading = true
		m.setHomeStat(key, cur)
		k := m.k
		cmds = append(cmds, func() tea.Msg {
			ch := make(chan homeStatsMsg, 1)
			go func() {
				ch <- homeStatsMsg{key: key, stat: fetchHomeStat(k, kc, ctx, ns)}
			}()
			select {
			case msg := <-ch:
				return msg
			case <-time.After(kube.InfoTimeout + infoGrace):
				return homeStatsMsg{key: key, stat: homeStat{at: now()}}
			}
		})
	}
	try(m.logID, m.stage, m.kubeconfig, m.context, m.namespace)
	for i, p := range m.panes {
		if i != m.focus {
			try(p.logID, p.stage, p.kubeconfig, p.context, p.namespace)
		}
	}
	return cmds
}

func fetchHomeStat(k kube.Client, kc, ctx, ns string) homeStat {
	st := homeStat{at: now()}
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
	return st
}

func (m *model) applyHomeStats(msg homeStatsMsg) {
	st := msg.stat
	st.loading = false
	if st.at.IsZero() {
		st.at = now()
	}
	m.setHomeStat(msg.key, st)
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
