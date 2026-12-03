package kube

import (
	"sort"
	"strconv"
	"strings"
)

var rbacVerbCols = []string{"GET", "LIST", "WATCH", "CREATE", "PATCH", "UPDATE", "DELETE", "DELETECOLLECTION"}

type RBACRuleRow struct {
	Resource string
	Marks    []string
	Extras   string
}

func IsRBACKind(kind string) bool {
	return IsRBACRoleKind(kind) || IsRBACBindingKind(kind)
}

func IsRBACRoleKind(kind string) bool {
	switch BaseKind(kind) {
	case "roles", "clusterroles":
		return true
	}
	return false
}

func IsRBACBindingKind(kind string) bool {
	switch BaseKind(kind) {
	case "rolebindings", "clusterrolebindings":
		return true
	}
	return false
}

func RBACAPIKind(kind string) string {
	switch BaseKind(kind) {
	case "roles":
		return "roles.rbac.authorization.k8s.io"
	case "clusterroles":
		return "clusterroles.rbac.authorization.k8s.io"
	case "rolebindings":
		return "rolebindings.rbac.authorization.k8s.io"
	case "clusterrolebindings":
		return "clusterrolebindings.rbac.authorization.k8s.io"
	default:
		return kind
	}
}

func rbacList(o Object, key string) []any {
	if l := o.List(key); len(l) > 0 {
		return l
	}
	return o.List("spec", key)
}

func rbacStr(o Object, key string, rest ...string) string {
	path := append([]string{key}, rest...)
	if s := o.Str(path...); s != "" {
		return s
	}
	return o.Str(append([]string{"spec"}, path...)...)
}

func RBACRuleCount(o Object) string {
	return strconv.Itoa(len(rbacList(o, "rules")))
}

func RoleRef(o Object) (kind, name, apiGroup string) {
	return rbacStr(o, "roleRef", "kind"), rbacStr(o, "roleRef", "name"), rbacStr(o, "roleRef", "apiGroup")
}

func RoleRefLabel(o Object) string {
	kind, name, _ := RoleRef(o)
	if name == "" {
		return ""
	}
	if kind == "" {
		return name
	}
	return kind + "/" + name
}

func RBACSubjectKinds(o Object) string {
	seen := map[string]bool{}
	var kinds []string
	add := func(k string) {
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		kinds = append(kinds, k)
	}
	for _, s := range rbacList(o, "subjects") {
		add(shortSubjectKind(field(s, "kind")))
	}
	prefer := []string{"SvcAcct", "User", "Group"}
	var out []string
	for _, p := range prefer {
		if seen[p] {
			out = append(out, p)
		}
	}
	for _, k := range kinds {
		if k != "SvcAcct" && k != "User" && k != "Group" {
			out = append(out, k)
		}
	}
	return strings.Join(out, ",")
}

func RBACSubjectNames(o Object) string {
	var names []string
	for _, s := range rbacList(o, "subjects") {
		n := field(s, "name")
		if n == "" {
			continue
		}
		if field(s, "kind") == "ServiceAccount" {
			if ns := field(s, "namespace"); ns != "" {
				n = ns + "/" + n
			}
		}
		names = append(names, n)
	}
	return strings.Join(names, ",")
}

func shortSubjectKind(kind string) string {
	switch kind {
	case "ServiceAccount":
		return "SvcAcct"
	case "User", "Group":
		return kind
	default:
		return kind
	}
}

func RBACResourceLabel(apiGroup, resource string, names []string) string {
	label := resource
	if apiGroup != "" {
		label = resource + "." + apiGroup
	}
	if len(names) > 0 {
		label += " (" + strings.Join(names, ",") + ")"
	}
	return label
}

func AggregateRBACRules(o Object) []RBACRuleRow {
	type key struct{ group, res, names, url string }
	type bag struct {
		key
		verbs map[string]bool
	}
	order := []key{}
	by := map[key]*bag{}
	add := func(k key, verbs []string) {
		b, ok := by[k]
		if !ok {
			b = &bag{key: k, verbs: map[string]bool{}}
			by[k] = b
			order = append(order, k)
		}
		for _, v := range verbs {
			v = strings.ToLower(strings.TrimSpace(v))
			if v != "" {
				b.verbs[v] = true
			}
		}
	}
	for _, raw := range rbacList(o, "rules") {
		rule := Object{Raw: map[string]any{"x": raw}}
		var verbs []string
		for _, v := range rule.List("x", "verbs") {
			if s, ok := v.(string); ok {
				verbs = append(verbs, s)
			}
		}
		var urls []string
		for _, v := range rule.List("x", "nonResourceURLs") {
			if s, ok := v.(string); ok && s != "" {
				urls = append(urls, s)
			}
		}
		if len(urls) > 0 {
			for _, u := range urls {
				add(key{url: u}, verbs)
			}
			continue
		}
		var groups []string
		for _, v := range rule.List("x", "apiGroups") {
			if s, ok := v.(string); ok {
				groups = append(groups, s)
			}
		}
		if len(groups) == 0 {
			groups = []string{""}
		}
		var resources []string
		for _, v := range rule.List("x", "resources") {
			if s, ok := v.(string); ok && s != "" {
				resources = append(resources, s)
			}
		}
		if len(resources) == 0 {
			resources = []string{"*"}
		}
		var names []string
		for _, v := range rule.List("x", "resourceNames") {
			if s, ok := v.(string); ok && s != "" {
				names = append(names, s)
			}
		}
		sort.Strings(names)
		nameKey := strings.Join(names, ",")
		for _, g := range groups {
			for _, r := range resources {
				add(key{group: g, res: r, names: nameKey}, verbs)
			}
		}
	}
	rows := make([]RBACRuleRow, 0, len(order))
	for _, k := range order {
		b := by[k]
		resource := k.url
		if resource == "" {
			var names []string
			if k.names != "" {
				names = strings.Split(k.names, ",")
			}
			resource = RBACResourceLabel(k.group, k.res, names)
		}
		all := b.verbs["*"]
		marks := make([]string, len(rbacVerbCols))
		for i, col := range rbacVerbCols {
			if all {
				marks[i] = "*"
				continue
			}
			if b.verbs[strings.ToLower(col)] {
				marks[i] = "✓"
			}
		}
		extras := ""
		if all {
			extras = "*"
		} else {
			var other []string
			std := map[string]bool{}
			for _, col := range rbacVerbCols {
				std[strings.ToLower(col)] = true
			}
			for v := range b.verbs {
				if !std[v] {
					other = append(other, v)
				}
			}
			sort.Strings(other)
			extras = strings.Join(other, ",")
		}
		rows = append(rows, RBACRuleRow{Resource: resource, Marks: marks, Extras: extras})
	}
	return rows
}

func RBACRulesTable(o Object) Table {
	heads := append([]string{"RESOURCE"}, append(append([]string(nil), rbacVerbCols...), "EXTRAS")...)
	t := Table{Headers: heads, ColorCol: -1}
	ns, name := o.Metadata.Namespace, o.Metadata.Name
	for _, r := range AggregateRBACRules(o) {
		row := append([]string{r.Resource}, r.Marks...)
		row = append(row, orDash(r.Extras))
		t.Rows = append(t.Rows, row)
		t.Refs = append(t.Refs, [2]string{ns, name})
		t.Born = append(t.Born, o.Metadata.CreationTimestamp)
		t.Extra = append(t.Extra, nil)
	}
	return t
}
