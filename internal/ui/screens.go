package ui

import (
	"strings"

	"k2/internal/config"
	"k2/internal/kube"

	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

func (m *model) refreshVisibleCluster() []tea.Cmd {
	m.homeStatsForce = true
	m.kindExtrasForce = true
	var cmds []tea.Cmd
	cmds = append(cmds, m.pulseTick()...)
	cmds = append(cmds, m.homeStatsCmds()...)
	if cmd := m.kindExtrasCmds(); cmd != nil {
		cmds = append(cmds, cmd)
	}
	return cmds
}

func clusterStateChanged(msg editDoneMsg) bool {
	if msg.err != nil {
		return false
	}
	what := strings.ToLower(msg.what)
	if strings.Contains(what, "cancelled") || strings.HasPrefix(what, "unchanged") {
		return false
	}
	return true
}

func (m *model) screenTick() []tea.Cmd {
	cmds := m.mlogTick()
	if m.beat%max(1, m.cfg.UI.RefreshEvery) != 0 {
		return cmds
	}
	cmds = append(cmds, m.pulseTick()...)
	if m.kindVisible() {
		cmds = append(cmds, m.kindExtrasCmds())
	}
	if m.rowBusy == nil {
		m.rowBusy = map[string]bool{}
	}
	shown := map[string]bool{}
	for _, id := range m.tabIDs() {
		shown[id] = true
	}
	try := func(id, stage, kc, ctx, ns string, vs viewState, l load, lst list.Model) {
		if !shown[id] || m.rowBusy[id] || l.active() || kc == "" || ctx == "" || lst.FilterState() != list.Unfiltered {
			return
		}
		switch {
		case stage == "xray" && vs.xray != nil:
			m.rowBusy[id] = true
			cmds = append(cmds, xrayCmd(m.k, id, 0, true, kc, ctx, ns, vs.xray.kind, vs.xray.name))
		case stage == "helm":
			m.rowBusy[id] = true
			hns := ns
			if vs.helmAll {
				hns = ""
			}
			cmds = append(cmds, helmCmd(m.k, id, 0, true, vs.helmAll, kc, ctx, hns))
		}
	}
	try(m.logID, m.stage, m.kubeconfig, m.context, m.namespace, m.vs, m.load, m.content)
	for i := range m.panes {
		if i != m.focus {
			p := m.panes[i]
			try(p.logID, p.stage, p.kubeconfig, p.context, p.namespace, p.vs, p.load, p.content)
		}
	}
	return cmds
}

func (m model) screenMsg(msg tea.Msg) (tea.Model, tea.Cmd, bool) {
	if m.rowBusy == nil {
		m.rowBusy = map[string]bool{}
	}
	switch msg := msg.(type) {
	case kcInfoMsg:
		cmd := m.applyKcInfo(msg)
		return m, cmd, true
	case kcTickMsg:
		cmd := m.applyKcTick(msg)
		return m, cmd, true
	case kcLiveMsg:
		m.applyKcLive(msg)
		return m, nil, true
	case xrayMsg:
		cmd := m.applyXray(msg)
		return m, cmd, true
	case helmMsg:
		cmd := m.applyHelm(msg)
		return m, cmd, true
	case helmHistMsg:
		cmd := m.applyHelmHist(msg)
		return m, cmd, true
	case helmSearchMsg:
		next, cmd := m.applyHelmSearch(msg)
		return next, cmd, true
	case helmVersMsg:
		next, cmd := m.applyHelmVers(msg)
		return next, cmd, true
	case helmResolveMsg:
		next, cmd := m.applyHelmResolve(msg)
		return next, cmd, true
	case kindChartVersMsg:
		m.applyKindChartVers(msg)
		return m, nil, true
	case helmTplMsg:
		cmd := m.applyHelmTpl(msg)
		return m, cmd, true
	case helmValuesDoneMsg:
		if m.vs.hop != nil {
			m.reopenHelmForm()
			m.status = "values " + m.vs.hop.values
		}
		return m, nil, true
	case helmReleaseValuesDoneMsg:
		next, cmd := m.applyHelmReleaseValuesEdit(msg)
		return next, cmd, true
	case helmErrPopupMsg:
		next, cmd := m.openLastErr()
		return next, cmd, true
	case kindListMsg:
		cmd := m.applyKindList(msg)
		return m, cmd, true
	case kindLineMsg:
		m.applyKindLine(msg)
		return m, listen(msg.ch), true
	case kindRunMsg:
		cmd := m.applyKindCreated(msg)
		return m, cmd, true
	case kindChartsMsg:
		cmd := m.applyKindCharts(msg)
		return m, cmd, true
	case kindDeleteMsg:
		cmd := m.applyKindDeleted(msg)
		return m, cmd, true
	case kindConfigDoneMsg:
		m.applyKindConfigEdit()
		m.reopenKindForm()
		if m.vs.kop != nil && m.vs.kop.config != "" {
			m.status = "config " + config.HomePath(m.vs.kop.config)
		}
		return m, nil, true
	case kindValuesDoneMsg:
		m.reopenKindForm()
		if m.vs.kop != nil && m.vs.kop.valuesChart != "" {
			m.status = "values " + m.vs.kop.valuesChart
		}
		return m, nil, true
	case kindNodeImagesMsg:
		m.applyKindNodeImages(msg)
		return m, nil, true
	case kindInstalledMsg:
		cmd := m.applyKindInstalled(msg)
		return m, cmd, true
	case kindUsageMsg:
		m.applyKindUsage(msg)
		return m, nil, true
	case kindCatalogMsg:
		m.applyKindCatalog(msg)
		return m, nil, true
	case kindPodsMsg:
		m.applyKindPods(msg)
		return m, nil, true
	case kindLiveLogDoneMsg:
		m.applyKindLiveLog(msg)
		return m, nil, true
	case kindProxyMsg:
		m.applyKindProxy(msg)
		return m, nil, true
	case kindClusterProxyMsg:
		m.applyKindClusterProxy(msg)
		return m, nil, true
	case kindNodesMsg:
		m.applyKindNodes(msg)
		return m, nil, true
	case kindToggleMsg:
		cmd := m.applyKindToggle(msg)
		return m, cmd, true
	case kindProxyDoneMsg:
		cmd := m.applyKindProxyDone(msg)
		return m, cmd, true
	case kindRegMsg:
		cmd := m.applyKindRegistry(msg)
		return m, cmd, true
	case kindWiredMsg:
		cmd := m.applyKindWired(msg)
		return m, cmd, true
	case mlogMsg:
		cmd := m.applyMlog(msg)
		return m, cmd, true
	case pulseMsg:
		cmd := m.applyPulse(msg)
		return m, cmd, true
	case homeStatsMsg:
		m.applyHomeStats(msg)
		return m, nil, true
	case histSampleMsg:
		m.applyHistSample(msg)
		return m, nil, true
	case selectorMsg:
		next, cmd := m.applySelector(msg)
		return next, cmd, true
	}
	return m, nil, false
}

func (m model) screenKey(key string) (tea.Model, tea.Cmd, bool) {
	km := m.cfg.Keys
	table := m.stage == "workpods" || m.stage == "res"
	if next, cmd, ok := m.containerKey(key); ok {
		return next, cmd, true
	}
	if next, cmd, ok := m.sealKey(key); ok {
		return next, cmd, true
	}
	switch {
	case m.stage == "files" && km.KubeconfigRefresh.Has(key):
		next, cmd := m.kcRefreshKey()
		return next, cmd, true
	case m.stage == "files" && km.Delete.Has(key):
		if next, cmd, blocked := m.readOnlyBlock("delete"); blocked {
			return next, cmd, true
		}
		next, cmd := m.askDeleteKubeconfig()
		return next, cmd, true
	case km.Theme.Has(key):
		next, cmd := m.openTheme()
		return next, cmd, true
	case km.Login.Has(key):
		next, cmd := m.openLogin()
		return next, cmd, true
	case km.Favorites.Has(key):
		next, cmd := m.openFavorites()
		return next, cmd, true
	case km.CmdFavorites.Has(key):
		next, cmd := m.openCmdFavorites()
		return next, cmd, true
	case km.AllNamespaces.Has(key) && (table || m.stage == "xray" || m.stage == "mlogs" || m.stage == "pulse"):
		next, cmd := m.toggleAllNS()
		return next, cmd, true
	case m.stage == "pulse":
		return m.pulseKey(key)
	case table && km.Xray.Has(key):
		next, cmd := m.xraySelected()
		return next, cmd, true
	case table && km.MultiLogs.Has(key):
		next, cmd := m.multiLogsSelected()
		return next, cmd, true
	case m.stage == "xray":
		if km.Select.Has(key) {
			if it, ok := m.selectedItem(); ok {
				next, cmd := m.xrayEnter(it)
				return next, cmd, true
			}
			return m, nil, true
		}
		if km.Describe.Has(key) {
			next, cmd := m.describeSelected()
			return next, cmd, true
		}
		return m.xrayKey(key)
	case m.stage == "kind":
		return m.kindKey(key)
	case m.stage == "helm":
		return m.helmKey(key)
	case m.helmValuesView() && (km.HelmValues.Has(key) || km.Edit.Has(key)):
		r, ok := m.selectedRelease()
		if !ok {
			return m, nil, true
		}
		next, cmd := m.editHelmReleaseValues(r)
		return next, cmd, true
	case m.stage == "helmhist":
		return m.histKey(key)
	case m.stage == "htpl":
		if m.cfg.Keys.Select.Has(key) {
			next, cmd := m.askHelmApply()
			return next, cmd, true
		}
	case m.singleLogSlashIsFilter() && km.Search.Has(key):
		next, cmd := m.openSingleLogFilter()
		return next, cmd, true
	case m.viewing() && m.stage != "mlogs" && km.Search.Has(key):
		next, cmd := m.openSearch()
		return next, cmd, true
	case m.stage == "mlogs" && km.LogFilter.Has(key):
		next, cmd := m.openLogFilter()
		return next, cmd, true
	}
	return m, nil, false
}

func (m model) screenBack() (tea.Model, tea.Cmd, bool) {

	if m.vs.jumpFrom == "xray" && m.vs.parent == "" && (m.stage == "workpods" || m.stage == "res" || m.stage == "logs") {
		next, cmd := m.backToXray()
		return next, cmd, true
	}
	if m.stage == "kindlog" {
		return m.backKindLog()
	}
	if m.vs.vback != "" && (m.stage == "yaml" || m.stage == "view" || m.stage == "describe" || m.stage == "hdiff" || m.stage == "htpl") {
		back := m.vs.vback
		m.vs.vback = ""
		if back == "helminstall" && m.vs.hop != nil {
			m.reopenHelmForm()
			m.status = m.helmFormHint(m.vs.hop.act)
			return m, nil, true
		}
		if back == "kind" {
			next, cmd := m.openKind()
			return next, cmd, true
		}
		m.stage = back
		switch back {
		case "rbac":
			if m.vs.rbacHead != "" {
				m.status = "rules " + m.vs.rbacHead
			}
		case "xray":
			m.status = m.xrayHint()
		case "helm":
			m.status = m.helmHint()
		case "helmhist":

			m.vs.vback = ""
			m.showHist("")
			m.status = m.histHint()
		}
		return m, nil, true
	}
	if m.stage == "helmhist" {

		pick := ""
		if h := m.vs.hist; h != nil {
			pick = h.ns + "/" + h.name
			if m.helmNS() != "" {
				pick = h.name
			}
		}
		m.stage = "helm"
		m.content.ResetFilter()
		m.content.SetItems(nil)
		m.showHelm(pick)
		m.status = m.helmHint()
		return m, nil, true
	}
	if m.stage == "mlogs" && m.vs.ml != nil {
		from := m.vs.ml.from
		m.vs.ml = nil
		m.logText = ""
		switch from {
		case "xray":
			m.stage = "xray"
			m.status = m.xrayHint()
			return m, nil, true
		case "workpods", "res":

			m.stage = from
			m.status = or(m.kind, "pods")
			if from == "workpods" {
				m.status = m.podsHint()
			}
			return m, nil, true
		}
		m.stage = "nav"
		m.status = m.context
		return m, nil, true
	}
	switch m.stage {
	case "xray":
		next, cmd := m.leaveXray()
		return next, cmd, true
	case "helm", "pulse", "kind":
		if next, cmd, ok := m.popHist(); ok {
			return next, cmd, true
		}
		m.stage = "nav"
		m.status = m.context
		return m, nil, true
	}
	return m, nil, false
}

func (m *model) helmRefreshNow() {
	secrets, err := m.k.HelmSecrets(m.kubeconfig, m.context, m.helmNS())
	if err != nil {
		m.status = m.errLine(err)
		return
	}
	m.vs.helm = kube.HelmLatest(secrets)
	m.showHelm("")
}
