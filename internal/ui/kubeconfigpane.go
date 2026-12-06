package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"k2/internal/config"
	"k2/internal/kube"
	"k2/internal/shell"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	tea "github.com/charmbracelet/bubbletea"
)

const (
	kcPaneMinW   = 76
	kcListMinW   = 26
	kcListMaxW   = 40
	kcMaxChecks  = 4
	kcLabelWidth = 10
)

var kcDebounce = 250 * time.Millisecond

var kcSlots = make(chan struct{}, kcMaxChecks)

type kcInfoEntry struct {
	stamp string
	info  kube.KubeconfigInfo
	err   error
}

type kcLiveEntry struct {
	stamp   string
	live    kube.Live
	done    bool
	running bool
}

type kcPane struct {
	sel  string
	seq  int
	info map[string]kcInfoEntry
	live map[string]kcLiveEntry
}

type kcInfoMsg struct {
	path  string
	stamp string
	info  kube.KubeconfigInfo
	err   error
}

type kcTickMsg struct {
	seq  int
	path string
}

type kcLiveMsg struct {
	path, ctx, stamp string
	live             kube.Live
}

func kcLiveKey(path, ctx string) string { return path + "\x00" + ctx }

func (m *model) kcState() *kcPane {
	if m.kcp == nil {
		m.kcp = &kcPane{info: map[string]kcInfoEntry{}, live: map[string]kcLiveEntry{}}
	}
	return m.kcp
}

func (m model) kcSelected() string {
	if m.stage != "files" {
		return ""
	}
	if sel := m.content.SelectedItem(); sel != nil {
		if it, ok := sel.(item); ok {
			return it.title
		}
	}
	return ""
}

func (m *model) kcSync() tea.Cmd {
	if m.stage != "files" || !m.cfg.UI.KubeconfigPane {
		if m.kcp != nil {
			m.kcp.sel = ""
		}
		return nil
	}
	path := m.kcSelected()
	if path == "" {
		return nil
	}
	p := m.kcState()
	if p.sel == path {
		return nil
	}
	p.sel = path
	p.seq++
	return kcInspectCmd(path)
}

func kcInspectCmd(path string) tea.Cmd {
	return func() tea.Msg {
		stamp := fileStamp([]string{path})
		info, err := kube.InspectKubeconfig(path)
		return kcInfoMsg{path: path, stamp: stamp, info: info, err: err}
	}
}

func (m *model) applyKcInfo(msg kcInfoMsg) tea.Cmd {
	p := m.kcState()
	p.info[msg.path] = kcInfoEntry{stamp: msg.stamp, info: msg.info, err: msg.err}
	if msg.path != p.sel || m.stage != "files" || !m.cfg.UI.KubeconfigLive {
		return nil
	}
	seq := p.seq
	return tea.Tick(kcDebounce, func(time.Time) tea.Msg { return kcTickMsg{seq: seq, path: msg.path} })
}

func (m *model) applyKcTick(msg kcTickMsg) tea.Cmd {
	p := m.kcState()
	if m.stage != "files" || msg.seq != p.seq || msg.path != p.sel {
		return nil
	}
	return m.kcLiveCmds(msg.path)
}

func (m *model) kcLiveCmds(path string) tea.Cmd {
	p := m.kcState()
	entry, ok := p.info[path]
	if !ok || entry.err != nil {
		return nil
	}
	ttl := time.Duration(m.cfg.UI.KubeconfigTTL) * time.Second
	var cmds []tea.Cmd
	for _, c := range entry.info.Contexts {
		key := kcLiveKey(path, c.Name)
		e := p.live[key]
		if e.running {
			continue
		}
		if e.done && e.stamp == entry.stamp && now().Sub(e.live.At) < ttl {
			continue
		}
		p.live[key] = kcLiveEntry{stamp: entry.stamp, running: true, live: e.live, done: e.done}
		cmds = append(cmds, kcLiveCmd(m.k.Run, path, c.Name, entry.stamp))
	}
	return tea.Batch(cmds...)
}

func kcLiveCmd(run shell.Runner, path, ctx, stamp string) tea.Cmd {
	return func() tea.Msg {
		kcSlots <- struct{}{}
		defer func() { <-kcSlots }()
		return kcLiveMsg{path: path, ctx: ctx, stamp: stamp, live: kube.CheckContext(run, path, ctx)}
	}
}

func (m *model) applyKcLive(msg kcLiveMsg) {
	p := m.kcState()
	p.live[kcLiveKey(msg.path, msg.ctx)] = kcLiveEntry{stamp: msg.stamp, live: msg.live, done: true}
}

func (m *model) kcRecheck(path string) tea.Cmd {
	if path == "" || m.stage != "files" || !m.cfg.UI.KubeconfigPane {
		return nil
	}
	p := m.kcState()
	for key := range p.live {
		if strings.HasPrefix(key, path+"\x00") {
			delete(p.live, key)
		}
	}
	p.sel = path
	p.seq++
	return kcInspectCmd(path)
}

func (m model) kcRefreshKey() (tea.Model, tea.Cmd) {
	path := m.kcSelected()
	if path == "" {
		return m, nil
	}
	cmd := m.kcRecheck(path)
	m.status = "rechecking " + config.HomePath(path)
	return m, cmd
}

func defaultKubeconfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".kube", "config")
}

func sameKubePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	a, b = filepath.Clean(a), filepath.Clean(b)
	if a == b {
		return true
	}
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 == nil && err2 == nil {
		return ra == rb
	}
	return false
}

func (m model) kubeconfigInUse(path string) bool {
	if sameKubePath(m.kubeconfig, path) {
		return true
	}
	for i, p := range m.panes {
		if i == m.focus {
			continue
		}
		if sameKubePath(p.kubeconfig, path) {
			return true
		}
	}
	return false
}

func kubeconfigDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".kube")
}

func kubeconfigListedFile(path string) bool {
	if path == "" {
		return false
	}
	dir := kubeconfigDir()
	if dir == "" || filepath.Dir(filepath.Clean(path)) != filepath.Clean(dir) {
		return false
	}
	st, err := os.Lstat(path)
	return err == nil && st.Mode().IsRegular()
}

func (m model) denyDeleteKubeconfig(path string) string {
	if path == "" || !kubeconfigListedFile(path) {
		return "won't delete this file"
	}
	if sameKubePath(path, defaultKubeconfigPath()) {
		return "won't delete ~/.kube/config"
	}
	if m.kubeconfigInUse(path) {
		return "kubeconfig is used by an open pane"
	}
	return ""
}

func (m model) kcContextNames(path string) []string {
	var ctxs []kube.KubeconfigContext
	if m.kcp != nil {
		if e, ok := m.kcp.info[path]; ok && e.err == nil {
			ctxs = e.info.Contexts
		}
	}
	if ctxs == nil {
		info, err := kube.InspectKubeconfig(path)
		if err != nil {
			return nil
		}
		ctxs = info.Contexts
	}
	var names []string
	for _, c := range kcOrder(ctxs) {
		names = append(names, c.Name)
	}
	return names
}

func (m model) askDeleteKubeconfig() (tea.Model, tea.Cmd) {
	path := m.kcSelected()
	if path == "" {
		return m, nil
	}
	if msg := m.denyDeleteKubeconfig(path); msg != "" {
		m.status = msg
		return m, m.notify(toneWarn, msg)
	}
	details := []string{config.HomePath(path)}
	if names := m.kcContextNames(path); len(names) > 0 {
		label := "context"
		if len(names) != 1 {
			label = "contexts"
		}
		details = append(details, label+" "+strings.Join(names, ", "))
	}
	return m.ask(askSpec{
		title:    "✗ delete kubeconfig",
		question: "delete " + config.HomePath(path) + "?",
		details:  details,
		danger:   true,
		name:     filepath.Base(path),
		onYes:    func(m model) (tea.Model, tea.Cmd) { return m.confirmDeleteKubeconfig(path) },
	}), nil
}

func (m model) confirmDeleteKubeconfig(path string) (tea.Model, tea.Cmd) {
	if msg := m.denyDeleteKubeconfig(path); msg != "" {
		m.status = msg
		return m, m.notify(toneWarn, msg)
	}
	if err := os.Remove(path); err != nil {
		m.status = m.errLineGlobal(err)
		return m, m.notify(toneErr, "delete failed")
	}
	if m.kcp != nil {
		delete(m.kcp.info, path)
		for key := range m.kcp.live {
			if strings.HasPrefix(key, path+"\x00") {
				delete(m.kcp.live, key)
			}
		}
		if m.kcp.sel == path {
			m.kcp.sel = ""
		}
	}
	idx := m.content.Index()
	var cmd tea.Cmd
	if files, err := getKubeFiles(); err == nil {
		cmd = m.content.SetItems(files)
		if idx >= len(files) {
			idx = len(files) - 1
		}
		if idx < 0 {
			idx = 0
		}
		m.content.Select(idx)
	} else {
		cmd = m.content.SetItems(nil)
	}
	m.status = "removed " + config.HomePath(path)
	return m, tea.Batch(cmd, m.kcSync(), m.notify(toneOK, m.status))
}

func (m model) kcLoginContext(path string) string {
	if m.kcp != nil {
		if e, ok := m.kcp.info[path]; ok && e.err == nil {
			return e.info.Current
		}
	}
	info, _ := kube.InspectKubeconfig(path)
	return info.Current
}

func (m model) kubeconfigBody(w int) string {
	if !m.cfg.UI.KubeconfigPane || w < kcPaneMinW {
		m.content.SetShowTitle(false)
		m.content.SetDelegate(kcDelegate{inner: contentDelegate(w), width: w})
		fitListPager(&m.content)
		return padBlock(m.content.View(), w, max(m.boxH, 1))
	}
	listW := min(kcListMaxW, max(kcListMinW, w/3))
	cardW := w - listW - 1
	h := m.content.Height()
	if m.boxH > 0 {
		h = m.boxH
	}
	lst := m.content
	lst.SetShowTitle(false)
	lst.SetSize(listW, h)
	lst.SetDelegate(kcDelegate{inner: contentDelegate(listW), width: listW})
	fitListPager(&lst)
	left := lipgloss.NewStyle().Width(listW).MaxWidth(listW).Render(lst.View())
	card := m.kcCard(m.kcSelected(), cardW, h)
	return lipgloss.JoinHorizontal(lipgloss.Top, left, " ", card)
}

func (m model) kcCard(path string, width, height int) string {
	inner := max(10, width-lipgloss.Width(kindEdge)-2*kindCardPad)
	rows := max(1, height-2)
	lines := m.kcCardLines(path, inner, rows)
	if len(lines) > rows {
		lines = lines[:rows]
	}
	for len(lines) < rows {
		lines = append(lines, "")
	}
	for i := range lines {
		lines[i] = clipLine(lines[i], inner)
	}
	return kindPaintCard(lines, width, m.kcCardTone(path), false, false)
}

func (m model) kcCardTone(path string) tone {
	p := m.kcp
	if path == "" || p == nil {
		return toneWarn
	}
	entry, have := p.info[path]
	if !have || entry.err != nil {
		return toneWarn
	}
	if !m.cfg.UI.KubeconfigLive {
		return toneWarn
	}
	var ctx *kube.KubeconfigContext
	for i := range entry.info.Contexts {
		c := &entry.info.Contexts[i]
		if c.Current {
			ctx = c
			break
		}
	}
	if ctx == nil && len(entry.info.Contexts) > 0 {
		ctx = &entry.info.Contexts[0]
	}
	if ctx == nil {
		return toneWarn
	}
	e, ok := p.live[kcLiveKey(path, ctx.Name)]
	if !ok || !e.done || e.stamp != entry.stamp {
		return toneWarn
	}
	if e.live.Reach.OK {
		return toneOK
	}
	return toneErr
}

func (m model) kcCardLines(path string, inner, rows int) []string {
	if path == "" {
		return []string{dimStyle.Render("no kubeconfig selected")}
	}
	p := m.kcp
	var entry kcInfoEntry
	have := false
	if p != nil {
		entry, have = p.info[path]
	}
	head := titleStyle.Render(clipLine(config.HomePath(path), inner))
	if !have {
		return []string{head, dimStyle.Render(kcSpin(m) + " reading…")}
	}
	if entry.err != nil {
		return []string{head, errStyle.Render(clipLine("cannot read: "+kcShortErr(entry.err), inner))}
	}
	ctxs := kcOrder(entry.info.Contexts)
	if len(ctxs) == 0 {
		return []string{head, dimStyle.Render("no contexts")}
	}
	sub := fmt.Sprintf("%d context", len(ctxs))
	if len(ctxs) != 1 {
		sub += "s"
	}
	lines := []string{head, dimStyle.Render(clipLine(sub, inner)), ""}
	footer := m.kcFooter(path, entry, inner)
	avail := rows - len(lines) - 2
	shown := 0
	for i, c := range ctxs {
		block := m.kcContextLines(path, entry, c, inner)
		need := len(block)
		if i > 0 {
			need++
		}
		left := len(ctxs) - i - 1
		reserve := 0
		if left > 0 {
			reserve = 1
		}
		if shown > 0 && need+reserve > avail {
			break
		}
		if i > 0 {
			lines = append(lines, "")
			avail--
		}
		lines = append(lines, block...)
		avail -= len(block)
		shown++
	}
	if more := len(ctxs) - shown; more > 0 {
		lines = append(lines, dimStyle.Render(fmt.Sprintf("+%d more", more)))
	}
	if len(lines) > rows-2 {
		lines = lines[:rows-2]
	}
	return append(lines, "", footer)
}

func kcOrder(in []kube.KubeconfigContext) []kube.KubeconfigContext {
	out := make([]kube.KubeconfigContext, 0, len(in))
	for _, c := range in {
		if c.Current {
			out = append(out, c)
		}
	}
	for _, c := range in {
		if !c.Current {
			out = append(out, c)
		}
	}
	return out
}

func (m model) kcFooter(path string, entry kcInfoEntry, inner int) string {
	k := m.cfg.Keys
	var parts []string
	chip := headerKeyChip()
	if s := k.Login.Short(); s != "" {
		parts = append(parts, chip.Render(" "+s+" ")+" "+dimStyle.Render("login"))
	}
	if m.cfg.UI.KubeconfigLive {
		if s := k.KubeconfigRefresh.Short(); s != "" {
			parts = append(parts, chip.Render(" "+s+" ")+" "+dimStyle.Render("recheck"))
		}
	}
	if s := k.Delete.Short(); s != "" {
		parts = append(parts, chip.Render(" "+s+" ")+" "+dimStyle.Render("delete"))
	}
	if m.cfg.UI.KubeconfigLive {
		var at time.Time
		for _, c := range entry.info.Contexts {
			if e, ok := m.kcp.live[kcLiveKey(path, c.Name)]; ok && e.done && e.live.At.After(at) {
				at = e.live.At
			}
		}
		if !at.IsZero() {
			parts = append(parts, dimStyle.Render("checked "+tokenLeft(max(0, now().Sub(at)))+" ago"))
		}
	}
	return clipLine(strings.Join(parts, dimStyle.Render("  ·  ")), inner)
}

func kcSpin(m model) string {
	if m.cfg.UI.Animations {
		return kindSpinGlyph(m.beat)
	}
	return "…"
}

func kcShortErr(err error) string {
	s := strings.TrimSpace(err.Error())
	if i := strings.Index(s, "\n"); i >= 0 {
		s = s[:i]
	}
	return s
}

func kcRow(label, value string, inner int) string {
	return clipLine(dimStyle.Render(padRight(label, kcLabelWidth))+value, inner)
}

func (m model) kcContextLines(path string, entry kcInfoEntry, c kube.KubeconfigContext, inner int) []string {
	name := titleStyle.Render(c.Name)
	if c.Current {
		name = okStyle.Render("• ") + name + " " + dimStyle.Render("current")
	}
	valueW := max(4, inner-kcLabelWidth)
	server := dimStyle.Render("—")
	if c.Server != "" {
		server = itemStyle.Render(kcTruncMid(c.Server, valueW))
	}
	ns := c.Namespace
	if ns == "" {
		ns = "default"
	}
	plain := func(v string) string {
		if v == "" {
			return dimStyle.Render("—")
		}
		return itemStyle.Render(kcTruncMid(v, valueW))
	}
	var live *kcLiveEntry
	if m.kcp != nil {
		if e, ok := m.kcp.live[kcLiveKey(path, c.Name)]; ok && e.stamp == entry.stamp {
			live = &e
		}
	}
	authText, authSt := kcAuthChip(c.Auth)
	validText, validSt := kcValidChip(c.Auth)
	apiText, apiSt := m.kcReachChip(live)
	accText, accSt := m.kcAccessChip(live)
	lines := []string{
		clipLine(name, inner),
		kcRow("server", server, inner),
		kcRow("cluster", plain(c.Cluster), inner),
		kcRow("namespace", itemStyle.Render(kcTruncMid(ns, valueW)), inner),
		kcRow("user", plain(c.User), inner),
		kcRow("auth", kcChip("", authText, authSt), inner),
		kcRow("valid", kcChip("", validText, validSt), inner),
		kcRow("api", kcChip("", apiText, apiSt), inner),
		kcRow("access", kcChip("", accText, accSt), inner),
	}
	return lines
}

func kcChip(label, text string, st lipgloss.Style) string {
	if text == "" {
		return ""
	}
	chip := lipgloss.NewStyle().Foreground(th.Bg).Background(st.GetForeground()).Bold(true).Render(" " + text + " ")
	if label == "" {
		return chip
	}
	return dimStyle.Render(label+" ") + chip
}

func (m model) kcStatusChips(c kube.KubeconfigContext, live *kcLiveEntry) string {
	authText, authSt := kcAuthChip(c.Auth)
	validText, validSt := kcValidChip(c.Auth)
	apiText, apiSt := m.kcReachChip(live)
	accText, accSt := m.kcAccessChip(live)
	parts := []string{
		kcChip("api", apiText, apiSt),
		kcChip("auth", authText, authSt),
		kcChip("valid", validText, validSt),
		kcChip("access", accText, accSt),
	}
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "  ")
}

func kcTruncMid(s string, w int) string {
	if ansi.StringWidth(s) <= w || w < 8 {
		return clipLine(s, w)
	}
	head := (w - 1) * 2 / 3
	tail := w - 1 - head
	r := []rune(s)
	return string(r[:head]) + "…" + string(r[len(r)-tail:])
}

func kcAuthText(a kube.AuthInfo) string {
	var kind string
	switch a.Kind {
	case kube.AuthToken:
		kind = "bearer token"
		if a.OpenShift {
			kind = "bearer token (OpenShift oc login)"
		}
	case kube.AuthCert:
		kind = "client cert"
	case kube.AuthExec:
		kind = "exec plugin"
		if a.Command != "" && a.Command != "." {
			kind += " · " + a.Command
		}
	case kube.AuthProvider:
		kind = "auth-provider"
		if a.Provider != "" {
			kind += " · " + a.Provider
		}
	case kube.AuthBasic:
		kind = "basic auth"
	default:
		kind = "none"
	}
	out := itemStyle.Render(kind)
	switch {
	case a.Kind == kube.AuthNone && a.Note != "":
		out += dimStyle.Render(" · ") + errStyle.Render(a.Note)
	case a.Kind == kube.AuthNone:
	case a.Present:
		what := map[kube.AuthKind]string{kube.AuthToken: "token", kube.AuthCert: "cert", kube.AuthBasic: "password", kube.AuthProvider: "token", kube.AuthExec: "command"}[a.Kind]
		out += dimStyle.Render(" · ") + okStyle.Render(what+" present")
	default:
		what := map[kube.AuthKind]string{kube.AuthToken: "token", kube.AuthCert: "cert", kube.AuthBasic: "password", kube.AuthProvider: "token", kube.AuthExec: "command"}[a.Kind]
		out += dimStyle.Render(" · ") + errStyle.Render(what+" missing")
	}
	if a.Note != "" && a.Kind != kube.AuthNone {
		out += dimStyle.Render(" · ") + warnStyle.Render(a.Note)
	}
	return out
}

func kcValidText(a kube.AuthInfo) string {
	switch a.Valid.State {
	case kube.ValidOK:
		left := a.Valid.At.Sub(now())
		st := okStyle
		if left < 24*time.Hour {
			st = warnStyle
		}
		return st.Render("valid until "+a.Valid.At.Local().Format("2006-01-02 15:04")) + dimStyle.Render(" (in "+tokenLeft(left)+")")
	case kube.ValidExpired:
		ago := now().Sub(a.Valid.At)
		return errStyle.Render("expired "+a.Valid.At.Local().Format("2006-01-02 15:04")) + dimStyle.Render(" ("+tokenLeft(ago)+" ago)")
	}
	return dimStyle.Render("unknown")
}

func (m model) kcReachText(e *kcLiveEntry) string {
	switch {
	case !m.cfg.UI.KubeconfigLive:
		return dimStyle.Render("○ live checks off")
	case e == nil || !e.done:
		return dimStyle.Render(kcSpin(m) + " checking…")
	case e.live.Reach.OK:
		out := okStyle.Render("● reachable")
		if c := e.live.Reach.Code; c != 0 && c != 200 {
			out += dimStyle.Render(fmt.Sprintf(" · http %d", c))
		}
		return out
	}
	out := errStyle.Render("● unreachable")
	if r := e.live.Reach.Reason; r != "" {
		out += dimStyle.Render(" · " + r)
	}
	return out
}

func (m model) kcAccessText(e *kcLiveEntry) string {
	switch {
	case !m.cfg.UI.KubeconfigLive:
		return dimStyle.Render("○ live checks off")
	case e == nil || !e.done:
		return dimStyle.Render(kcSpin(m) + " checking…")
	}
	a := e.live.Access
	switch a.State {
	case kube.AccessOK:
		out := okStyle.Render("● auth ok")
		if a.User != "" {
			out += dimStyle.Render(" · ") + itemStyle.Render(a.User)
		}
		return out
	case kube.AccessUnauthorized:
		out := errStyle.Render("● 401 unauthorized / expired")
		if a.Reason != "" {
			out += dimStyle.Render(" · " + a.Reason)
		}
		return out
	case kube.AccessForbidden:
		out := warnStyle.Render("● 403 forbidden")
		if a.Reason != "" {
			out += dimStyle.Render(" · " + a.Reason)
		}
		return out
	case kube.AccessExecFailed:
		out := errStyle.Render("● exec failed")
		if a.Reason != "" {
			out += dimStyle.Render(" · " + a.Reason)
		}
		return out
	}
	out := dimStyle.Render("○ unknown")
	if a.Reason != "" {
		out += dimStyle.Render(" · " + a.Reason)
	}
	return out
}

func kcAuthChip(a kube.AuthInfo) (string, lipgloss.Style) {
	var kind string
	switch a.Kind {
	case kube.AuthToken:
		kind = "bearer token"
		if a.OpenShift {
			kind = "bearer token (OpenShift oc login)"
		}
	case kube.AuthCert:
		kind = "client cert"
	case kube.AuthExec:
		kind = "exec plugin"
		if a.Command != "" && a.Command != "." {
			kind += " · " + a.Command
		}
	case kube.AuthProvider:
		kind = "auth-provider"
		if a.Provider != "" {
			kind += " · " + a.Provider
		}
	case kube.AuthBasic:
		kind = "basic auth"
	default:
		kind = "none"
	}
	switch {
	case a.Kind == kube.AuthNone && a.Note != "":
		return kind + " · " + a.Note, errStyle
	case a.Kind == kube.AuthNone:
		return kind, dimStyle
	case a.Present:
		what := map[kube.AuthKind]string{kube.AuthToken: "token", kube.AuthCert: "cert", kube.AuthBasic: "password", kube.AuthProvider: "token", kube.AuthExec: "command"}[a.Kind]
		text := kind + " · " + what + " present"
		if a.Note != "" {
			return text + " · " + a.Note, warnStyle
		}
		return text, okStyle
	default:
		what := map[kube.AuthKind]string{kube.AuthToken: "token", kube.AuthCert: "cert", kube.AuthBasic: "password", kube.AuthProvider: "token", kube.AuthExec: "command"}[a.Kind]
		return kind + " · " + what + " missing", errStyle
	}
}

func kcValidChip(a kube.AuthInfo) (string, lipgloss.Style) {
	switch a.Valid.State {
	case kube.ValidOK:
		left := a.Valid.At.Sub(now())
		st := okStyle
		if left < 24*time.Hour {
			st = warnStyle
		}
		return "valid until " + a.Valid.At.Local().Format("2006-01-02 15:04") + " (in " + tokenLeft(left) + ")", st
	case kube.ValidExpired:
		ago := now().Sub(a.Valid.At)
		return "expired " + a.Valid.At.Local().Format("2006-01-02 15:04") + " (" + tokenLeft(ago) + " ago)", errStyle
	}
	return "unknown", dimStyle
}

func (m model) kcReachChip(e *kcLiveEntry) (string, lipgloss.Style) {
	switch {
	case !m.cfg.UI.KubeconfigLive:
		return "live checks off", dimStyle
	case e == nil || !e.done:
		return kcSpin(m) + " checking…", dimStyle
	case e.live.Reach.OK:
		text := "reachable"
		if c := e.live.Reach.Code; c != 0 && c != 200 {
			text += fmt.Sprintf(" · http %d", c)
		}
		return text, okStyle
	}
	text := "unreachable"
	if r := e.live.Reach.Reason; r != "" {
		text += " · " + r
	}
	return text, errStyle
}

func (m model) kcAccessChip(e *kcLiveEntry) (string, lipgloss.Style) {
	switch {
	case !m.cfg.UI.KubeconfigLive:
		return "live checks off", dimStyle
	case e == nil || !e.done:
		return kcSpin(m) + " checking…", dimStyle
	}
	a := e.live.Access
	switch a.State {
	case kube.AccessOK:
		text := "auth ok"
		if a.User != "" {
			text += " · " + a.User
		}
		return text, okStyle
	case kube.AccessUnauthorized:
		text := "401 unauthorized / expired"
		if a.Reason != "" {
			text += " · " + a.Reason
		}
		return text, errStyle
	case kube.AccessForbidden:
		text := "403 forbidden"
		if a.Reason != "" {
			text += " · " + a.Reason
		}
		return text, warnStyle
	case kube.AccessExecFailed:
		text := "exec failed"
		if a.Reason != "" {
			text += " · " + a.Reason
		}
		return text, errStyle
	}
	text := "unknown"
	if a.Reason != "" {
		text += " · " + a.Reason
	}
	return text, dimStyle
}

type kcDelegate struct {
	inner list.DefaultDelegate
	width int
}

func (d kcDelegate) Height() int                               { return d.inner.Height() }
func (d kcDelegate) Spacing() int                              { return d.inner.Spacing() }
func (d kcDelegate) Update(msg tea.Msg, l *list.Model) tea.Cmd { return d.inner.Update(msg, l) }

func (d kcDelegate) Render(w io.Writer, l list.Model, index int, it list.Item) {
	title := ""
	if v, ok := it.(item); ok {
		title = kcTail(config.HomePath(v.title), max(8, d.width-4))
	} else if v, ok := it.(fmt.Stringer); ok {
		title = v.String()
	}
	renderSelectRow(w, d.width, index == l.Index(), title)
}

type selectRowDelegate struct{ width int }

func (d selectRowDelegate) Height() int                         { return 1 }
func (d selectRowDelegate) Spacing() int                        { return 0 }
func (d selectRowDelegate) Update(tea.Msg, *list.Model) tea.Cmd { return nil }
func (d selectRowDelegate) Render(w io.Writer, l list.Model, index int, it list.Item) {
	title := ""
	if v, ok := it.(item); ok {
		title = v.title
	}
	renderSelectRow(w, d.width, index == l.Index(), title)
}

func renderSelectRow(w io.Writer, width int, selected bool, title string) {
	if width < 4 {
		width = 4
	}
	mark := " "
	inner := width - 2
	if selected {
		mark = " " + keyStyle.Render("▸")
		fmt.Fprint(w, selectedItemStyle.Render(fitCell(" "+title, inner))+mark)
		return
	}
	fmt.Fprint(w, itemStyle.Render(fitCell(" "+title, inner))+mark+" ")
}

func kcTail(s string, w int) string {
	r := []rune(s)
	if len(r) <= w {
		return s
	}
	return "…" + string(r[len(r)-(w-1):])
}
