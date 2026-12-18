package ui

import (
	"context"
	"strings"
	"time"

	"k2/internal/kube"
	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
)

type ctxRunner struct {
	shell.Runner
	ctx context.Context
}

func (r ctxRunner) Run(req shell.Request) shell.Result {
	if req.Ctx == nil {
		req.Ctx = r.ctx
	}
	return r.Runner.Run(req)
}

type homeStat struct {
	pods, ready                      int
	nodes, nodeReady                 int
	cpuUsed, memUsed, cpuOf, memOf   float64
	havePods, haveNodes, haveMetrics bool
	at                               time.Time
	metricsAt                        time.Time
	tries                            int
	noMetrics                        bool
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
		wait := time.Duration(max(15, m.cfg.UI.RefreshEvery*3)) * time.Second
		if !fresh {
			wait = infoRetry(cur.tries)
		}
		if cur.loading || (!force && !cur.at.IsZero() && now().Sub(cur.at) < wait) {
			return
		}
		cur.loading = true
		m.setHomeStat(key, cur)
		k := m.k
		haveSince := !m.clusterSince[infoKey(kc, ctx)].IsZero()
		skipMetrics := !force && cur.noMetrics && !cur.metricsAt.IsZero() && now().Sub(cur.metricsAt) < time.Minute
		cmds = append(cmds, func() tea.Msg {
			cctx, cancel := context.WithTimeout(context.Background(), kube.InfoTimeout+infoGrace)
			defer cancel()
			ck := kube.New(ctxRunner{Runner: k.Run, ctx: cctx})
			ch := make(chan homeStatsMsg, 1)
			go func() {
				st, since := fetchHomeStat(ck, kc, ctx, ns, haveSince, skipMetrics)
				ch <- homeStatsMsg{key: key, kc: kc, ctx: ctx, stat: st, since: since}
			}()
			select {
			case msg := <-ch:
				return msg
			case <-cctx.Done():
				return homeStatsMsg{key: key, kc: kc, ctx: ctx, stat: homeStat{at: now()}}
			}
		})
	}
	m.visitVisible(func(id, stage, kc, ctx, ns string, _ viewState, _ load) {
		try(id, stage, kc, ctx, ns)
	})
	return cmds
}

func fetchHomeStat(k kube.Client, kc, ctx, ns string, haveSince, skipMetrics bool) (homeStat, time.Time) {
	st := homeStat{at: now()}
	var since time.Time
	if !haveSince {
		if o, err := k.Object(kc, ctx, "namespace", "", "kube-system"); err == nil && !o.Metadata.CreationTimestamp.IsZero() {
			since = o.Metadata.CreationTimestamp
		}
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
	if !skipMetrics {
		st.metricsAt = st.at
		usage, err := k.TopNodes(kc, ctx)
		if err != nil && strings.Contains(strings.ToLower(err.Error()), "metrics api") {
			st.noMetrics = true
		}
		if err == nil && len(usage) > 0 {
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
	}
	return st, since
}

func (m *model) applyHomeStats(msg homeStatsMsg) {
	prev := m.homeStats[msg.key]
	st := msg.stat
	st.loading = false
	if st.at.IsZero() {
		st.at = now()
	}
	if st.havePods || st.haveNodes {
		st.tries = 0
	} else {
		st.tries = prev.tries + 1
	}
	if st.metricsAt.IsZero() && prev.noMetrics {
		st.noMetrics = prev.noMetrics
		st.metricsAt = prev.metricsAt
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
