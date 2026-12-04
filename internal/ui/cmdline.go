package ui

import (
	"sort"
	"strings"

	"k2/internal/kube"

	tea "github.com/charmbracelet/bubbletea"
)

func (m model) updateCmd(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	next, cmd := m.updateCmdKey(msg)
	if nm, ok := next.(model); ok && nm.cmdOn {
		nm.setGhost()
		return nm, cmd
	}
	return next, cmd
}

func (m model) updateCmdKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	km, key := m.cfg.Keys, msg.String()
	switch {
	case km.Cancel.Has(key):
		m.cmdOn = false
		m.cmd.Blur()
		return m, nil
	case km.Submit.Has(key):
		q := strings.TrimSpace(m.cmd.Value())
		m.cmdOn = false
		m.cmd.Blur()
		if q == "" {
			return m, nil
		}
		m.rememberCommand(q)
		return m.runCommand(q)
	case km.CmdSave.Has(key):
		return m.saveTypedCommand()
	case km.Complete.Has(key):
		if cmd, ok := m.completeArg(); ok {
			return m, cmd
		}
		m.completeCmd()
		return m, nil
	case len([]rune(key)) > 1 && (km.ScrollDown.Has(key) || km.ScrollUp.Has(key)) && strings.Contains(m.cmd.Value(), " "):

		step := 1
		if km.ScrollUp.Has(key) {
			step = -1
		}
		cmd := m.cycleArg(step)
		return m, cmd
	default:
		m.cmdCycle = nil
		m.cmdCycleAt = -1
		m.cmdBase = ""
		var cmd tea.Cmd
		m.cmd, cmd = m.cmd.Update(msg)

		fetch := m.liveHint()
		return m, tea.Batch(cmd, fetch)
	}
}

func (m model) runCommand(raw string) (tea.Model, tea.Cmd) {
	raw = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(raw), ":"))
	m.vs.jumpFrom, m.vs.jumpSel, m.vs.vback = "", "", ""

	if next, cmd, ok := m.profileCommand(raw); ok {
		return next, cmd
	}
	if next, cmd, ok := m.runViewCommand(raw); ok {
		return next, cmd
	}
	q := strings.ToLower(strings.TrimSpace(raw))
	if target, ok := m.cfg.Aliases[q]; ok {
		q = target
	} else if target, ok := kube.Builtin[q]; ok {
		q = target
	}
	switch q {

	case "kubeconfig", "kube", "kc", "c":
		return m.openNamed("kube")
	case "context", "ctx":
		return m.openNamed("ctx")
	case "namespace", "namespaces", "ns", "project", "projects", "proj", "o":
		return m.openNamed("proj")
	case "pods", "pod", "po", "r":
		return m.openCommandPods()
	case "forward", "p":

		return m.openCommandList("workpods", "pods")
	case "forwards", "fwd", "fwds", "f", "pf":
		return m.openNamed("fwds")
	case "kustomize", "kust", "kustomization", "k":
		return m.openNamed("kust")
	case "kubectl", "shell", "sh":
		return m.openNamed("sh")
	}
	kind, alts := m.resolveKind(q)
	if kind == "" && (kube.KnownKind(q) || kube.IsBuiltinTarget(q)) {
		if len(m.resources) > 0 {
			m.status = kube.MissingAPI(q, "doesn't have a resource type")
			return m, m.notify(toneWarn, "not installed: "+q)
		}
		kind = q
	}
	if kind == "" && strings.ContainsAny(q, "./") && (len(m.apis) > 0 || len(m.resources) > 0) {
		m.status = kube.MissingAPI(q, "doesn't have a resource type")
		return m, m.notify(toneWarn, "not installed: "+q)
	}
	if kind == "" {
		if msg := m.discoveryProblem(); msg != "" {
			m.status = msg
			return m, m.notify(toneErr, msg)
		}
		m.status = "unknown resource: " + q
		return m, m.notify(toneWarn, m.status)
	}
	if kind == "pods" {
		return m.openCommandPods()
	}
	m.kindAlts = alts
	return m.openCommandList("res", kind)
}

func (m model) resolveKind(q string) (string, []string) {
	if len(m.apis) > 0 {
		if c := kube.Resolve(q, m.apis); len(c) > 0 {
			return c[0], c[1:]
		}
		return "", nil
	}
	if kind := m.canonical(q); kind != "" {
		return kind, nil
	}
	if len(m.resources) == 0 && strings.ContainsAny(q, "./") && !kube.KnownKind(q) {
		if _, ok := kube.Builtin[q]; !ok {
			if c := kube.Resolve(q, nil); len(c) > 0 {
				return c[0], nil
			}
		}
	}
	return "", nil
}

func (m *model) setGhost() {
	val := m.cmd.Value()
	if val == "" || strings.Contains(val, " ") || m.cmdCycleAt >= 0 {
		m.cmd.SetSuggestions(nil)
		return
	}
	tok := strings.ToLower(val)
	var ghost string
	for _, c := range m.cmdCandidates(tok) {
		if len(c) > len(tok) {
			ghost = c
			break
		}
	}
	if ghost == "" {
		m.cmd.SetSuggestions(nil)
		return
	}
	m.cmd.SetSuggestions([]string{val + ghost[len(tok):]})
}

func (m model) runViewCommand(raw string) (tea.Model, tea.Cmd, bool) {
	word, rest, _ := strings.Cut(raw, " ")
	rest = strings.TrimSpace(rest)
	switch strings.ToLower(word) {
	case "xray":
		if rest == "" {

			m.cmdOn = true
			m.cmd.SetValue("xray ")
			m.cmd.Focus()
			m.cmd.CursorEnd()
			m.cmdCycle, m.cmdCycleAt, m.cmdBase = nil, -1, ""
			m.cmdHint = xrayKindList()
			m.status = "xray <kind> [name] · tab completes · or " + m.cfg.Keys.Xray.Short() + " on a table row"
			return m, nil, true
		}
		kind, name, _ := strings.Cut(rest, " ")
		next, cmd := m.openXray(strings.ToLower(kind), strings.TrimSpace(name))
		return next, cmd, true
	case "logs", "mlogs", "stern":
		if rest == "" {
			m.status = "logs <selector or pod regex> [--since=5m] [--tail=N] [-c container] [--all=false]"
			return m, m.notify(toneWarn, "logs needs a selector or regex"), true
		}
		next, cmd := m.runLogsCommand(rest)
		return next, cmd, true
	case "helm", "releases", "charts":
		if op, ok, err := parseHelmCmd(rest); ok {
			next, cmd := m.openHelmInstall(op)
			return next, cmd, true
		} else if err != "" {
			m.status = err
			return m, m.notify(toneWarn, err), true
		}
		switch strings.ToLower(rest) {
		case "all", "-a", "--all-namespaces":
			m.vs.helmAll = true
		case "":
			m.vs.helmAll = false
		}
		next, cmd := m.openHelm()
		return next, cmd, true
	case "pulse":
		next, cmd := m.openPulse()
		return next, cmd, true
	case "fav", "favs", "favorites", "favourites":
		if rest != "" {
			next, cmd := m.favByName(rest)
			return next, cmd, true
		}
		next, cmd := m.openFavorites()
		return next, cmd, true
	case "cmds", "commands":
		next, cmd := m.cmdFavsCommand(rest)
		return next, cmd, true
	case "theme", "themes":
		next, cmd := m.openTheme()
		return next, cmd, true
	case "login", "token":
		next, cmd := m.openLogin()
		return next, cmd, true
	case "fresh":
		next, cmd := m.freshSession()
		return next, cmd, true
	case "term", "terminal":
		next, cmd := m.openTerm()
		return next, cmd, true
	case "kind":
		if op, ok, err := parseKindCmd(rest); ok {
			next, cmd := m.openKindCreate(op)
			return next, cmd, true
		} else if err != "" {
			m.status = err
			return m, m.notify(toneWarn, err), true
		}
		next, cmd := m.openKind()
		return next, cmd, true
	case "q", "quit":
		m.killEditors()
		m.quitting = true
		return m, tea.Quit, true
	case "x":
		if len(m.tabIDs()) <= 1 {
			m.status = "last pane"
			return m, nil, true
		}
		return m.askClosePane(), nil, true
	}
	return m, nil, false
}

func (m *model) completeCmd() {
	if len(m.cmdCycle) > 1 {
		m.cmdCycleAt = (m.cmdCycleAt + 1) % len(m.cmdCycle)
		m.cmd.SetValue(m.cmdCycle[m.cmdCycleAt])
		m.cmd.CursorEnd()
		m.cmdHint = cycleHint(m.cmdCycle, m.cmdCycleAt)
		return
	}
	tok := strings.ToLower(strings.TrimSpace(m.cmd.Value()))
	cands := m.cmdCandidates(tok)
	m.cmdCycle = nil
	m.cmdCycleAt = -1
	if len(cands) == 0 {
		m.cmdHint = "no match"
		return
	}
	if len(cands) == 1 {
		m.cmd.SetValue(cands[0])
		m.cmd.CursorEnd()
		m.cmdHint = cands[0]
		return
	}
	pre := cands[0]
	for _, c := range cands[1:] {
		for !strings.HasPrefix(c, pre) && pre != "" {
			pre = pre[:len(pre)-1]
		}
	}
	if pre != "" && len(pre) >= len(tok) {
		m.cmd.SetValue(pre)
		m.cmd.CursorEnd()
	}
	m.cmdCycle = cands
	m.cmdCycleAt = -1
	shown := cands
	if len(shown) > 8 {
		shown = shown[:8]
	}
	m.cmdHint = strings.Join(shown, "  ")
}

func cycleHint(cands []string, at int) string {
	if at < 0 {
		at = 0
	}
	start := 0
	if at > 7 {
		start = at - 7
	}
	end := start + 8
	if end > len(cands) {
		end = len(cands)
	}
	parts := make([]string, 0, end-start)
	for i := start; i < end; i++ {
		if i == at {
			parts = append(parts, "["+cands[i]+"]")
		} else {
			parts = append(parts, cands[i])
		}
	}
	if end < len(cands) {
		parts = append(parts, "…")
	}
	return strings.Join(parts, "  ")
}

func (m model) cmdCandidates(tok string) []string {
	base := []string{"kubeconfig", "context", "namespace", "pods", "forward", "forwards", "kustomize", "kubectl",
		"xray", "logs", "helm", "pulse", "kind", "fav", "cmds", "theme", "login", "profile", "fresh", "q", "quit", "x"}
	seen := map[string]bool{}
	var out []string
	add := func(s string) {
		if s == "" || seen[s] {
			return
		}
		if tok != "" && !strings.HasPrefix(s, tok) {
			return
		}
		seen[s] = true
		out = append(out, s)
	}
	for _, s := range base {
		add(s)
	}
	for _, s := range m.resources {
		add(s)
	}
	for a := range m.cfg.Aliases {
		add(a)
	}
	for a := range kube.Builtin {
		add(a)
	}
	sort.Strings(out)
	return out
}

func (m model) canonical(q string) string {
	if q == "pods" || q == "pod" || q == "po" {
		return "pods"
	}
	for _, s := range m.resources {
		if s == q {
			return s
		}
	}
	return ""
}

func fetchResources(k kube.Client, kc, ctx string) tea.Cmd {
	return func() tea.Msg {
		apis, err := k.APIList(kc, ctx)
		if err != nil {
			text := err.Error()
			return resListMsg{ctx: ctx, fail: kube.ClassifyFailure(text), text: text}
		}
		return resListMsg{ctx: ctx, names: kube.ResourceNames(apis), apis: apis}
	}
}

func (m *model) rememberCommand(q string) {
	word, _, _ := strings.Cut(strings.ToLower(cleanCommand(q)), " ")
	switch word {
	case "cmds", "commands":
		return
	}
	m.lastCmd = cleanCommand(q)
}

func (m model) cmdView(width int) string {
	c := m.cmd
	c.Width = max(8, width-5)
	c.SetCursor(c.Position())
	return c.View()
}
