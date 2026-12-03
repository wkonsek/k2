package kube

import (
	"strings"
	"testing"
)

func TestAggregateRBACRules(t *testing.T) {
	js := `{"items":[{"metadata":{"name":"cart-reader","namespace":"shop"},
		"spec":{"rules":[
			{"apiGroups":[""],"resources":["pods","pods/log"],"verbs":["get","list"]},
			{"apiGroups":[""],"resources":["pods"],"verbs":["watch"]},
			{"apiGroups":["apps"],"resources":["deployments"],"verbs":["*"]},
			{"apiGroups":[""],"resources":["configmaps"],"resourceNames":["cart-config"],"verbs":["get"]},
			{"apiGroups":[""],"resources":["configmaps"],"resourceNames":["cart-config"],"verbs":["list"]},
			{"nonResourceURLs":["/healthz","/healthz/*"],"verbs":["get"]},
			{"apiGroups":["rbac.authorization.k8s.io"],"resources":["roles"],"verbs":["bind","escalate"]}
		]}}]}`
	rows := AggregateRBACRules(objs(t, js)[0])
	by := map[string]RBACRuleRow{}
	for _, r := range rows {
		by[r.Resource] = r
	}
	if len(rows) != 7 {
		t.Fatalf("rows %d %+v", len(rows), rows)
	}
	pods := by["pods"]
	if pods.Resource == "" || pods.Marks[0] != "✓" || pods.Marks[1] != "✓" || pods.Marks[2] != "✓" || pods.Marks[3] != "" {
		t.Fatalf("pods verbs merged: %+v", pods)
	}
	if by["pods/log"].Marks[0] != "✓" || by["pods/log"].Marks[2] != "" {
		t.Fatalf("pods/log %+v", by["pods/log"])
	}
	dep := by["deployments.apps"]
	if dep.Marks[0] != "*" || dep.Marks[7] != "*" || dep.Extras != "*" {
		t.Fatalf("star rule %+v", dep)
	}
	cm := by["configmaps (cart-config)"]
	if cm.Marks[0] != "✓" || cm.Marks[1] != "✓" {
		t.Fatalf("named resource not merged: %+v", cm)
	}
	if by["/healthz"].Marks[0] != "✓" || by["/healthz/*"].Marks[0] != "✓" {
		t.Fatalf("urls %+v", rows)
	}
	roles := by["roles.rbac.authorization.k8s.io"]
	if roles.Extras != "bind,escalate" || roles.Marks[0] != "" {
		t.Fatalf("extras %+v", roles)
	}
}

func TestRoleRefAndSubjects(t *testing.T) {
	js := `{"items":[{
		"metadata":{"name":"cart","namespace":"shop"},
		"spec":{
			"roleRef":{"apiGroup":"rbac.authorization.k8s.io","kind":"Role","name":"cart-reader"},
			"subjects":[
				{"kind":"ServiceAccount","name":"cart","namespace":"shop"},
				{"kind":"User","name":"jane"},
				{"kind":"Group","name":"shop-devs"},
				{"kind":"ServiceAccount","name":"worker","namespace":"shop"}
			]
		}}]}`
	o := objs(t, js)[0]
	if RoleRefLabel(o) != "Role/cart-reader" {
		t.Fatalf("role %q", RoleRefLabel(o))
	}
	kind, name, grp := RoleRef(o)
	if kind != "Role" || name != "cart-reader" || grp != "rbac.authorization.k8s.io" {
		t.Fatalf("ref %s %s %s", kind, name, grp)
	}
	if RBACSubjectKinds(o) != "SvcAcct,User,Group" {
		t.Fatalf("kinds %q", RBACSubjectKinds(o))
	}
	if RBACSubjectNames(o) != "shop/cart,jane,shop-devs,shop/worker" {
		t.Fatalf("names %q", RBACSubjectNames(o))
	}
}

func TestRBACTableSpecs(t *testing.T) {
	roles := objs(t, `{"items":[{"metadata":{"name":"cart-reader","namespace":"shop","creationTimestamp":"2020-01-01T00:00:00Z"},
		"spec":{"rules":[{"resources":["pods"],"verbs":["get"]},{"resources":["configmaps"],"verbs":["list"]}]}}]}`)
	tab := TableFor("roles", roles, true)
	if strings.Join(tab.Headers, " ") != "NAMESPACE NAME RULES AGE" || tab.Rows[0][2] != "2" {
		t.Fatalf("roles %v %v", tab.Headers, tab.Rows)
	}
	binds := objs(t, `{"items":[{"metadata":{"name":"cart","namespace":"shop","creationTimestamp":"2020-01-01T00:00:00Z"},
		"spec":{"roleRef":{"kind":"ClusterRole","name":"view"},
			"subjects":[{"kind":"ServiceAccount","name":"cart","namespace":"shop"}]}}]}`)
	bt := TableFor("rolebindings", binds, true)
	if strings.Join(bt.Headers, " ") != "NAMESPACE NAME ROLE KIND SUBJECTS AGE" {
		t.Fatalf("headers %v", bt.Headers)
	}
	if bt.Rows[0][2] != "ClusterRole/view" || bt.Rows[0][3] != "SvcAcct" || bt.Rows[0][4] != "shop/cart" {
		t.Fatalf("binding row %v", bt.Rows[0])
	}
	if !HasTableSpec("roles") || !HasTableSpec("clusterrolebindings.rbac.authorization.k8s.io") {
		t.Fatal("specs not registered")
	}
}
