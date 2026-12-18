package ui

import (
	"maps"

	"k2/internal/kube"
)

func (m *model) refreshGone() bool {
	if m.goneSeen == nil {
		m.goneSeen = map[string]bool{}
	}
	out := map[string]string{}
	check := func(kc, ctx string) {
		if kc == "" || ctx == "" {
			return
		}
		key := infoKey(kc, ctx)
		why := kube.ConfigGone(kc, ctx)
		if why == "" {
			m.goneSeen[key] = true
			return
		}
		if m.goneSeen[key] {
			out[key] = why
		}
	}
	check(m.kubeconfig, m.context)
	for i, p := range m.panes {
		if i != m.focus {
			check(p.kubeconfig, p.context)
		}
	}
	changed := !maps.Equal(m.gone, out)
	m.gone = out
	return changed
}

func (m model) goneReason() string {
	return m.gone[infoKey(m.kubeconfig, m.context)]
}

func (m model) goneHint() string {
	k := m.cfg.Keys.Kubeconfig.Short()
	if k == "" {
		return "pick a kubeconfig"
	}
	return k + " pick a kubeconfig"
}
