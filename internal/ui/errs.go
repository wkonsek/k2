package ui

import (
	"fmt"
	"strings"
	"time"

	"k2/internal/forward"
	"k2/internal/kube"
	"k2/internal/shell"

	tea "github.com/charmbracelet/bubbletea"
)

const errCap = 40

type lastErr struct {
	text string
	ctx  string
	at   time.Time
}

func errLabel(ctx string) string {
	if ctx == "" {
		return "global"
	}
	return ctx
}

func (m *model) errLine(err error) string {
	return m.errLineAt(m.context, err)
}

func (m *model) errLineGlobal(err error) string {
	return m.errLineAt("", err)
}

func (m *model) errLineAt(ctx string, err error) string {
	if err == nil {
		return ""
	}
	m.noteErrAt(ctx, err.Error())
	return shell.OneLine(err.Error())
}

func (m *model) noteErr(full string) {
	m.noteErrAt(m.context, full)
}

func (m *model) noteGlobalErr(full string) {
	m.noteErrAt("", full)
}

func (m *model) noteErrAt(ctx, full string) {
	full = strings.TrimSpace(sanitizeText(full))
	if full == "" {
		return
	}
	if m.dupReachErr(ctx, full) {
		return
	}
	const max = 256 * 1024
	if len(full) > max {
		full = full[:max] + "\n… truncated"
	}
	e := lastErr{text: full, ctx: ctx, at: now()}
	m.errLog = append(m.errLog, e)
	m.pruneErrs()
	if ctx == "" || ctx == m.context {
		m.lastErr = e
	} else {
		m.syncLastErr()
	}
}

func (m model) liveErr(e lastErr) bool {
	if m.cfg.UI.ErrorTTL > 0 && !e.at.IsZero() && now().Sub(e.at) >= m.cfg.UI.ErrorTTL {
		return false
	}
	if e.ctx == "" {
		return true
	}
	born := m.clusterBirth(e.ctx)
	if !born.IsZero() && e.at.Before(born) {
		if m.ctxUnreachable(e.ctx) && reachErrKind(e.text) != kube.FailNone && reachErrKind(e.text) != kube.FailOther {
			return true
		}
		return false
	}
	return true
}

func reachErrKind(text string) kube.Failure {
	if strings.Contains(strings.ToLower(text), "you must be logged in") || text == "must be logged in" || text == "api unreachable" {
		if text == "api unreachable" {
			return kube.FailConn
		}
		return kube.FailAuth
	}
	return kube.ClassifyFailure(text)
}

func (m model) dupReachErr(ctx, full string) bool {
	kind := reachErrKind(full)
	if kind != kube.FailConn && kind != kube.FailAuth {
		return false
	}
	want := kube.FailureReason(kind, full)
	if full == "api unreachable" || full == "must be logged in" {
		want = full
	} else if strings.Contains(strings.ToLower(full), "you must be logged in") {
		want = "must be logged in"
	}
	for _, e := range m.errLog {
		if e.ctx != ctx || !m.liveErr(e) {
			continue
		}
		got := reachErrKind(e.text)
		if got != kind {
			continue
		}
		reason := kube.FailureReason(got, e.text)
		if e.text == "api unreachable" || e.text == "must be logged in" {
			reason = e.text
		} else if strings.Contains(strings.ToLower(e.text), "you must be logged in") {
			reason = "must be logged in"
		}
		if reason == want || e.text == full || (kind == kube.FailConn && (e.text == "api unreachable" || want == "api unreachable")) {
			return true
		}
	}
	return false
}

func (m model) ctxUnreachable(ctx string) bool {
	if ctx == "" || m.cinfo == nil {
		return false
	}
	if ci, ok := m.cinfo[infoKey(m.kubeconfig, ctx)]; ok && ci.done && ci.v.Server == "" && !ci.v.Reachable {
		return true
	}
	for k, ci := range m.cinfo {
		if !ci.done || ci.v.Reachable || ci.v.Server != "" {
			continue
		}
		if strings.HasSuffix(k, "\x00"+ctx) {
			return true
		}
	}
	return false
}

func (m model) clusterBirth(ctx string) time.Time {
	if ctx == "" || m.clusterSince == nil {
		return time.Time{}
	}
	if t := m.clusterSince[infoKey(m.kubeconfig, ctx)]; !t.IsZero() {
		return t
	}
	for k, t := range m.clusterSince {
		if strings.HasSuffix(k, "\x00"+ctx) && !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

func (m *model) noteClusterSince(kc, ctx string, since time.Time) {
	if since.IsZero() || ctx == "" {
		return
	}
	if m.clusterSince == nil {
		m.clusterSince = map[string]time.Time{}
	}
	key := infoKey(kc, ctx)
	if t := m.clusterSince[key]; t.Equal(since) {
		return
	}
	m.clusterSince[key] = since
	m.pruneErrs()
}

func (m model) visibleErrs() []lastErr {
	var out []lastErr
	for _, e := range m.errLog {
		if !m.liveErr(e) {
			continue
		}
		if e.ctx == "" || e.ctx == m.context {
			out = append(out, e)
		}
	}
	return out
}

func (m model) liveErrLog() []lastErr {
	var out []lastErr
	for _, e := range m.errLog {
		if m.liveErr(e) {
			out = append(out, e)
		}
	}
	return out
}

func (m *model) syncLastErr() {
	vis := m.visibleErrs()
	if len(vis) == 0 {
		m.lastErr = lastErr{}
		return
	}
	m.lastErr = vis[len(vis)-1]
}

func (m *model) pruneErrs() {
	if len(m.errLog) == 0 {
		m.syncLastErr()
		return
	}
	keepRev := make([]lastErr, 0, len(m.errLog))
	nctx := map[string]int{}
	for i := len(m.errLog) - 1; i >= 0; i-- {
		e := m.errLog[i]
		if !m.liveErr(e) {
			continue
		}
		if nctx[e.ctx] >= errCap {
			continue
		}
		nctx[e.ctx]++
		keepRev = append(keepRev, e)
	}
	keep := make([]lastErr, len(keepRev))
	for i, e := range keepRev {
		keep[len(keep)-1-i] = e
	}
	m.errLog = keep
	m.syncLastErr()
	if m.dlg != nil && m.dlg.act == "error" {
		if len(m.visibleErrs()) == 0 {
			m.dlg = nil
		} else {
			*m = m.fillErr()
		}
	}
}

func (m model) clearVisibleErrs() (tea.Model, tea.Cmd) {
	ctx := m.context
	keep := make([]lastErr, 0, len(m.errLog))
	for _, e := range m.errLog {
		if e.ctx != "" && e.ctx != ctx {
			keep = append(keep, e)
		}
	}
	m.errLog = keep
	m.syncLastErr()
	m.dlg = nil
	if len(m.visibleErrs()) == 0 {
		m.status = "errors cleared"
		return m, m.notify(toneOK, "errors cleared")
	}
	m.status = "errors cleared"
	return m, m.notify(toneOK, "errors cleared")
}

func errTiedToForward(text string, f forward.Forward) bool {
	if f.Local == "" || !strings.Contains(text, "port-forward") {
		return false
	}
	for _, p := range []string{
		"port-forward " + f.Local + " →",
		"port-forward " + f.Local + "→",
		"port-forward " + f.Local + " ",
		"localhost:" + f.Local,
	} {
		if strings.Contains(text, p) {
			return true
		}
	}
	return false
}

func (m *model) forgetFwdErrs(fs ...forward.Forward) {
	if len(fs) == 0 {
		return
	}
	keep := make([]lastErr, 0, len(m.errLog))
	for _, e := range m.errLog {
		drop := false
		for _, f := range fs {
			if errTiedToForward(e.text, f) {
				drop = true
				break
			}
		}
		if !drop {
			keep = append(keep, e)
		}
	}
	if len(keep) == len(m.errLog) {
		return
	}
	m.errLog = keep
	m.pruneErrs()
	if m.dlg != nil && m.dlg.act == "error" {
		if len(m.visibleErrs()) == 0 {
			m.dlg = nil
		} else {
			*m = m.fillErr()
		}
	}
}

func (m model) freshErr() bool {
	return m.lastErr.text != "" && now().Sub(m.lastErr.at) < 2*time.Second
}

func (m model) openLastErr() (tea.Model, tea.Cmd) {
	m.pruneErrs()
	vis := m.visibleErrs()
	if len(vis) == 0 {
		m.status = "no error so far"
		return m, m.notify(toneOK, "no error so far")
	}
	d := m.newDialog("error", "✗ last error", "", "", "")
	d.errAt = len(vis) - 1
	m.dlg = d
	m = m.fillErr()
	return m, nil
}

func (m model) fillErr() model {
	d := m.dlg
	vis := m.visibleErrs()
	if d == nil || len(vis) == 0 {
		return m
	}
	if d.errAt < 0 {
		d.errAt = 0
	}
	if d.errAt >= len(vis) {
		d.errAt = len(vis) - 1
	}
	e := vis[d.errAt]
	d.where = errLabel(e.ctx) + " · " + elapsed(now().Sub(e.at)) + " ago · " + fmt.Sprintf("%d/%d", d.errAt+1, len(vis))
	d.details = strings.Split(e.text, "\n")
	d.idx = 0
	d.danger = true
	return m
}

func (m model) currentErr() lastErr {
	vis := m.visibleErrs()
	if m.dlg != nil && m.dlg.errAt >= 0 && m.dlg.errAt < len(vis) {
		return vis[m.dlg.errAt]
	}
	if len(vis) > 0 {
		return vis[len(vis)-1]
	}
	return lastErr{}
}

func (m model) errBody(all bool) string {
	if !all {
		e := m.currentErr()
		if e.text == "" {
			return ""
		}
		vis := m.visibleErrs()
		at, total := 1, len(vis)
		if total == 0 {
			total = 1
		}
		if m.dlg != nil && m.dlg.act == "error" && m.dlg.errAt >= 0 && m.dlg.errAt < len(vis) {
			at = m.dlg.errAt + 1
		} else {
			for i, x := range vis {
				if x.ctx == e.ctx && x.text == e.text && x.at.Equal(e.at) {
					at = i + 1
					break
				}
			}
		}
		return fmt.Sprintf("── %d/%d · %s · %s ago ──\n%s", at, total, errLabel(e.ctx), elapsed(now().Sub(e.at)), e.text)
	}
	errs := m.liveErrLog()
	var b strings.Builder
	for i, e := range errs {
		fmt.Fprintf(&b, "── %d/%d · %s · %s ago ──\n%s\n\n", i+1, len(errs), errLabel(e.ctx), elapsed(now().Sub(e.at)), e.text)
	}
	return strings.TrimRight(b.String(), "\n")
}

func (m model) openErrLog(all bool) (tea.Model, tea.Cmd) {
	text := m.errBody(all)
	if strings.TrimSpace(text) == "" {
		m.status = "no error so far"
		return m, nil
	}
	back := m.stage
	if back == "" || back == "view" {
		back = or(m.vs.vback, "nav")
	}
	m.dlg = nil
	m.vs.vback = back
	m.subject = "errors"
	if !all {
		m.subject = "error"
	}
	m.logText = text
	m.logStick = false
	m.logAt = 0
	m.clearLogHold()
	m.stage = "view"
	m.status = m.subject + " · " + m.cfg.Keys.Back.Label() + " back"
	return m, nil
}

func (m model) errorKey(key string) (tea.Model, tea.Cmd) {
	km := m.cfg.Keys
	d := m.dlg
	switch {
	case km.CopyYank.Has(key) || km.CopyAll.Has(key):
		text := m.currentErr().text
		m.dlg = nil
		m.status = "copying the error…"
		return m, m.copyCmdAs(text, "the error")
	case km.Submit.Has(key):
		return m.openErrLog(false)
	case key == "a":
		return m.openErrLog(true)
	case key == "c":
		return m.clearVisibleErrs()
	case key == "[":
		d.errAt--
		return m.fillErr(), nil
	case key == "]":
		d.errAt++
		return m.fillErr(), nil
	case km.ScrollDown.Has(key) || km.PageDown.Has(key):
		d.idx++
		return m, nil
	case km.ScrollUp.Has(key) || km.PageUp.Has(key):
		if d.idx > 0 {
			d.idx--
		}
		return m, nil
	case km.Top.Has(key):
		d.idx = 0
		return m, nil
	case km.Bottom.Has(key):
		d.idx = 1 << 20
		return m, nil
	case km.Cancel.Has(key) || km.Back.Has(key) || km.ViewBack.Has(key) || km.LastError.Has(key):
		m.dlg = nil
		return m, nil
	}
	return m, nil
}

func moreRows(rows int) string {
	return "… " + plural(rows, "more row", "more rows") + " · y copies all"
}
