package ui

import (
	"strings"

	"k2/internal/config"
	"k2/internal/kube"
)

const kindNsLabel = "  namespace"

func kindChartDefaultNS(c config.Chart) string {
	if steps := c.InstallSteps(); len(steps) > 0 && steps[0].Namespace != "" {
		return steps[0].Namespace
	}
	return "default"
}

func (op kindOp) chartNS(c config.Chart) string {
	if op.namespaces != nil {
		if ns := strings.TrimSpace(op.namespaces[c.Name]); ns != "" {
			return ns
		}
	}
	return kindChartDefaultNS(c)
}

func (op kindOp) chartSteps(c config.Chart) []config.Chart {
	steps := c.InstallSteps()
	def, ns := kindChartDefaultNS(c), op.chartNS(c)
	if ns != def {
		on := true
		for i := range steps {
			if steps[i].Namespace == "" || steps[i].Namespace == def {
				steps[i].Namespace = ns
				steps[i].CreateNamespace = &on
			}
		}
	}
	ver := ""
	if op.chartVer != nil {
		ver = strings.TrimSpace(op.chartVer[c.Name])
	}
	if ver == "" && op.wantsBump(c.Name) && op.newestVer != nil {
		ver = strings.TrimSpace(op.newestVer[c.Name])
	}
	if ver != "" {
		for i := range steps {
			steps[i].Version = ver
		}
	}
	return steps
}

func (m model) kindNsField(op *kindOp, c config.Chart, locked bool) helmField {
	return helmField{key: "n:" + c.Name, label: kindNsLabel, input: helmFieldInput(op.chartNS(c), kindChartDefaultNS(c)), locked: locked}
}

func (op kindOp) isInstalled(name string) bool {
	for _, n := range op.installed {
		if n == name {
			return true
		}
	}
	return false
}

func (m *model) readKindNamespaces(op *kindOp) {
	if m.dlg == nil {
		return
	}
	for _, f := range m.dlg.hfields {
		if !strings.HasPrefix(f.key, "n:") || f.locked {
			continue
		}
		name := strings.TrimPrefix(f.key, "n:")
		c, ok := config.LookupChart(m.cfg.Charts(), name)
		if !ok {
			continue
		}
		if op.namespaces == nil {
			op.namespaces = map[string]string{}
		}
		ns := strings.TrimSpace(f.input.Value())
		if ns == "" || ns == kindChartDefaultNS(c) {
			delete(op.namespaces, name)
			continue
		}
		op.namespaces[name] = ns
	}
}

func (m *model) syncKindNsRows() {
	m.rebuildKindForm("")
}

func (m *model) rebuildKindForm(focus string) {
	d := m.dlg
	if d == nil || m.vs.kop == nil {
		return
	}
	if focus == "" && d.idx >= 0 && d.idx < len(d.hfields) {
		focus = d.hfields[d.idx].key
	}
	editing := d.editing
	m.stashKindForm()
	if d.act == "kindcharts" {
		m.fillKindChartsForm(d, m.vs.kop)
	} else {
		m.fillKindForm(d, m.vs.kop)
	}
	if i := kindFocusField(d.hfields, focus); focus != "" && i < len(d.hfields) {
		if d.idx >= 0 && d.idx < len(d.hfields) {
			helmBlur(&d.hfields[d.idx])
		}
		d.idx = i
		if editing && d.hfields[i].typed() {
			d.editing = true
			helmFocus(&d.hfields[i])
		} else {
			d.editing = false
		}
	}
}

func kindChartsWithNS(names []string, op kindOp, charts []config.Chart) string {
	parts := make([]string, 0, len(names))
	for _, n := range names {
		if c, ok := config.LookupChart(charts, n); ok {
			parts = append(parts, n+" → "+op.chartNS(c))
			continue
		}
		parts = append(parts, n)
	}
	return strings.Join(parts, ", ")
}

func kindInstalledNamespaces(secrets []kube.Object, charts []config.Chart, selected []string) map[string]string {
	at := map[string]string{}
	for _, r := range kube.HelmLatest(secrets) {
		if r.Name != "" {
			at[r.Name] = r.Namespace
		}
	}
	out := map[string]string{}
	for _, name := range selected {
		c, ok := config.LookupChart(charts, name)
		if !ok {
			continue
		}
		for _, s := range c.InstallSteps() {
			if ns := at[s.HelmRelease()]; ns != "" {
				if ns != kindChartDefaultNS(c) {
					out[name] = ns
				}
				break
			}
		}
	}
	return out
}

func kindInstalledReleases(secrets []kube.Object, charts []config.Chart, selected []string) map[string]kindRelease {
	at := map[string]kube.HelmRelease{}
	for _, r := range kube.HelmLatest(secrets) {
		if r.Name != "" {
			at[r.Name] = r
		}
	}
	out := map[string]kindRelease{}
	for _, name := range selected {
		c, ok := config.LookupChart(charts, name)
		if !ok {
			continue
		}
		var rels []string
		pick := c.VersionChart().HelmRelease()
		if pick != "" {
			rels = append(rels, pick)
		}
		for _, s := range c.InstallSteps() {
			rel := s.HelmRelease()
			if rel == "" || rel == pick {
				continue
			}
			rels = append(rels, rel)
		}
		for _, rel := range rels {
			r, ok := at[rel]
			if !ok {
				continue
			}
			ver := r.ChartVersion
			if ver == "" {
				_, ver = kube.SplitChartRev(r.Chart)
			}
			out[name] = kindRelease{name: rel, namespace: r.Namespace, version: ver}
			break
		}
	}
	return out
}
