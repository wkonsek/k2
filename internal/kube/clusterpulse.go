package kube

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"k2/internal/shell"
)

const pulseWarnWindow = time.Hour

type Readyz struct {
	OK, Known bool
	Detail    string
}

type ClusterPulse struct {
	Fetched bool
	Version string
	Since   time.Time

	Nodes, NodeReady, NodeNotReady, NodePressure int
	PressureNames, NotReadyNames                 []string
	NodesKnown                                   bool

	CPUReq, CPUUsed, CPUAlloc        float64
	MemReq, MemUsed, MemAlloc        float64
	CPUOver, MemOver                 bool
	Metrics                          bool
	UsageKnown, ReqKnown, AllocKnown bool

	WarnHour  int
	WarnTop   string
	WarnNames []string
	WarnKnown bool

	RestartsHour  int
	RestartWorst  string
	RestartNames  []string
	RestartsKnown bool

	PVCPending, PVCLost int
	PVCNames            []string
	PVCKnown            bool

	TLSExpiring int
	TLSNames    []string
	TLSCaption  string
	TLSKnown    bool

	Readyz, ReadyzKnown bool
	ReadyzDetail        string

	At time.Time

	Operators                 bool
	OpDegraded, OpProgressing int
	OpNames                   []string
	OpKnown                   bool
}

type ClusterPulseIn struct {
	Version             string
	Readyz              Readyz
	Nodes, Namespaces   []Object
	Pods, PVCs          []Object
	TLS, Operators      []Object
	TLSErr, OpErr       error
	Events              []Object
	NodeUsage, PodUsage map[string]Usage
	AllPods             bool
	Now                 time.Time
}

func (c Client) ServerVersion(kubeconfig, context string) string {
	args := append([]string{"get", "--raw", "/version", "--request-timeout=" + InfoTimeout.String()}, targetArgs(kubeconfig, context)...)
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: args})
	return parseRawVersion(res.Stdout)
}

func (c Client) Readyz(kubeconfig, context string) Readyz {
	args := append([]string{"get", "--raw", "/readyz", "--request-timeout=" + InfoTimeout.String()}, targetArgs(kubeconfig, context)...)
	res := c.Run.Run(shell.Request{Name: "kubectl", Args: args})
	out := strings.TrimSpace(string(res.Stdout))
	text := out + "\n" + string(res.Stderr)
	if res.Err != nil {
		text += "\n" + res.Err.Error()
	}
	if isForbiddenText(text) {
		return Readyz{}
	}
	if strings.EqualFold(out, "ok") && res.Err == nil {
		return Readyz{OK: true, Known: true}
	}
	if res.Err != nil && !httpAnswered(res) && out == "" {
		return Readyz{}
	}
	detail := firstErrLine(out)
	if detail == "" {
		detail = firstErrLine(string(res.Stderr))
	}
	return Readyz{OK: false, Known: true, Detail: detail}
}

func (c Client) PulseHealth(kubeconfig, context, namespace string, objs, events, cluster []Object, podUsage map[string]Usage, at time.Time) ClusterPulse {
	if at.IsZero() {
		at = time.Now()
	}
	in := ClusterPulseIn{
		Version:  c.ServerVersion(kubeconfig, context),
		Readyz:   c.Readyz(kubeconfig, context),
		PodUsage: podUsage,
		AllPods:  namespace == "",
		Now:      at,
		Events:   events,
	}
	for _, o := range cluster {
		switch o.Str("kind") {
		case "Node":
			in.Nodes = append(in.Nodes, o)
		case "Namespace":
			in.Namespaces = append(in.Namespaces, o)
		}
	}
	for _, o := range objs {
		switch o.Str("kind") {
		case "Pod":
			in.Pods = append(in.Pods, o)
		case "PersistentVolumeClaim":
			in.PVCs = append(in.PVCs, o)
		}
	}
	if namespace != "" {
		if ev, err := c.WarningEvents(kubeconfig, context, ""); err == nil {
			in.Events = ev
		}
		if pvcs, err := c.listMany(kubeconfig, context, "", "persistentvolumeclaims", ""); err == nil {
			in.PVCs = pvcs
		} else if isForbiddenText(err.Error()) {
			in.PVCs = nil
		}
	}
	var tlsErr, opErr error
	in.TLS, tlsErr = c.listMany(kubeconfig, context, "", "secrets", "type=kubernetes.io/tls")
	in.TLSErr = tlsErr
	if tlsErr == nil && in.TLS == nil {
		in.TLS = []Object{}
	}
	in.Operators, opErr = c.listMany(kubeconfig, context, "", "clusteroperators", "")
	in.OpErr = opErr
	if opErr == nil && in.Operators == nil {
		in.Operators = []Object{}
	}
	if nu, err := c.TopNodes(kubeconfig, context); err == nil {
		in.NodeUsage = nu
	}
	return BuildClusterPulse(in)
}

func BuildClusterPulse(in ClusterPulseIn) ClusterPulse {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	p := ClusterPulse{Fetched: true, Version: strings.TrimSpace(in.Version), At: now}
	p.Readyz, p.ReadyzKnown, p.ReadyzDetail = in.Readyz.OK, in.Readyz.Known, in.Readyz.Detail

	since := time.Time{}
	for _, o := range in.Nodes {
		p.NodesKnown = true
		p.Nodes++
		created := o.Metadata.CreationTimestamp
		if !created.IsZero() && (since.IsZero() || created.Before(since)) {
			since = created
		}
		if o.condition("Ready") != "True" {
			p.NodeNotReady++
			p.NotReadyNames = append(p.NotReadyNames, o.Metadata.Name)
		} else {
			p.NodeReady++
		}
		if nodePressured(o) {
			p.NodePressure++
			p.PressureNames = append(p.PressureNames, o.Metadata.Name)
		}
		if v, ok := ParseCPU(o.Str("status", "allocatable", "cpu")); ok && v > 0 {
			p.CPUAlloc += v
			p.AllocKnown = true
		}
		if v, ok := ParseMem(o.Str("status", "allocatable", "memory")); ok && v > 0 {
			p.MemAlloc += v
		}
	}
	for _, o := range in.Namespaces {
		if o.Metadata.Name != "kube-system" {
			continue
		}
		created := o.Metadata.CreationTimestamp
		if !created.IsZero() && (since.IsZero() || created.Before(since)) {
			since = created
		}
	}
	p.Since = since

	reqCPU, reqMem := 0.0, 0.0
	reqOK := in.AllPods && len(in.Pods) > 0
	if in.AllPods {
		for _, o := range in.Pods {
			if o.Status.Phase == "Succeeded" || o.Status.Phase == "Failed" {
				continue
			}
			cpu, mem := podRequests(o)
			if v, err := strconv.ParseFloat(cpu, 64); err == nil && v > 0 {
				reqCPU += v
			}
			if v, err := strconv.ParseFloat(mem, 64); err == nil && v > 0 {
				reqMem += v
			}
		}
		if reqCPU > 0 || reqMem > 0 {
			p.ReqKnown = true
			p.CPUReq, p.MemReq = reqCPU, reqMem
		} else if reqOK {
			p.ReqKnown = true
		}
	}

	usedCPU, usedMem := 0.0, 0.0
	if len(in.NodeUsage) > 0 {
		p.Metrics, p.UsageKnown = true, true
		for _, u := range in.NodeUsage {
			if v, ok := ParseCPU(u.CPU); ok {
				usedCPU += v
			}
			if v, ok := ParseMem(u.Mem); ok {
				usedMem += v
			}
		}
	} else if in.AllPods && len(in.PodUsage) > 0 {
		p.Metrics, p.UsageKnown = true, true
		for _, u := range in.PodUsage {
			if v, ok := ParseCPU(u.CPU); ok {
				usedCPU += v
			}
			if v, ok := ParseMem(u.Mem); ok {
				usedMem += v
			}
		}
	}
	p.CPUUsed, p.MemUsed = usedCPU, usedMem
	if p.AllocKnown {
		p.CPUOver = p.ReqKnown && p.CPUReq > p.CPUAlloc && p.CPUAlloc > 0
		p.MemOver = p.ReqKnown && p.MemReq > p.MemAlloc && p.MemAlloc > 0
	}

	cutoff := now.Add(-pulseWarnWindow)
	if in.Events != nil {
		p.WarnKnown = true
	}
	reasonN := map[string]int{}
	restartN := map[string]int{}
	warnN := map[string]int{}
	for _, e := range in.Events {
		at := eventTime(e)
		if at.IsZero() || at.Before(cutoff) {
			continue
		}
		n := e.IntOr(1, "count")
		p.WarnHour += n
		if r := e.Str("reason"); r != "" {
			reasonN[r] += n
		}
		if ref := objRef(e); ref != "" {
			warnN[ref] += n
		}
		if restartReason(e.Str("reason")) {
			ref := involvedRef(e)
			restartN[ref] += n
		}
	}
	p.WarnTop = topKey(reasonN)
	p.WarnNames = keysByCountDesc(warnN)

	if in.AllPods {
		p.RestartsKnown = true
		byPod := map[string]int{}
		for _, o := range in.Pods {
			n := recentRestarts(o, cutoff)
			if n == 0 {
				continue
			}
			p.RestartsHour += n
			byPod[objRef(o)] += n
		}
		p.RestartNames = keysByCountDesc(byPod)
		p.RestartWorst = firstKey(p.RestartNames)
	} else if in.Events != nil {
		p.RestartsKnown = true
		for _, n := range restartN {
			p.RestartsHour += n
		}
		p.RestartNames = keysByCountDesc(restartN)
		p.RestartWorst = firstKey(p.RestartNames)
	}

	if in.PVCs != nil {
		p.PVCKnown = true
	}
	for _, o := range in.PVCs {
		switch o.Str("status", "phase") {
		case "Pending":
			p.PVCPending++
			p.PVCNames = append(p.PVCNames, objRef(o))
		case "Lost":
			p.PVCLost++
			p.PVCNames = append(p.PVCNames, objRef(o))
		}
	}

	switch {
	case in.TLSErr != nil:
	case in.TLS == nil:
	default:
		p.TLSKnown = true
		deadline := now.Add(time.Duration(CertSoonDays) * 24 * time.Hour)
		type soon struct {
			ref string
			exp time.Time
		}
		var soonest []soon
		for _, o := range in.TLS {
			if exp, ok := secretExpiresBy(o, deadline); ok {
				p.TLSExpiring++
				soonest = append(soonest, soon{ref: objRef(o), exp: exp})
			}
		}
		sort.SliceStable(soonest, func(i, j int) bool { return soonest[i].exp.Before(soonest[j].exp) })
		for _, s := range soonest {
			p.TLSNames = append(p.TLSNames, s.ref)
		}
		if len(soonest) > 0 {
			p.TLSCaption = certSoonLabel(soonest[0].exp, now) + " " + soonest[0].ref
		}
	}

	switch {
	case in.OpErr != nil && isForbiddenText(in.OpErr.Error()):
		p.Operators, p.OpKnown = true, false
	case in.OpErr != nil && isMissingResource(in.OpErr):
	case in.OpErr != nil:
	default:
		if len(in.Operators) == 0 {
			break
		}
		p.Operators, p.OpKnown = true, true
		for _, o := range in.Operators {
			bad := false
			if o.condition("Degraded") == "True" {
				p.OpDegraded++
				bad = true
			}
			if o.condition("Progressing") == "True" {
				p.OpProgressing++
				bad = true
			}
			if bad {
				p.OpNames = append(p.OpNames, o.Metadata.Name)
			}
		}
	}
	return p
}

func (p ClusterPulse) Tiles() []PulseTile {
	if !p.Fetched {
		return nil
	}
	var tiles []PulseTile
	ver := PulseTile{ID: "version", Label: "version", Kind: "nodes", Stage: "res"}
	if p.Version == "" {
		ver.Unknown, ver.Text = true, "-"
	} else {
		ver.Text = p.Version
		ver.Healthy, ver.Total = 1, 1
	}
	tiles = append(tiles, ver)
	if !p.Since.IsZero() {
		age := PulseTile{ID: "age", Label: "age", Kind: "nodes", Stage: "res"}
		age.Text = AgeAt(p.Since, p.atOrNow())
		age.Healthy, age.Total = 1, 1
		tiles = append(tiles, age)
	}

	nodes := PulseTile{ID: "nodes", Label: "Nodes", Kind: "nodes", Stage: "res", Main: p.NodeReady, Healthy: p.NodeReady, Total: p.Nodes, Fail: p.NodeNotReady + p.NodePressure, Names: append(append([]string{}, p.NotReadyNames...), p.PressureNames...)}
	if !p.NodesKnown {
		nodes.Unknown, nodes.Text = true, "-"
		nodes.Main, nodes.Healthy, nodes.Total, nodes.Fail = 0, 0, 0, 0
	} else {
		switch {
		case p.NodePressure > 0 && p.NodeNotReady == 0:
			nodes.Caption = "pressure"
			nodes.Alert = true
		case p.NodeNotReady > 0:
			nodes.Caption = "NotReady"
			nodes.Alert = true
		}
		if p.NodePressure > 0 && len(p.PressureNames) > 0 {
			nodes.Caption = "pressure " + p.PressureNames[0]
		}
	}
	tiles = append(tiles, nodes)

	tiles = append(tiles, resourceTile("cpu", "CPU", p.CPUUsed, p.CPUReq, p.CPUAlloc, p.CPUOver, p.UsageKnown, p.ReqKnown, p.AllocKnown, true))
	tiles = append(tiles, resourceTile("ram", "Memory", p.MemUsed, p.MemReq, p.MemAlloc, p.MemOver, p.UsageKnown, p.ReqKnown, p.AllocKnown, false))

	ev := PulseTile{ID: "events", Label: "warnings 1h", Kind: "events", Stage: "res", Main: p.WarnHour, Caption: p.WarnTop, Names: append([]string{}, p.WarnNames...)}
	if !p.WarnKnown {
		ev.Unknown, ev.Text = true, "-"
		ev.Names = nil
	} else {
		ev.Total = p.WarnHour
		if p.WarnHour > 0 {
			ev.Alert = true
		} else {
			ev.Healthy = 1
			ev.Total = 1
		}
	}
	tiles = append(tiles, ev)

	rst := PulseTile{ID: "restarts", Label: "restarts 1h", Kind: "pods", Stage: "workpods", Main: p.RestartsHour, Caption: p.RestartWorst, Names: append([]string{}, p.RestartNames...)}
	if !p.RestartsKnown {
		rst.Unknown, rst.Text = true, "-"
		rst.Main = 0
	} else {
		rst.Total = p.RestartsHour
		if p.RestartsHour > 0 {
			rst.Fail, rst.Alert = p.RestartsHour, true
		} else {
			rst.Healthy, rst.Total = 1, 1
		}
	}
	tiles = append(tiles, rst)

	issues := p.PVCPending + p.PVCLost
	pvc := PulseTile{ID: "pvcissues", Label: "pvc issues", Kind: "persistentvolumeclaims", Stage: "res", Main: issues, Fail: issues, Names: p.PVCNames}
	if !p.PVCKnown {
		pvc.Unknown, pvc.Text = true, "-"
		pvc.Main, pvc.Fail = 0, 0
	} else if issues > 0 {
		pvc.Alert, pvc.Total = true, issues
		if p.PVCLost > 0 {
			pvc.Caption = "Lost"
		} else {
			pvc.Caption = "Pending"
		}
	} else {
		pvc.Healthy, pvc.Total = 1, 1
	}
	tiles = append(tiles, pvc)

	tls := PulseTile{ID: "tls", Label: "tls expiry < " + fmt.Sprint(CertSoonDays) + "d", Kind: "secrets", Stage: "res", Main: p.TLSExpiring, Names: p.TLSNames}
	if !p.TLSKnown {
		tls.Unknown, tls.Text = true, "-"
		tls.Main = 0
	} else if p.TLSExpiring > 0 {
		tls.Alert, tls.Total = true, p.TLSExpiring
		tls.Caption = p.TLSCaption
		if tls.Caption == "" {
			tls.Caption = "expiring"
		}
	} else {
		tls.Healthy, tls.Total = 1, 1
	}
	tiles = append(tiles, tls)

	api := PulseTile{ID: "api", Label: "API"}
	switch {
	case !p.ReadyzKnown:
		api.Unknown, api.Text = true, "unknown"
	case p.Readyz:
		api.Text, api.Healthy, api.Total, api.Caption = "healthy", 1, 1, p.ReadyzDetail
	default:
		api.Text, api.Fail, api.Total, api.Alert, api.Caption = "unhealthy", 1, 1, true, p.ReadyzDetail
	}
	tiles = append(tiles, api)

	if p.Operators {
		op := PulseTile{ID: "operators", Label: "Operators", Kind: "clusteroperators", Stage: "res", Main: p.OpDegraded + p.OpProgressing, Fail: p.OpDegraded + p.OpProgressing, Names: p.OpNames}
		if !p.OpKnown {
			op.Unknown, op.Text = true, "-"
			op.Main, op.Fail = 0, 0
		} else if op.Fail > 0 {
			op.Alert, op.Total = true, op.Fail
			if p.OpDegraded > 0 {
				op.Caption = "Degraded"
			} else {
				op.Caption = "Progressing"
			}
			if len(p.OpNames) > 0 {
				op.Caption = p.OpNames[0]
			}
		} else {
			op.Healthy, op.Total = 1, 1
		}
		tiles = append(tiles, op)
	}
	return tiles
}

func resourceTile(id, label string, used, req, alloc float64, over, usage, requests, allocOK, cpu bool) PulseTile {
	t := PulseTile{ID: id, Label: label, Kind: "nodes", Stage: "res"}
	if !usage && !requests && !allocOK {
		t.Unknown, t.Text = true, "-"
		return t
	}
	of := alloc
	if of <= 0 {
		of = req
	}
	if of > 0 && used >= 0 && usage {
		t.Main = int(used/of*100 + 0.5)
		t.Healthy, t.Total = t.Main, 100
		if t.Main > 100 {
			t.Healthy = 100
		}
		t.Text = fmt.Sprintf("%d%%", t.Main)
		t.Caption = qty(used, cpu) + " used"
		if requests && req > 0 {
			t.Caption = qty(used, cpu) + " / " + qty(req, cpu) + " req"
		} else if allocOK && alloc > 0 {
			t.Caption = qty(used, cpu) + " / " + qty(alloc, cpu)
		}
	} else if requests && req > 0 && allocOK && alloc > 0 {
		t.Main = int(req/alloc*100 + 0.5)
		t.Healthy, t.Total = t.Main, 100
		t.Text = fmt.Sprintf("%d%%", t.Main)
		t.Caption = qty(req, cpu) + " req"
	} else if requests && req > 0 {
		t.Caption = qty(req, cpu) + " req"
		t.Text = qty(req, cpu)
		t.Healthy, t.Total = 1, 1
	} else {
		t.Unknown, t.Text = true, "-"
		return t
	}
	if over {
		t.Alert = true
		t.Caption = "over " + t.Caption
		if t.Main >= 100 {
			t.Fail = 1
		}
	} else if usage && alloc > 0 && used > alloc {
		t.Alert, t.Fail = true, 1
	} else if t.Main >= 90 {
		t.Alert = true
	}
	return t
}

func qty(v float64, cpu bool) string {
	if cpu {
		if v < 1000 {
			return fmt.Sprintf("%.0fm", v)
		}
		s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v/1000), "0"), ".")
		return s
	}
	const mi = 1024 * 1024
	if v >= 1024*mi {
		s := strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", v/(1024*mi)), "0"), ".")
		return s + "Gi"
	}
	return fmt.Sprintf("%.0fMi", v/mi)
}

func nodePressured(o Object) bool {
	for _, typ := range []string{"MemoryPressure", "DiskPressure", "PIDPressure", "NetworkUnavailable"} {
		if o.condition(typ) == "True" {
			return true
		}
	}
	return false
}

func recentRestarts(o Object, since time.Time) int {
	n := 0
	for _, c := range o.Status.ContainerStatuses {
		if lt := c.LastState.Terminated; lt != nil && !lt.FinishedAt.IsZero() && !lt.FinishedAt.Before(since) {
			n++
		}
	}
	return n
}

func restartReason(reason string) bool {
	switch reason {
	case "BackOff", "Killing", "Failed", "CrashLoopBackOff", "Unhealthy":
		return true
	}
	return false
}

func involvedRef(o Object) string {
	ns := o.Str("involvedObject", "namespace")
	name := o.Str("involvedObject", "name")
	if ns != "" && name != "" {
		return ns + "/" + name
	}
	return name
}

func topKey(n map[string]int) string {
	return firstKey(keysByCountDesc(n))
}

func firstKey(names []string) string {
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func keysByCountDesc(n map[string]int) []string {
	type kv struct {
		k string
		v int
	}
	var out []kv
	for k, v := range n {
		if k == "" {
			continue
		}
		out = append(out, kv{k, v})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].v != out[j].v {
			return out[i].v > out[j].v
		}
		return out[i].k < out[j].k
	})
	names := make([]string, len(out))
	for i, x := range out {
		names[i] = x.k
	}
	return names
}

func certSoonLabel(exp, now time.Time) string {
	if exp.IsZero() {
		return ""
	}
	d := exp.Sub(now)
	if d <= 24*time.Hour {
		return "today"
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

func secretExpiresBy(o Object, deadline time.Time) (time.Time, bool) {
	raw := secretBytes(o, "tls.crt")
	if len(raw) == 0 {
		return time.Time{}, false
	}
	entries, _ := certEntries(raw)
	if len(entries) == 0 || entries[0].cert == nil {
		return time.Time{}, false
	}
	n := entries[0].cert.NotAfter
	return n, !n.After(deadline)
}

func secretBytes(o Object, key string) []byte {
	raw, ok := o.Data[key]
	if !ok {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}
	if b, err := base64.StdEncoding.DecodeString(s); err == nil {
		return b
	}
	return []byte(s)
}

func (p ClusterPulse) atOrNow() time.Time {
	if p.At.IsZero() {
		return time.Now()
	}
	return p.At
}

func isForbiddenText(s string) bool {
	l := strings.ToLower(s)
	return strings.Contains(l, "forbidden") || strings.Contains(l, "(403)")
}

func isMissingResource(err error) bool {
	if err == nil {
		return false
	}
	l := strings.ToLower(err.Error())
	if MissingAPI("clusteroperators", err.Error()) != "" {
		return true
	}
	for _, s := range []string{
		"doesn't have a resource type",
		"does not have a resource type",
		"the server could not find the requested resource",
		"no matches for kind",
		"could not find the requested resource",
	} {
		if strings.Contains(l, s) {
			return true
		}
	}
	return false
}

func firstErrLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}
