package ui

import (
	"os"
	"os/exec"
	"path/filepath"

	"k2/internal/config"
	"k2/internal/kube"
	"k2/internal/paneterm"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
)

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	m.skipView = false
	filtered, cmd0, handled := m.filterMouseLeak(msg)
	if handled {
		return filtered, cmd0
	}
	m = filtered.(model)
	m, msg, cmdP, skip := m.paceDrag(msg)
	if skip {
		return m, cmdP
	}
	next, cmd := m.update(msg)
	if mm, ok := next.(model); ok {
		mm.syncTheme()
		mm.clearStaleLogLoad()
		if more := mm.syncLogStreams(); len(more) > 0 {
			cmd = tea.Batch(cmd, tea.Batch(more...))
		}
		if more := mm.kcSync(); more != nil {
			cmd = tea.Batch(cmd, more)
		}
		return mm, cmd
	}
	return next, cmd
}

func (m model) update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if next, cmd, ok := m.screenMsg(msg); ok {
		return next, cmd
	}
	switch msg := msg.(type) {
	case tickMsg:
		m.beat++
		dirty := m.anyLoading() || m.stage == "files" || m.kindVisible()
		if m.stage == "fwds" && m.content.FilterState() == list.Unfiltered {
			idx := m.content.Index()
			m.content.SetItems(m.forwardItems())
			m.content.Select(idx)
			dirty = true
		}
		if m.dlg == nil {
			if m.stage == "workpods" || m.stage == "res" {
				if bumpList(&m.content) {
					dirty = true
				}
			}
			for i := range m.panes {
				if i == m.focus {
					continue
				}
				if m.panes[i].stage == "workpods" || m.panes[i].stage == "res" {
					if bumpList(&m.panes[i].content) {
						dirty = true
					}
				}
			}
		}
		if m.beat%2 == 0 {
			if m.refreshGone() {
				dirty = true
			}
		}
		var cmds []tea.Cmd
		cmds = append(cmds, tick(), m.clusterInfoCmd(), m.tokenCmd())
		if m.tokenClock() {
			dirty = true
		}
		cmds = append(cmds, m.watchForwards()...)
		cmds = append(cmds, m.autoRestarts()...)
		cmds = append(cmds, m.metricsCmds()...)
		cmds = append(cmds, m.homeStatsCmds()...)
		cmds = append(cmds, m.focusFreshCmds()...)
		cmds = append(cmds, m.histSampleCmds()...)

		if m.beat%max(1, m.cfg.UI.RefreshEvery) == 0 {
			cmds = append(cmds, m.refreshVisible()...)
		}
		cmds = append(cmds, m.watchDue()...)
		cmds = append(cmds, m.screenTick()...)
		cmds = append(cmds, m.marqueeStart(), m.twinkleStart(), m.shimmerStart())
		if !dirty || m.dragging() {
			m.skipView = true
		}
		return m, tea.Batch(cmds...)
	case spinner.TickMsg:
		cmd := m.spinTick(msg)
		if m.dragging() || !m.anyLoading() {
			m.skipView = true
		}
		return m, cmd
	case marqueeMsg:
		prev := m.ticker
		cmd := m.marqueeStep(msg)
		if m.dragging() || m.ticker == prev || (prev < marqueePause && m.ticker < marqueePause) {
			m.skipView = true
		}
		return m, cmd
	case twinkleMsg:
		cmd := m.twinkleStep(msg)
		if m.dragging() || !m.twinkleOn() {
			m.skipView = true
		}
		return m, cmd
	case shimmerMsg:
		cmd := m.shimmerStep(msg)
		if m.dragging() || !m.shimmerOn() {
			m.skipView = true
		}
		return m, cmd
	case imagesMsg:
		return m.applyImages(msg)
	case tokenMsg:
		m.applyToken(msg)
		return m, nil
	case clusterInfoMsg:
		m.applyClusterInfo(msg)
		return m, nil
	case metricsMsg:
		m.applyMetrics(msg)
		return m, nil
	case openedMsg:
		return m, m.applyOpened(msg)
	case noticeMsg:

		if !m.cfgNote {
			m.status = msg.text
		}
		return m, m.notify(toneOK, msg.text)
	case toastExpiredMsg:
		m.expireToast(msg)
		return m, nil
	case pfRestartMsg:
		return m.applyRestart(msg)
	case pfOwnerMsg:
		return m.applyOwner(msg)
	case pfProbeMsg:
		return m.applyProbe(msg)
	case namesMsg:
		return m.applyNames(msg)
	case resumedMsg:
		m.resuming = false
		m.forwards = msg.forwards
		m.save()
		if m.stage == "fwds" {
			idx := m.content.Index()
			m.content.SetItems(m.forwardItems())
			m.content.Select(idx)
		}
		if msg.note != "" {
			m.status = msg.note
		}
		return m, m.notify(toneNormal, msg.note)
	case resListMsg:
		if msg.ctx == m.context {
			m.setDiscovery(msg)
			m.setGhost()
			if m.cmdOn && m.cmdHint == "kubeconfig  context  namespace  pods  forward  forwards" {
				m.cmdHint = m.cfg.Keys.Complete.Label() + " completes cluster resources"
			}
		}
		return m, nil
	case yamlMsg:
		m.applyYAML(msg)
		return m, nil
	case rbacMsg:
		return m.applyRBAC(msg)
	case jumpOwnerMsg:
		return m.applyJumpOwner(msg)
	case describeMsg:
		m.applyDescribe(msg)
		return m, nil
	case watchMsg:
		m.applyWatch(msg)
		return m, nil
	case sealStepMsg:
		return m.applySealStep(msg)
	case sealFormNSMsg:
		return m.applySealFormNS(msg)
	case sealProbeMsg:
		return m.applySealProbe(msg)
	case sealCertMsg:
		return m.applySealCert(msg)
	case sealMsg:
		return m.applySealMsg(msg)
	case viewMsg:
		m.applyView(msg)
		if msg.what != "" {
			if msg.err != nil {
				return m, m.notify(toneErr, msg.what+" failed")
			}
			return m, m.notify(toneOK, msg.what)
		}
		if msg.err != nil {
			return m, m.notify(toneErr, "decode failed")
		}
		return m, m.notify(toneOK, "secret decoded")
	case nsMsg:
		if m.restored {
			return m, nil
		}
		if msg.ctx != "" && m.context == "" {
			m.context = msg.ctx
		}
		if m.namespace == "" && msg.ns != "" {
			m.namespace = msg.ns
			if m.stage == "nav" && !m.cfgNote {
				m.status = msg.ns
			}
		}
		return m, nil
	case logsMsg:
		m.applyLogs(msg)
		return m, nil
	case scaleOwnerMsg:
		if m.logID != msg.pane || m.stage != "workpods" {
			return m, nil
		}
		if msg.err != nil {
			m.status = msg.err.Error()
			return m, nil
		}
		m.dlg = m.newDialog("scale", "⇅ scale "+msg.kind+"/"+msg.name, msg.kind, msg.ns, msg.name).
			withField(or(msg.replicas, "1"), "replicas", "replicas of "+msg.kind+"/"+msg.name)
		m.status = ""
		return m, nil
	case progressMsg:
		m.withPane(msg.id, func() {
			if m.load.token != msg.token {
				return
			}
			if msg.line != "" {
				m.load.lines = append(m.load.lines, msg.line)
			}
			switch {
			case msg.what != "":
				m.load.what, m.load.done, m.load.total = msg.what, 0, 0
			default:
				m.load.done, m.load.total = msg.done, msg.total
			}
		})
		return m, listen(msg.ch)
	case kOutMsg:
		var cmd tea.Cmd
		if msg.id == "" {
			cmd = m.showOutput(msg)
		} else {
			m.withPane(msg.id, func() { cmd = m.showOutput(msg) })
		}
		return m, cmd
	case secretNSMsg:
		var cmd tea.Cmd
		m.withPane(msg.pane, func() {
			var next tea.Model
			next, cmd = m.applySecretNS(msg)
			m = next.(model)
		})
		return m, cmd
	case secretCheckMsg:
		var cmd tea.Cmd
		m.withPane(msg.pane, func() {
			var next tea.Model
			next, cmd = m.applySecretCheck(msg)
			m = next.(model)
		})
		return m, cmd
	case nsCreatedMsg:
		var cmd tea.Cmd
		apply := func() {
			var next tea.Model
			next, cmd = m.applyNSCreated(msg)
			m = next.(model)
		}
		if msg.pane == "" || !m.withPane(msg.pane, apply) {
			apply()
		}
		return m, cmd
	case kScanMsg:
		if msg.root != m.kroot {
			return m, nil
		}
		return m, m.showKList(msg.root, msg.dirs)
	case rowsMsg:
		m.applyRows(msg)
		return m, nil
	case lessDoneMsg:
		m.vs.logPager = false
		return m, nil
	case logRangeMsg:
		if msg.err != nil {
			m.withPane(msg.pane, func() {
				m.load = load{}
				m.vs.logPager = false
				m.status = m.errLine(msg.err)
			})
			return m, nil
		}
		path, label := msg.path, msg.label
		var next tea.Model = m
		var cmd tea.Cmd
		if !m.withPane(msg.pane, func() {
			m.load = load{}
			next, cmd = m.runEditor("less", "less "+label, label, path,
				func() *exec.Cmd { return lessCommand(path) },
				func(error) tea.Msg { _ = os.Remove(path); return lessDoneMsg{} })
			m = next.(model)
		}) {
			_ = os.Remove(path)
		}
		return next, cmd
	case vimReadyMsg:
		if msg.err != nil {
			m.status = m.errLineGlobal(msg.err)
			return m, nil
		}
		path := msg.path
		var next tea.Model = m
		var cmd tea.Cmd
		if !m.withPane(msg.pane, func() {
			next, cmd = m.openFileEditor("vim", "", filepath.Base(path), path, path,
				func(error) tea.Msg { _ = os.Remove(path); return vimDoneMsg{} })
			m = next.(model)
		}) {
			_ = os.Remove(path)
		}
		return m, cmd
	case editReadyMsg:
		var next tea.Model = m
		var cmd tea.Cmd
		if !m.withPane(msg.pane, func() {
			next, cmd = m.openClusterEdit(msg)
			m = next.(model)
		}) {
			if msg.path != "" {
				_ = os.Remove(msg.path)
			}
			if msg.err != nil {
				m.status = m.errLine(msg.err)
			}
		}
		return next, cmd
	case paneterm.OutputMsg:
		return m, m.editorOutput(msg)
	case paneterm.ExitMsg:
		return m.editorExited(msg)
	case logWakeMsg:
		return m, m.applyStreamWake(msg)
	case vimDoneMsg:
		if m.stage == "logs" {
			m.logStick = true
			m.flushPending()
		}
		return m, nil
	case shellDoneMsg:
		m.status = "shell closed"
		if msg.err != nil {
			m.status = "shell: " + msg.err.Error()
		}
		return m, nil
	case kcountMsg:
		return m.setKustCount(msg), nil
	case clipDoneMsg:
		return m.applyClip(msg)
	case shellUIDMsg:
		return m.applyShellUID(msg), nil
	case shellProbeMsg:
		return m.applyShellProbe(msg)
	case shellKeptEndedMsg:
		m.keep.forget(msg.t)
		return m, nil
	case termPasteMsg:
		return m.applyTermPaste(msg)
	case prefixTimeoutMsg:
		return m.endPrefix(msg), nil
	case repeatTimeoutMsg:
		return m.endRepeat(msg), nil
	case editDoneMsg:

		apply := func() { m.applyEditDone(msg) }
		if msg.pane == "" || !m.withPane(msg.pane, apply) {

			apply()
		}

		if msg.err != nil {
			cmd := m.notify(toneErr, msg.what+" failed")
			return m, cmd
		}
		cmd := m.notify(toneOK, msg.what)
		if clusterStateChanged(msg) {
			cmd = tea.Batch(cmd, tea.Batch(m.refreshVisibleCluster()...))
		}
		return m, cmd
	case fwdMsg:
		return m.applyForward(msg)
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		cmd := m.relayout()
		if m.bootProfile != "" {
			name := m.bootProfile
			m.bootProfile = ""
			next, pcmd := m.loadProfile(name)
			return next, tea.Batch(cmd, pcmd)
		}
		return m, cmd

	case shellDragTickMsg:
		return m.shellDragTick(msg)
	case textDragTickMsg:
		return m.textDragTick(msg)
	case execResumeMsg:
		cmd := m.restoreMouse()
		if msg.next == nil {
			return m, cmd
		}
		next, more := m.Update(msg.next)
		return next, tea.Batch(cmd, more)
	case tea.MouseMsg:
		return m.handleMouse(msg)

	case tea.KeyMsg:
		km := m.cfg.Keys
		key := msg.String()
		if m.copy != nil {
			return m.copyKey(msg)
		}

		if (m.pfOn || m.dialogActive()) && altLeak(msg) && !m.inputEditKey(key) {
			return m, nil
		}

		if m.pfOn {
			return m.updatePopup(msg)
		}

		if m.dialogActive() {
			return m.updateDialog(msg)
		}

		afterPrefix := false
		if m.repeatOn {

			if next, cmd, ok := m.repeatKey(key); ok {
				return next, cmd
			}
			m.repeatOn = false
		}
		if m.prefixOn {
			next, cmd, done := m.afterPrefix(msg)
			if done {
				return next, cmd
			}
			m, afterPrefix = next, true
		} else if m.prefixTakes(key) {
			return m.startPrefix()
		}

		if m.ed != nil && !afterPrefix && m.ed.kind == "shell" && km.ViewBack.Has(key) && m.canDetachShell() {
			return m.detachShell()
		}
		if m.ed != nil && !afterPrefix && m.shellPasteKey(key) {
			if m.ed.scroll > 0 {
				m.noteShellScroll(0)
			}
			m.ed.mark = false
			return m, m.pasteToTerm("clipboard")
		}
		if m.ed != nil && !afterPrefix {
			next, ok := m.editorKey(msg)
			if ok {
				return next, nil
			}
			m = next
		}

		if printable(msg) && m.inputFocused() {
			return m.typeInto(msg)
		}

		if name := km.DirectAction(key); name != "" && !m.inputEditKey(key) {
			if next, cmd, ok := m.paneAction(name); ok {
				return next, cmd
			}
		}
		switch {
		case km.LastError.Has(key) && !m.cmdOn:
			return m.openLastErr()
		case km.Help.Has(key) && !m.cmdOn:
			return m.openHelp()
		case km.ReadOnly.Has(key) && !m.cmdOn && !m.inputFocused() && m.dlg == nil:
			return m.toggleReadOnly()
		case km.Profile.Has(key) && !m.cmdOn && m.dlg == nil:
			return m.askSaveProfile()
		case km.Fullscreen.Has(key):
			if !m.cmdOn {
				m.zoom = !m.zoom
				return m, m.relayout()
			}
		}

		if altLeak(msg) && m.inputFocused() && !m.inputEditKey(key) {
			return m, nil
		}
		if km.Quit.Has(key) {
			m.killEditors()
			m.quitting = true
			return m, tea.Quit
		}
		if km.ViewBack.Has(key) {
			if m.cmdOn {
				m.cmdOn = false
				m.cmd.Blur()
			}
			if m.ed.live() {
				if m.ed.kind == "shell" && m.ed.t != nil {
					m.ed.t.Kill()
				}
				return m, nil
			}
			return m.leaveView(true)
		}
		if m.cmdOn {
			return m.updateCmd(msg)
		}
		if km.Command.Has(key) {
			m.cmdOn = true
			m.cmd.SetValue("")
			m.cmd.Focus()
			m.cmdCycle = nil
			m.cmdCycleAt = -1
			m.cmdHint = "kubeconfig  context  namespace  pods  forward  forwards"
			var cmd tea.Cmd
			if m.kubeconfig != "" && m.context != "" && (m.resContext != m.context || m.resFail != kube.FailNone) {
				cmd = fetchResources(m.k, m.kubeconfig, m.context)
			}
			return m, cmd
		}
		filtering := m.listFiltering()
		if m.stage == "kcmd" {
			return m.updateShell(msg)
		}

		if !filtering && km.Delete.Has(key) && !m.inputEditKey(key) && m.stage == "nav" {
			if m.tabs[m.tab].root.Count() > 1 {
				m.closePane()
				return m, m.relayout()
			}
			if len(m.tabs) > 1 {
				m.closeTab()
				return m, m.relayout()
			}
			m.killEditors()
			m.quitting = true
			return m, tea.Quit
		}
		if !filtering {
			if id := m.jumpTarget(key); id != "" {
				return m.jump(key)
			}
		}

		if m.stage == "fwds" && !filtering && len(m.forwards) > 0 {
			switch {
			case km.PfRestart.Has(key):
				if next, cmd, blocked := m.readOnlyBlock("restart"); blocked {
					return next, cmd
				}
				return m.restartSelected()
			case km.PfAuto.Has(key):
				return m.toggleAuto()
			}
		}
		if !filtering && km.Watch.Has(key) && watchable(m.stage, m.vs) {
			return m.toggleWatch()
		}
		if !filtering {
			if next, cmd, ok := m.screenKey(key); ok {
				return next, cmd
			}
			if next, cmd, ok := m.tableAction(key); ok {
				return next, cmd
			}
			switch {
			case km.Delete.Has(key) && (m.stage == "workpods" || m.stage == "res" || m.stage == "fwds" || m.stage == "projects"):
				if next, cmd, blocked := m.readOnlyBlock("delete"); blocked {
					return next, cmd
				}
				return m.askDelete()
			case km.Sanitize.Has(key) && m.stage == "workpods":
				return m.askSanitize()
			case km.JumpOwner.Has(key) && (m.stage == "workpods" || m.stage == "res"):
				return m.jumpOwner()
			case km.KustomizeDelete.Has(key) && (m.stage == "kdir" || m.stage == "kust"):
				if next, cmd, blocked := m.readOnlyBlock("delete"); blocked {
					return next, cmd
				}
				return m.askKust("delete")
			case km.PortForward.Has(key) && (m.stage == "workpods" || m.stage == "res"):
				if next, cmd, blocked := m.readOnlyBlock("port-forward"); blocked {
					return next, cmd
				}
				return m.openPortForward()
			case km.Describe.Has(key) && (m.stage == "workpods" || m.stage == "res" || m.stage == "projects"):
				return m.describeSelected()
			case km.Decode.Has(key):
				if m.stage == "res" && kube.IsSecretKind(m.kind) && m.content.SelectedItem() != nil {
					it := m.content.SelectedItem().(item)
					ns, name := kube.SplitRef(it.id, it.desc)
					if ns == "" {
						ns = m.namespace
					}
					return m.openSecret(ns, name, false)
				}
				if m.secretCycles() {
					return m.cycleSecret()
				}
			case km.Edit.Has(key):
				if m.stage == "projects" && m.content.SelectedItem() != nil {
					if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
						return next, cmd
					}
					m.status = "opening " + m.editorTool() + "…"
					return m.editSelected()
				}
				if (m.stage == "kust" || m.stage == "kdir") && m.content.SelectedItem() != nil {
					if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
						return next, cmd
					}
					m.status = "opening " + m.editorTool() + "…"
					return m.editKustomization()
				}
				if (m.stage == "workpods" || m.stage == "res") && m.content.SelectedItem() != nil {
					if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
						return next, cmd
					}
					m.status = "opening " + m.editorTool() + "…"
					return m.editSelected()
				}
			}
		}
		switch {
		case km.Vim.Has(key):
			if !filtering && m.viewing() {
				m.status = m.editorTool()
				return m, m.vimView()
			}
		case km.Wrap.Has(key) && m.viewing() && !filtering:
			m.toggleWrap()
			return m, nil
		case km.CopyMode.Has(key) && m.viewing() && !filtering && !m.load.blocks():
			return m.enterCopy()
		case km.LogMark.Has(key) && (m.stage == "logs" || m.stage == "mlogs") && !filtering && !m.load.blocks():
			m.toggleLogMark()
			return m, nil
		case m.stage == "logs" && !filtering && !m.load.blocks() && (km.Log30.Has(key) || km.Log60.Has(key)):
			return m.openLogRange(km.Log60.Has(key))
		case km.ScrollDown.Has(key):
			if m.stage == "nav" && !filtering {
				m.vs.homeAt++
				return m, nil
			}
			if m.viewing() && !filtering {
				m.scroll(1)
				return m, nil
			}
		case km.ScrollUp.Has(key):
			if m.stage == "nav" && !filtering {
				if m.vs.homeAt > 0 {
					m.vs.homeAt--
				}
				return m, nil
			}
			if m.viewing() && !filtering {
				m.scroll(-1)
				return m, nil
			}
		case km.PageDown.Has(key):
			if m.viewing() && !filtering {
				m.scroll(m.textRows() - 1)
				return m, nil
			}
		case km.PageUp.Has(key):
			if m.viewing() && !filtering {
				m.scroll(1 - m.textRows())
				return m, nil
			}
		case km.Top.Has(key):
			if m.viewing() && !filtering {
				m.logStick = false
				m.logAt = 0
				if m.stage == "logs" || m.stage == "mlogs" {
					m.vs.logHold = true
					m.vs.logLine = 0
					m.vs.logSub = 0
				}
				return m, nil
			}
		case km.Bottom.Has(key):
			if m.viewing() && !filtering {
				if m.canFollow() {
					m.logStick = true
					m.clearLogHold()
					m.flushPending()
				} else {
					m.logStick = false
					total := m.visualCount(m.viewerWidth())
					m.logAt = max(0, total-m.textRows())
				}
				return m, nil
			}
		case km.KustomizePath.Has(key) && (m.stage == "kdir" || m.stage == "kust") && !filtering:
			return m.openKPath()
		case km.OpenFolder.Has(key) && (m.stage == "kdir" || m.stage == "kust") && !filtering:
			if next, cmd, blocked := m.readOnlyBlock("edit"); blocked {
				return next, cmd
			}
			return m.openFolder()
		case km.Scan.Has(key):
			if m.stage == "kdir" && !filtering {
				m.status = "scanning…"
				return m, m.scanKustomize()
			}
		case km.Apply.Has(key):
			if ((m.stage == "kust" || m.stage == "kdir") && !filtering) || m.kustDiff() {
				if next, cmd, blocked := m.readOnlyBlock("apply"); blocked {
					return next, cmd
				}
				return m.askKust("apply")
			}
		case km.DeleteAll.Has(key) || km.Diff.Has(key):
			if km.DeleteAll.Has(key) && m.stage == "fwds" && !filtering && len(m.forwards) > 0 {
				if next, cmd, blocked := m.readOnlyBlock("delete"); blocked {
					return next, cmd
				}
				return m.askStopAll()
			}
			if km.Diff.Has(key) && (m.stage == "kust" || m.stage == "kdir") && !filtering {
				target, _, ok := m.selectedTarget()
				if !ok && m.content.SelectedItem() != nil {
					return m.notKust()
				}
				if ok {
					if m.kubeconfig == "" || m.context == "" {
						m.status = "select kubeconfig and context first"
						return m, nil
					}
					m.rememberK()
					m.kfile = target
					m.subject = "diff"
					m.kback = m.stage
					m.logText = ""
					m.logStick = false
					m.logAt = 0
					m.stage = "kout"
					m.status = "diff " + config.HomePath(target)
					return m, tea.Batch(m.startLoad("diffing", false), m.kustomizeCmd("diff", target))
				}
			}
		case km.Mark.Has(key) && !filtering && (m.stage == "workpods" || m.stage == "res"):
			m.toggleMark()
			return m, nil
		case km.Helm.Has(key):
			if filtering {
				break
			}
			if m.cancelLoad() {
				return m, nil
			}
			return m.runCommand("helm")
		case km.Kind.Has(key):
			if filtering {
				break
			}
			if m.cancelLoad() {
				return m, nil
			}
			return m.openKind()
		case km.Term.Has(key):
			if filtering {
				break
			}
			return m.openTerm()
		case km.Home.Has(key):
			if filtering {
				break
			}
			if m.cancelLoad() {
				return m, nil
			}
			return m.goHome()
		case km.Back.Has(key):
			return m.leaveView(false)
		case km.Left.Has(key):
			if filtering {
				break
			}
			if next, cmd, ok := m.screenBack(); ok {
				return next, cmd
			}
			if m.inContainers() {
				return m.backToPods()
			}
			if m.vs.parent != "" && (m.stage == "workpods" || m.stage == "res") {
				return m.backToParent()
			}
			if histable(m.stage) {
				if next, cmd, ok := m.popHist(); ok {
					return next, cmd
				}
			}
			if m.stage != "nav" {
				return m, m.back()
			}
		case km.Yaml.Has(key) && !filtering && !m.load.blocks():
			if m.stage == "rbac" {
				return m.openRBACYAML()
			}
			if m.stage == "res" && kube.IsRBACKind(m.kind) {
				return m.openSelectedRBACYAML()
			}
			if m.stage == "projects" {
				return m.openNamespaceYAML()
			}
		case km.Select.Has(key):
			if filtering {
				break
			}
			if m.stage == "nav" {

				return m.openNamed("pods")
			}
			if m.stage == "fwds" {
				return m, nil
			}
			return m.handleContentEnter()
		}
	}

	var cmd tea.Cmd
	if m.stage == "nav" {

		return m, nil
	}
	if msg, ok := msg.(tea.KeyMsg); ok && m.hasFailFilter() && m.cfg.Keys.Search.Has(msg.String()) {
		m.clearFailFilter(true)
	}
	m.content, cmd = m.content.Update(msg)
	return m, cmd
}
