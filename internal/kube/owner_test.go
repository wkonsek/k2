package kube

import (
	"encoding/json"
	"fmt"
	"testing"
)

func objJSON(t *testing.T, s string) Object {
	t.Helper()
	var o Object
	if json.Unmarshal([]byte(s), &o) != nil || json.Unmarshal([]byte(s), &o.Raw) != nil {
		t.Fatal("json")
	}
	return o
}

func TestWalkOwner(t *testing.T) {
	objs := map[string]Object{
		"pods/shop/web-1":           objJSON(t, `{"metadata":{"name":"web-1","namespace":"shop","ownerReferences":[{"kind":"ReplicaSet","name":"web-7d9f","controller":true}]}}`),
		"replicasets/shop/web-7d9f": objJSON(t, `{"metadata":{"name":"web-7d9f","namespace":"shop","ownerReferences":[{"kind":"Deployment","name":"web","controller":true}]}}`),
		"deployments/shop/web":      objJSON(t, `{"metadata":{"name":"web","namespace":"shop"}}`),
		"pods/shop/db-0":            objJSON(t, `{"metadata":{"name":"db-0","namespace":"shop","ownerReferences":[{"kind":"StatefulSet","name":"db","controller":true}]}}`),
		"pods/shop/pi-x":            objJSON(t, `{"metadata":{"name":"pi-x","namespace":"shop","ownerReferences":[{"kind":"Job","name":"pi","controller":true}]}}`),
		"jobs/shop/pi":              objJSON(t, `{"metadata":{"name":"pi","namespace":"shop","ownerReferences":[{"kind":"CronJob","name":"nightly","controller":true}]}}`),
		"pods/shop/orphan":          objJSON(t, `{"metadata":{"name":"orphan","namespace":"shop"}}`),
		"pods/shop/node":            objJSON(t, `{"metadata":{"name":"node","namespace":"shop","ownerReferences":[{"kind":"DaemonSet","name":"agent","controller":true}]}}`),
	}
	fetch := func(kind, ns, name string) (Object, error) {
		o, ok := objs[kind+"/"+ns+"/"+name]
		if !ok {
			return Object{}, fmt.Errorf("missing %s %s/%s", kind, ns, name)
		}
		return o, nil
	}
	cases := []struct {
		kind, ns, name, wantKind, wantName string
	}{
		{"pods", "shop", "web-1", "deployments", "web"},
		{"pods", "shop", "db-0", "statefulsets", "db"},
		{"pods", "shop", "pi-x", "cronjobs", "nightly"},
		{"jobs", "shop", "pi", "cronjobs", "nightly"},
		{"pods", "shop", "orphan", "", ""},
		{"pods", "shop", "node", "daemonsets", "agent"},
	}
	for _, tc := range cases {
		got, err := ResolveOwner(fetch, tc.kind, tc.ns, tc.name)
		if err != nil {
			t.Fatalf("%s/%s: %v", tc.kind, tc.name, err)
		}
		if got.Kind != tc.wantKind || got.Name != tc.wantName {
			t.Fatalf("%s/%s: got %s/%s want %s/%s", tc.kind, tc.name, got.Kind, got.Name, tc.wantKind, tc.wantName)
		}
		if got.Name != "" && got.Namespace != "shop" {
			t.Fatalf("ns %q", got.Namespace)
		}
	}
}
