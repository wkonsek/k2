package ui

import (
	"strings"
	"testing"

	"k2/internal/shell"
)

const ownerPod = `{"items":[{"metadata":{"name":"web-1","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z","ownerReferences":[{"kind":"ReplicaSet","name":"web-7d9f","controller":true}]},"spec":{"containers":[{"name":"app"}]},"status":{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}}]}`
const ownerRS = `{"apiVersion":"apps/v1","kind":"ReplicaSet","metadata":{"name":"web-7d9f","namespace":"shop","ownerReferences":[{"kind":"Deployment","name":"web","controller":true}]}}`
const ownerDeploy = `{"apiVersion":"apps/v1","kind":"Deployment","metadata":{"name":"web","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},"spec":{"replicas":1},"status":{"readyReplicas":1,"updatedReplicas":1,"availableReplicas":1}}`
const ownerOrphan = `{"items":[{"metadata":{"name":"lone","namespace":"shop","creationTimestamp":"2026-10-22T10:00:00Z"},"spec":{"containers":[{"name":"app"}]},"status":{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}}]}`

func ownerCluster(orphan bool) *shell.Fake {
	return &shell.Fake{Handler: func(r shell.Request) shell.Result {
		joined := strings.Join(r.Args, " ")
		named := func(kind string) string {
			for i, a := range r.Args {
				if a == kind && i+1 < len(r.Args) && !strings.HasPrefix(r.Args[i+1], "-") {
					return r.Args[i+1]
				}
			}
			return ""
		}
		switch {
		case strings.Contains(joined, "get pods"):
			if n := named("pods"); n == "web-1" {
				return shell.OK(strings.TrimSuffix(strings.TrimPrefix(ownerPod, `{"items":[`), "]}"))
			}
			if orphan {
				return shell.OK(ownerOrphan)
			}
			return shell.OK(ownerPod)
		case strings.Contains(joined, "get replicasets"):
			if named("replicasets") == "web-7d9f" || named("rs") == "web-7d9f" {
				return shell.OK(ownerRS)
			}
			return shell.Fail(1, "not found")
		case strings.Contains(joined, "get deployments"):
			if n := named("deployments"); n == "web" || n == "" {
				if n == "web" {
					return shell.OK(ownerDeploy)
				}
				return shell.OK(`{"items":[` + ownerDeploy + `]}`)
			}
			return shell.Fail(1, "not found")
		}
		return shell.Fail(1, "not in this test: "+joined)
	}}
}

func TestJumpOwnerWalksToDeployment(t *testing.T) {
	m := newTestModel(t, testEnv(t), ownerCluster(false))
	m.kubeconfig, m.context, m.namespace = "/kc", "dev", "shop"
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	if m.stage != "workpods" || len(m.content.Items()) == 0 {
		t.Fatalf("pods: stage %q items %d status %q", m.stage, len(m.content.Items()), m.status)
	}
	m = pressSettle(t, m, "O")
	if m.stage != "res" || kubeBase(m.kind) != "deployments" {
		t.Fatalf("jump: stage %q kind %q status %q", m.stage, m.kind, m.status)
	}
	it, ok := m.selectedItem()
	if !ok || !strings.HasSuffix(it.id, "web") && it.id != "web" {
		id := ""
		if ok {
			id = it.id
		}
		t.Fatalf("selected %q status %q", id, m.status)
	}
	m = pressSettle(t, m, "esc")
	if m.stage != "workpods" {
		t.Fatalf("back: stage %q kind %q", m.stage, m.kind)
	}
}

func kubeBase(kind string) string {
	if kind == "deploy" || kind == "deployment" || kind == "deployments" {
		return "deployments"
	}
	return kind
}

func TestJumpOwnerNoneFlashes(t *testing.T) {
	m := newTestModel(t, testEnv(t), ownerCluster(true))
	m.kubeconfig, m.context, m.namespace = "/kc", "dev", "shop"
	next, cmd := m.openPods()
	m = settle(t, next.(model), cmd)
	m = pressSettle(t, m, "O")
	if m.stage != "workpods" {
		t.Fatalf("stage %q", m.stage)
	}
	if m.status != "no owner" {
		t.Fatalf("status %q", m.status)
	}
}
