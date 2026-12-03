package kube

import ()

type Owner struct {
	Kind, Namespace, Name string
}

func ControllerRef(o Object) (kind, name string, ok bool) {
	refs := o.List("metadata", "ownerReferences")
	pick := -1
	for i, r := range refs {
		if c, _ := asMap(r)["controller"].(bool); c {
			pick = i
			break
		}
	}
	if pick < 0 && len(refs) > 0 {
		pick = 0
	}
	if pick < 0 {
		return "", "", false
	}
	m := asMap(refs[pick])
	kind, _ = m["kind"].(string)
	name, _ = m["name"].(string)
	if kind == "" || name == "" {
		return "", "", false
	}
	return kind, name, true
}

func shouldWalkOwner(kind string) bool {
	switch BaseKind(kind) {
	case "replicasets", "jobs", "replicationcontrollers":
		return true
	}
	return false
}

func WalkOwner(fetch func(kind, ns, name string) (Object, error), o Object) Owner {
	kind, name, ok := ControllerRef(o)
	if !ok {
		return Owner{}
	}
	ns := o.Metadata.Namespace
	listKind := BaseKind(kind)
	if shouldWalkOwner(kind) {
		if next, err := fetch(listKind, ns, name); err == nil {
			if walked := WalkOwner(fetch, next); walked.Name != "" {
				return walked
			}
		}
	}
	return Owner{Kind: listKind, Namespace: ns, Name: name}
}

func ResolveOwner(fetch func(kind, ns, name string) (Object, error), kind, ns, name string) (Owner, error) {
	o, err := fetch(BaseKind(kind), ns, name)
	if err != nil {
		return Owner{}, err
	}
	return WalkOwner(fetch, o), nil
}

func (o Owner) Ref(allNS bool) string {
	if o.Name == "" {
		return ""
	}
	if allNS && o.Namespace != "" {
		return o.Namespace + "/" + o.Name
	}
	return o.Name
}
