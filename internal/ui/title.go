package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

type paneTitle struct {
	local  bool
	num    int
	hot    bool
	config string
	ctx    string
	view   string
	muted  bool
	strip  lipgloss.Color
	zoom   bool
}

func (m model) title(i int) paneTitle {
	kc, ctx, id := m.kubeconfig, m.context, m.logID
	if i != m.focus && i < len(m.panes) {
		s := m.panes[i]
		kc, ctx, id = s.kubeconfig, s.context, s.logID
	}
	return paneTitle{
		local:  m.paneLocal(i),
		num:    m.tabPos(id) + 1,
		hot:    m.cfg.IsProd(ctx) && !m.paneLocal(i),
		config: shortKubeconfig(kc),
		ctx:    ctx,
		view:   m.paneLabel(i),
		muted:  m.cfg.UI.DimInactive && i != m.focus,
		strip:  m.paneStrip(i),
		zoom:   m.zoom && i == m.focus,
	}
}

func shortKubeconfig(kc string) string {
	if kc == "" {
		return ""
	}
	if home, err := os.UserHomeDir(); err == nil && filepath.Clean(kc) == filepath.Join(home, ".kube", "config") {
		return ""
	}
	base := filepath.Base(kc)
	if ext := filepath.Ext(base); ext != "" && ext != base {
		base = strings.TrimSuffix(base, ext)
	}
	return base
}

func (t paneTitle) render(width int, frame lipgloss.Style) string {
	if width < 1 {
		return ""
	}
	head := strconv.Itoa(t.num) + " "
	if t.hot {
		head += skull + " "
	}
	sep := " · "
	w := func(s string) int { return ansi.StringWidth(s) }
	zoomStyle := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	tailPlain, tail := "", ""
	if t.zoom {
		tailPlain = sep + "zoom"
		tail = frame.Render(sep) + zoomStyle.Render("zoom")
	}
	if t.ctx == "" {
		if t.zoom && w(head+t.view+tailPlain) <= width {
			return frame.Render(head+t.view) + tail
		}
		return frame.Render(clipLine(head+t.view, width))
	}
	if t.local {
		if t.zoom && w(head+"local · kind"+tailPlain) <= width {
			return frame.Render(head+"local · kind") + tail
		}
		return frame.Render(clipLine(head+"local · kind", width))
	}
	ctxStyle := lipgloss.NewStyle().Foreground(th.Accent).Bold(true)
	if t.muted {
		ctxStyle = dimStyle
	}
	if t.hot {
		ctxStyle = lipgloss.NewStyle().Foreground(th.Danger).Bold(true)
	}
	if t.strip != "" {
		ctxStyle = lipgloss.NewStyle().Foreground(t.strip).Bold(true)
	}
	plain := head + t.ctx + sep + t.view
	if t.config != "" && w(t.config+":"+plain+tailPlain) <= width {
		return frame.Render(head) + dimStyle.Render(t.config+":") + ctxStyle.Render(t.ctx) + frame.Render(sep+t.view) + tail
	}
	if w(plain+tailPlain) <= width {
		return frame.Render(head) + ctxStyle.Render(t.ctx) + frame.Render(sep+t.view) + tail
	}
	if t.zoom {
		if rest := width - w(head+t.ctx+sep+tailPlain); rest >= 2 {
			return frame.Render(head) + ctxStyle.Render(t.ctx) + frame.Render(sep+clipLine(t.view, rest)) + tail
		}
	}
	if rest := width - w(head+t.ctx+sep); rest >= 2 {
		return frame.Render(head) + ctxStyle.Render(t.ctx) + frame.Render(sep+clipLine(t.view, rest))
	}
	if rest := width - w(head); rest >= 1 {
		return frame.Render(head) + ctxStyle.Render(clipLine(t.ctx, rest))
	}
	return frame.Render(clipLine(strings.TrimSpace(head), width))
}
