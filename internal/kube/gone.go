package kube

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

const (
	KubeconfigGone = "kubeconfig removed"
	ContextGone    = "context removed"
)

func ConfigGone(kubeconfig, context string) string {
	if strings.TrimSpace(kubeconfig) == "" || context == "" {
		return ""
	}
	present, parsed := 0, 0
	for _, p := range filepath.SplitList(kubeconfig) {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		data, err := os.ReadFile(p)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		present++
		if err != nil {
			return ""
		}
		var kc struct {
			Contexts []struct {
				Name string `yaml:"name"`
			} `yaml:"contexts"`
		}
		if yaml.Unmarshal(data, &kc) != nil {
			return ""
		}
		parsed++
		for _, c := range kc.Contexts {
			if c.Name == context {
				return ""
			}
		}
	}
	if present == 0 {
		return KubeconfigGone
	}
	if parsed == present {
		return ContextGone
	}
	return ""
}
