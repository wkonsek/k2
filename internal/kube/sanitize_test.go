package kube

import (
	"encoding/json"
	"testing"
	"time"
)

func podFrom(t *testing.T, s string) Object {
	t.Helper()
	var o Object
	if err := json.Unmarshal([]byte(s), &o); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(s), &o.Raw); err != nil {
		t.Fatal(err)
	}
	return o
}

func TestSanitizePod(t *testing.T) {
	now := time.Now().UTC().Format(time.RFC3339)
	cases := []struct {
		name string
		raw  string
		want bool
	}{
		{"running", `{"metadata":{"name":"web"},"status":{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}}`, false},
		{"pending", `{"metadata":{"name":"p"},"status":{"phase":"Pending"}}`, false},
		{"crashloop", `{"metadata":{"name":"x"},"status":{"phase":"Running","containerStatuses":[{"ready":false,"state":{"waiting":{"reason":"CrashLoopBackOff"}}}]}}`, false},
		{"succeeded", `{"metadata":{"name":"job"},"status":{"phase":"Succeeded"}}`, true},
		{"failed", `{"metadata":{"name":"job"},"status":{"phase":"Failed"}}`, true},
		{"completed", `{"metadata":{"name":"job"},"status":{"phase":"Succeeded","containerStatuses":[{"state":{"terminated":{"reason":"Completed"}}}]}}`, true},
		{"evicted", `{"metadata":{"name":"e"},"status":{"phase":"Failed","reason":"Evicted"}}`, true},
		{"unknown", `{"metadata":{"name":"u"},"status":{"phase":"Running","containerStatuses":[{"state":{"waiting":{"reason":"ContainerStatusUnknown"}}}]}}`, true},
		{"terminating", `{"metadata":{"name":"t","deletionTimestamp":"` + now + `"},"status":{"phase":"Succeeded"}}`, false},
	}
	for _, tc := range cases {
		if got := SanitizePod(podFrom(t, tc.raw)); got != tc.want {
			t.Fatalf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
	if !SanitizeStatus("Evicted") || SanitizeStatus("Running") || SanitizeStatus("CrashLoopBackOff") {
		t.Fatal("SanitizeStatus")
	}
}
