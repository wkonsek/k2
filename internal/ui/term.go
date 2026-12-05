package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"k2/internal/config"

	tea "github.com/charmbracelet/bubbletea"
	"gopkg.in/yaml.v3"
)

const localTermName = "local"

var localShell = func() string {
	if s := strings.TrimSpace(os.Getenv("SHELL")); s != "" {
		return s
	}
	return "/bin/sh"
}

func localTermDir(ed *editor) (string, bool) {
	if ed == nil || !ed.live() || !ed.local || ed.kind != "shell" {
		return "", false
	}
	if ed.dir != "" {
		return ed.dir, true
	}
	return "", true
}

func termWorkDir(dir string) string {
	if dir != "" {
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	if home := os.Getenv("HOME"); home != "" {
		return home
	}
	return dir
}

func (m model) openTerm() (tea.Model, tea.Cmd) {
	return m.openTermAt("")
}

func (m model) openTermAt(dir string) (tea.Model, tea.Cmd) {
	dir = termWorkDir(dir)
	env := os.Environ()
	tmp := ""
	if m.kubeconfig != "" {
		kc := m.kubeconfig
		if p, ok := pinKubeconfig(m.kubeconfig, m.context, m.namespace); ok {
			kc, tmp = p, p
		}
		env = setEnv(env, "KUBECONFIG", kc)
	}
	if m.context != "" {
		env = setEnv(env, "K2_CONTEXT", m.context)
	}
	if m.namespace != "" {
		env = setEnv(env, "K2_NAMESPACE", m.namespace)
	}
	sh := localShell()
	label := "term · " + config.HomePath(dir)
	next, cmd := m.runEditor("shell", label, localTermName, tmp,
		func() *exec.Cmd {
			c := exec.Command(sh)
			c.Dir = dir
			c.Env = env
			return c
		},
		func(err error) tea.Msg {
			if tmp != "" {
				_ = os.Remove(tmp)
			}
			return shellDoneMsg{err: err}
		})
	nm := next.(model)
	if nm.ed != nil && nm.ed.name == localTermName && nm.ed.kind == "shell" {
		nm.ed.local = true
		nm.ed.dir = dir
		nm.vs.termCwd, nm.vs.termRestore = dir, false
		nm.status = "term · " + filepath.Base(sh) + " · pgup scrolls · " + nm.cfg.Keys.Prefix.Label() + " y copies"
	} else if tmp != "" && nm.ed == nil {
		_ = os.Remove(tmp)
	}
	return nm, cmd
}

func setEnv(env []string, key, val string) []string {
	out := make([]string, 0, len(env)+1)
	for _, e := range env {
		if !strings.HasPrefix(e, key+"=") {
			out = append(out, e)
		}
	}
	return append(out, key+"="+val)
}

func pinKubeconfig(path, context, namespace string) (string, bool) {
	if context == "" || strings.ContainsRune(path, os.PathListSeparator) {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	var doc yaml.Node
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return "", false
	}
	root := doc.Content[0]
	changed := setMapScalar(root, "current-context", context)
	if namespace != "" {
		if ctxs := mapValue(root, "contexts"); ctxs != nil && ctxs.Kind == yaml.SequenceNode {
			for _, c := range ctxs.Content {
				if n := mapValue(c, "name"); n == nil || n.Value != context {
					continue
				}
				if inner := mapValue(c, "context"); inner != nil && inner.Kind == yaml.MappingNode {
					changed = setMapScalar(inner, "namespace", namespace) || changed
				}
			}
		}
	}
	if !changed {
		return "", false
	}
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return "", false
	}
	f, err := os.CreateTemp(filepath.Dir(path), ".k2-term-*.yaml")
	if err != nil {
		return "", false
	}
	defer f.Close()
	if _, err := f.Write(out); err != nil {
		_ = os.Remove(f.Name())
		return "", false
	}
	return f.Name(), true
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

func setMapScalar(n *yaml.Node, key, val string) bool {
	if v := mapValue(n, key); v != nil {
		if v.Value == val {
			return false
		}
		v.Kind, v.Tag, v.Value = yaml.ScalarNode, "!!str", val
		return true
	}
	n.Content = append(n.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val})
	return true
}
