package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	defaultHistWindow = 2 * time.Hour
	metricHistFile    = "metrics.json"
	histSampleEvery   = 30 * time.Second
)

func histWindow(d time.Duration) time.Duration {
	if d <= 0 {
		return defaultHistWindow
	}
	return d
}

func (m model) histRetain() time.Duration {
	return histWindow(m.cfg.Pulse.History)
}

func trimPulseHist(hist []pulseSample, at time.Time, window time.Duration) []pulseSample {
	if at.IsZero() {
		at = now()
	}
	cut := at.Add(-histWindow(window))
	for len(hist) > 0 && hist[0].at.Before(cut) {
		hist = hist[1:]
	}
	return hist
}

func metricHistPath(dir string) string {
	return filepath.Join(dir, metricHistFile)
}

type metricHistFileData struct {
	Version int                          `json:"version"`
	Scopes  map[string][]metricHistPoint `json:"scopes,omitempty"`
	Kind    map[string][]metricHistPoint `json:"kind,omitempty"`
}

type metricHistPoint struct {
	At      time.Time      `json:"at"`
	CPUUsed float64        `json:"cpuUsed,omitempty"`
	CPUOf   float64        `json:"cpuOf,omitempty"`
	MemUsed float64        `json:"memUsed,omitempty"`
	MemOf   float64        `json:"memOf,omitempty"`
	OK      bool           `json:"ok,omitempty"`
	Counts  map[string]int `json:"counts,omitempty"`
}

func pulseToPoint(s pulseSample) metricHistPoint {
	return metricHistPoint{
		At:      s.at,
		CPUUsed: s.cpuUsed,
		CPUOf:   s.cpuOf,
		MemUsed: s.memUsed,
		MemOf:   s.memOf,
		OK:      s.ok,
		Counts:  s.counts,
	}
}

func pointToPulse(p metricHistPoint) pulseSample {
	return pulseSample{
		at:      p.At,
		cpuUsed: p.CPUUsed,
		cpuOf:   p.CPUOf,
		memUsed: p.MemUsed,
		memOf:   p.MemOf,
		ok:      p.OK,
		counts:  p.Counts,
	}
}

func packHistMap(in map[string][]pulseSample, at time.Time, window time.Duration) map[string][]metricHistPoint {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string][]metricHistPoint, len(in))
	for k, hist := range in {
		hist = trimPulseHist(hist, at, window)
		if len(hist) == 0 {
			continue
		}
		pts := make([]metricHistPoint, len(hist))
		for i, s := range hist {
			pts[i] = pulseToPoint(s)
		}
		out[k] = pts
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func unpackHistMap(in map[string][]metricHistPoint, at time.Time, window time.Duration) map[string][]pulseSample {
	if len(in) == 0 {
		return map[string][]pulseSample{}
	}
	out := make(map[string][]pulseSample, len(in))
	for k, pts := range in {
		hist := make([]pulseSample, 0, len(pts))
		for _, p := range pts {
			if p.At.IsZero() {
				continue
			}
			hist = append(hist, pointToPulse(p))
		}
		hist = trimPulseHist(sortPulseHist(hist), at, window)
		if len(hist) > 0 {
			out[k] = hist
		}
	}
	return out
}

func loadMetricHist(dir string, window time.Duration) (scopes, kind map[string][]pulseSample, err error) {
	scopes, kind = map[string][]pulseSample{}, map[string][]pulseSample{}
	if dir == "" {
		return scopes, kind, nil
	}
	b, err := os.ReadFile(metricHistPath(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return scopes, kind, nil
		}
		return scopes, kind, err
	}
	var data metricHistFileData
	if err := json.Unmarshal(b, &data); err != nil {
		return scopes, kind, err
	}
	at := now()
	return unpackHistMap(data.Scopes, at, window), unpackHistMap(data.Kind, at, window), nil
}

func saveMetricHist(dir string, scopes, kind map[string][]pulseSample, window time.Duration) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	at := now()
	data := metricHistFileData{
		Version: 1,
		Scopes:  packHistMap(scopes, at, window),
		Kind:    packHistMap(kind, at, window),
	}
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	path := metricHistPath(dir)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func (m *model) loadMetricHist() {
	scopes, kind, err := loadMetricHist(m.cfg.StateDir, m.histRetain())
	if err != nil || (len(scopes) == 0 && len(kind) == 0) {
		return
	}
	if m.pulseLog == nil {
		m.pulseLog = map[string][]pulseSample{}
	}
	for k, hist := range scopes {
		m.pulseLog[k] = sortPulseHist(append(hist, m.pulseLog[k]...))
	}
	if m.kindUsageLog == nil {
		m.kindUsageLog = map[string][]pulseSample{}
	}
	for k, hist := range kind {
		m.kindUsageLog[k] = hist
	}
}

func (m *model) persistMetricHist() {
	_ = saveMetricHist(m.cfg.StateDir, m.pulseLog, m.kindUsageLog, m.histRetain())
}

func (m *model) hydratePulseHist() {
	if m.pulseLog == nil {
		return
	}
	if hist := m.pulseLog[pulseScopeKey(m.kubeconfig, m.context, m.namespace)]; len(hist) > 0 {
		m.pulseHist = hist
	}
}

func (m model) pulseVisible() bool {
	visible := false
	m.visitVisible(func(_, stage, _, _, _ string, _ viewState, _ load) {
		if stage == "pulse" {
			visible = true
		}
	})
	return visible
}

func (m *model) persistMetricHistSoon() {
	if m.histSaveAt.IsZero() || now().Sub(m.histSaveAt) >= 15*time.Second {
		m.histSaveAt = now()
		m.persistMetricHist()
	}
}

type histSampleMsg struct {
	key   string
	at    time.Time
	pulse kube.Pulse
}

func (m *model) focusFreshCmds() []tea.Cmd {
	if !m.needFresh {
		return nil
	}
	m.needFresh = false
	m.hydratePulseHist()
	var cmds []tea.Cmd
	if m.stage == "pulse" && !m.load.active() && (m.rowBusy == nil || !m.rowBusy["pu"+m.logID]) {
		if m.rowBusy == nil {
			m.rowBusy = map[string]bool{}
		}
		m.rowBusy["pu"+m.logID] = true
		cmds = append(cmds, pulseCmd(m.k, m.logID, 0, true, m.kubeconfig, m.context, m.namespace))
	}
	if m.stage == "kind" || m.stage == "kindlog" {
		m.kindExtrasForce = true
		if cmd := m.kindExtrasCmds(); cmd != nil {
			cmds = append(cmds, cmd)
		}
	}
	return cmds
}

func (m *model) histSampleDue() bool {
	if m.histBusy || m.kubeconfig == "" || m.context == "" {
		return false
	}
	key := pulseScopeKey(m.kubeconfig, m.context, m.namespace)
	if hist := m.pulseLog[key]; len(hist) > 0 && now().Sub(hist[len(hist)-1].at) < histSampleEvery {
		if m.histAt.IsZero() {
			m.histAt = now()
		}
		return false
	}
	if m.histAt.IsZero() {
		m.histAt = now()
		if hist := m.pulseLog[key]; len(hist) > 0 {
			return true
		}
		return false
	}
	return now().Sub(m.histAt) >= histSampleEvery
}

func (m *model) histSampleCmds() []tea.Cmd {
	var cmds []tea.Cmd
	if m.histSampleDue() {
		m.histBusy = true
		m.histAt = now()
		kc, ctx, ns := m.kubeconfig, m.context, m.namespace
		k := m.k
		cmds = append(cmds, func() tea.Msg {
			cctx, cancel := context.WithTimeout(context.Background(), kube.InfoTimeout+infoGrace)
			defer cancel()
			ck := kube.New(ctxRunner{Runner: k.Run, ctx: cctx})
			ch := make(chan histSampleMsg, 1)
			go func() {
				ch <- histSampleMsg{key: pulseScopeKey(kc, ctx, ns), at: now(), pulse: fetchHistPulse(ck, kc, ctx, ns)}
			}()
			select {
			case msg := <-ch:
				return msg
			case <-cctx.Done():
				return histSampleMsg{key: pulseScopeKey(kc, ctx, ns), at: now()}
			}
		})
	}
	if m.kindHistAt.IsZero() {
		m.kindHistAt = now()
	} else if !m.kindVisible() && !m.kindUsageBusy && now().Sub(m.kindHistAt) >= histSampleEvery {
		m.kindUsageBusy = true
		m.kindHistAt = now()
		cmds = append(cmds, m.kindUsageCmd())
	}
	return cmds
}

func (m *model) applyHistSample(msg histSampleMsg) {
	m.histBusy = false
	if msg.key == "" {
		return
	}
	if msg.pulse.Pods == 0 && msg.pulse.Nodes == 0 && !msg.pulse.Metrics && len(pulseCounts(msg.pulse)) == 0 {
		return
	}
	m.notePulseSampleAt(msg.key, msg.at, msg.pulse)
	m.persistMetricHist()
}

func fetchHistPulse(k kube.Client, kc, ctx, ns string) kube.Pulse {
	var objs []kube.Object
	for _, kind := range []string{"pods", "deployments", "statefulsets", "daemonsets"} {
		got, err := k.Objects(kc, ctx, kind, ns)
		if err != nil {
			continue
		}
		objs = append(objs, got...)
	}
	if nodes, err := k.Objects(kc, ctx, "nodes", ""); err == nil {
		objs = append(objs, nodes...)
	}
	usage, err := k.TopPods(kc, ctx, ns)
	if err != nil {
		usage = nil
	}
	if len(objs) == 0 && usage == nil {
		return kube.Pulse{}
	}
	return kube.BuildPulse(objs, nil, usage)
}
