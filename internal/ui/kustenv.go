package ui

import (
	"regexp"
	"strings"

	"k2/internal/kube"
)

type envClass string

const (
	envDev     envClass = "dev"
	envTest    envClass = "test"
	envQA      envClass = "qa"
	envStage   envClass = "staging"
	envPreprod envClass = "preprod"
	envProd    envClass = "prod"
)

var envToken = regexp.MustCompile(`(?i)(^|[^a-z0-9])(pre-prod|preprod|production|prod|development|dev|staging|stage|test|qa)([^a-z0-9]|$)`)

func envClasses(text string) map[envClass]bool {
	out := map[envClass]bool{}
	if text == "" {
		return out
	}
	for _, m := range envToken.FindAllStringSubmatch(text, -1) {
		switch strings.ToLower(m[2]) {
		case "pre-prod", "preprod":
			out[envPreprod] = true
		case "production", "prod":
			out[envProd] = true
		case "development", "dev":
			out[envDev] = true
		case "staging", "stage":
			out[envStage] = true
		case "test":
			out[envTest] = true
		case "qa":
			out[envQA] = true
		}
	}
	return out
}

func (m model) contextEnvClasses() map[envClass]bool {
	out := envClasses(m.context)
	cluster, server := m.contextClusterServer()
	for c := range envClasses(cluster) {
		out[c] = true
	}
	for c := range envClasses(server) {
		out[c] = true
	}
	if m.cfg.IsProd(m.context) {
		out[envProd] = true
	}
	return out
}

func (m model) contextClusterServer() (cluster, server string) {
	if m.kubeconfig == "" || m.context == "" {
		return "", ""
	}
	info, err := kube.InspectKubeconfig(m.kubeconfig)
	if err != nil {
		return "", ""
	}
	for _, c := range info.Contexts {
		if c.Name == m.context {
			return c.Cluster, c.Server
		}
	}
	return "", ""
}

func envMismatch(ctx, path map[envClass]bool) bool {
	if len(ctx) == 0 || len(path) == 0 {
		return false
	}
	for c := range ctx {
		if path[c] {
			return false
		}
	}
	return true
}

func envNames(set map[envClass]bool) string {
	order := []envClass{envDev, envTest, envQA, envStage, envPreprod, envProd}
	var parts []string
	for _, c := range order {
		if set[c] {
			parts = append(parts, string(c))
		}
	}
	return strings.Join(parts, "/")
}

func (m model) kustEnvWarning(path string) string {
	ctx := m.contextEnvClasses()
	p := envClasses(path)
	if !envMismatch(ctx, p) {
		return ""
	}
	return "environment mismatch: context looks " + envNames(ctx) + ", path looks " + envNames(p)
}
