package ui

import (
	"context"
	"strings"
	"sync"
	"time"

	"k2/internal/config"
	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

const helmRepoTimeout = 5 * time.Second

type helmRepoIndex struct {
	mu         sync.Mutex
	versions   map[string][]string
	latest     map[string]string
	resolved   map[string]string
	updated    map[string]bool
	failed     map[string]bool
	unresolved map[string]bool
}

type helmResolveMsg struct {
	seq                 int
	chart, version, ref string
	versions            []string
	newest              string
	ok                  bool
	unknown             bool
}

type kindChartVersMsg struct {
	seq    int
	newest map[string]string
}

func newHelmRepoIndex() *helmRepoIndex {
	return &helmRepoIndex{
		versions:   map[string][]string{},
		latest:     map[string]string{},
		resolved:   map[string]string{},
		updated:    map[string]bool{},
		failed:     map[string]bool{},
		unresolved: map[string]bool{},
	}
}

func (m *model) repoIndex() *helmRepoIndex {
	if m.helmRepo == nil {
		m.helmRepo = newHelmRepoIndex()
	}
	return m.helmRepo
}

func catalogChartRef(charts []config.Chart, name string) (string, bool) {
	c, ok := config.LookupChart(charts, name)
	if !ok {
		return "", false
	}
	ref := c.HelmChart()
	if kube.IsChartRef(ref) {
		return ref, true
	}
	return "", false
}

func resolveHelmChart(charts []config.Chart, name, version string, hits []kube.HelmChart) (string, bool) {
	name = strings.TrimSpace(name)
	if kube.IsChartRef(name) {
		return name, true
	}
	if ref, ok := catalogChartRef(charts, name); ok {
		return ref, true
	}
	return kube.PickChartRef(hits, name, version)
}

func (idx *helmRepoIndex) cachedVersions(ref string) ([]string, bool) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.failed[ref] {
		return nil, true
	}
	vers, ok := idx.versions[ref]
	return append([]string{}, vers...), ok
}

func (idx *helmRepoIndex) storeVersions(ref string, vers []string, err bool) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if err {
		idx.failed[ref] = true
		return
	}
	idx.versions[ref] = append([]string{}, vers...)
	idx.latest[ref] = kube.NewestChartVersion(vers)
	idx.failed[ref] = false
}

func (idx *helmRepoIndex) cachedResolve(key string) (string, bool, bool) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.unresolved[key] {
		return "", false, true
	}
	ref, ok := idx.resolved[key]
	return ref, ok, ok
}

func (idx *helmRepoIndex) storeResolve(key, ref string, ok bool) {
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if !ok {
		idx.unresolved[key] = true
		return
	}
	idx.resolved[key] = ref
	idx.unresolved[key] = false
}

func (m model) helmRepoCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), helmRepoTimeout)
}

func (m model) updateHelmRepo(ctx context.Context, bin, repo string) {
	repo = strings.TrimSpace(repo)
	if bin == "" || repo == "" || strings.HasPrefix(repo, "oci://") {
		return
	}
	idx := m.repoIndex()
	idx.mu.Lock()
	done := idx.updated[repo]
	idx.mu.Unlock()
	if done {
		return
	}
	_, _ = m.k.HelmOutCtx(ctx, bin, "repo", "update", repo)
	idx.mu.Lock()
	idx.updated[repo] = true
	idx.mu.Unlock()
}

func helmRepoName(ref string) string {
	ref = strings.TrimSpace(ref)
	if !kube.IsChartRef(ref) || strings.HasPrefix(ref, "oci://") || strings.HasPrefix(ref, ".") {
		return ""
	}
	repo, _, ok := strings.Cut(ref, "/")
	if !ok || repo == "" || strings.Contains(repo, ".") && strings.Contains(repo, ":") {
		return ""
	}
	if strings.Contains(repo, ".") || strings.Contains(repo, ":") {
		return ""
	}
	return repo
}

func (m model) queryHelmVersions(ctx context.Context, bin, ref string) ([]string, error) {
	if bin == "" || ref == "" {
		return nil, nil
	}
	idx := m.repoIndex()
	if vers, ok := idx.cachedVersions(ref); ok {
		return vers, nil
	}
	if strings.HasPrefix(ref, "oci://") {
		out, err := m.k.HelmOutCtx(ctx, bin, kube.HelmShowChartArgs(ref, "")...)
		if err != nil {
			idx.storeVersions(ref, nil, true)
			return nil, err
		}
		ver := kube.ParseHelmChartVersion(out)
		var vers []string
		if ver != "" {
			vers = []string{ver}
		}
		idx.storeVersions(ref, vers, ver == "")
		if ver == "" {
			return nil, nil
		}
		return vers, nil
	}
	if repo := helmRepoName(ref); repo != "" {
		m.updateHelmRepo(ctx, bin, repo)
	}
	out, err := m.k.HelmOutCtx(ctx, bin, kube.HelmSearchJSONArgs(ref, true)...)
	if err != nil {
		idx.storeVersions(ref, nil, true)
		return nil, err
	}
	vers := kube.StableChartVersions(kube.ParseHelmSearchJSON(out), ref)
	idx.storeVersions(ref, vers, len(vers) == 0)
	return vers, nil
}

func (m model) searchHelmCharts(ctx context.Context, bin, name string) []kube.HelmChart {
	if bin == "" || name == "" {
		return nil
	}
	out, err := m.k.HelmOutCtx(ctx, bin, kube.HelmSearchJSONArgs(name, true)...)
	if err != nil {
		return nil
	}
	return kube.ParseHelmSearchJSON(out)
}

func (m model) resolveHelmChartRef(name, version string) (string, bool) {
	name = strings.TrimSpace(name)
	if kube.IsChartRef(name) {
		return name, true
	}
	if kube.LooksLikeChartRev(name) {
		base, ver := kube.SplitChartRev(name)
		if base != "" {
			name = base
			if version == "" {
				version = ver
			}
		}
	}
	if ref, ok := catalogChartRef(m.cfg.Charts(), name); ok {
		return ref, true
	}
	key := name + "@" + version
	idx := m.repoIndex()
	if ref, ok, cached := idx.cachedResolve(key); cached {
		return ref, ok
	}
	return "", false
}

func (m model) fetchHelmChartInfo(chart, version string, seq int) tea.Cmd {
	chart = strings.TrimSpace(chart)
	if chart == "" {
		return nil
	}
	bin := m.helmCLI()
	charts := m.cfg.Charts()
	return func() tea.Msg {
		ctx, cancel := m.helmRepoCtx()
		defer cancel()
		name, ver := chart, version
		if kube.LooksLikeChartRev(chart) {
			name, ver = kube.SplitChartRev(chart)
			if version == "" {
				version = ver
			}
		}
		ref, ok := catalogChartRef(charts, name)
		if !ok && kube.IsChartRef(chart) {
			ref, ok = chart, true
		}
		if !ok {
			idx := m.repoIndex()
			key := name + "@" + version
			if cached, found, ready := idx.cachedResolve(key); ready {
				ref, ok = cached, found
			} else {
				hits := m.searchHelmCharts(ctx, bin, name)
				ref, ok = kube.PickChartRef(hits, name, version)
				idx.storeResolve(key, ref, ok)
			}
		}
		msg := helmResolveMsg{seq: seq, chart: chart, version: version, ref: ref, ok: ok}
		if !ok {
			msg.unknown = true
			return msg
		}
		vers, err := m.queryHelmVersions(ctx, bin, ref)
		if err != nil || len(vers) == 0 {
			msg.unknown = true
			return msg
		}
		msg.versions = vers
		msg.newest = kube.NewestChartVersion(vers)
		return msg
	}
}

func (m model) fetchKindChartVersions(seq int, names []string) tea.Cmd {
	bin := m.helmCLI()
	if bin == "" || len(names) == 0 {
		return nil
	}
	charts := m.cfg.Charts()
	return func() tea.Msg {
		ctx, cancel := m.helmRepoCtx()
		defer cancel()
		newest := map[string]string{}
		for _, name := range names {
			c, ok := config.LookupChart(charts, name)
			if !ok {
				continue
			}
			ref := c.HelmChart()
			if !kube.IsChartRef(ref) {
				continue
			}
			vers, err := m.queryHelmVersions(ctx, bin, ref)
			if err != nil || len(vers) == 0 {
				newest[name] = ""
				continue
			}
			newest[name] = kube.NewestChartVersion(vers)
		}
		return kindChartVersMsg{seq: seq, newest: newest}
	}
}

func releaseChartParts(r kube.HelmRelease) (name, version string) {
	if r.ChartName != "" {
		return r.ChartName, r.ChartVersion
	}
	return kube.SplitChartRev(r.Chart)
}

func (m model) helmChartOK(chart string) bool {
	chart = strings.TrimSpace(chart)
	if kube.LooksLikeChartRev(chart) {
		return false
	}
	if kube.IsChartRef(chart) {
		return true
	}
	_, ok := catalogChartRef(m.cfg.Charts(), chart)
	if ok {
		return true
	}
	_, found := config.LookupChart(m.cfg.Charts(), chart)
	return found
}
