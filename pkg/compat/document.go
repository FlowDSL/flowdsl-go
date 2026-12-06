package compat

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/flowdsl/flowdsl-go/pkg/revision"
	"github.com/flowdsl/flowdsl-go/pkg/semver"
)

// Revision is one side of a comparison.
type Revision struct {
	// Document is the FlowDSL document decoded to plain values
	// (revision.ParseJSON).
	Document map[string]any
	// Lock is the revision's lock. Nil means no lock (treated as empty).
	Lock *revision.Lock
	// Snapshots maps a lock schema name ("openapi", "openapi:billing") to the
	// snapshot document, so consumed messages can be compared by content.
	// Without it, a changed snapshot digest is classified as breaking.
	Snapshots map[string]any
	// Interfaces maps a lock sub-flow name to the child's interface at the
	// pinned revision, so a child move can be compared by content. Without
	// it, a changed interface digest is classified as breaking.
	Interfaces map[string]*revision.Interface
}

// Extension adds profile rules. Claims returns path patterns (JSON Pointer,
// "*" matches one segment, a pattern matches every path below it) that the
// generic pass must leave to the extension. Paths inside a flow's nodes use
// the logical form /flows/{flow}/nodes/{node}/…, whether the node is
// written inline or as a $ref to components.
type Extension interface {
	Claims() []string
	Compare(old, new *Revision, r *Report) error
}

// Options tunes Compare.
type Options struct {
	// OutputsAreContract treats the packets a flow ends with as produced
	// (the flow is called as a sub-flow). Otherwise they are internal.
	// Nodes of kind "publish" are always produced.
	OutputsAreContract bool
	// Extensions add profile rules.
	Extensions []Extension
}

// Compare classifies the change from old to new.
func Compare(old, new Revision, opts Options) (*Report, error) {
	if old.Document == nil || new.Document == nil {
		return nil, errors.New("compat: both documents are required")
	}
	c := &comparer{old: &old, new: &new, opts: opts, r: newReport(), usage: map[string]Direction{}}
	c.ro = revision.Resolver{Doc: old.Document, External: snapshotResolver(&old)}
	c.rn = revision.Resolver{Doc: new.Document, External: snapshotResolver(&new)}
	for _, e := range opts.Extensions {
		for _, p := range e.Claims() {
			c.extClaims = append(c.extClaims, splitPath(p))
		}
	}
	for _, p := range []string{"/flowdsl", "/info/version", "/flows", "/components/nodes", "/components/packets", "/components/events", "/components/schemas"} {
		c.builtinClaims = append(c.builtinClaims, splitPath(p))
	}

	if err := c.computeUsage(); err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(old.Document["flowdsl"], new.Document["flowdsl"]) {
		c.r.Add(Change{Kind: KindOther, Class: Minor, Path: "/flowdsl", Detail: fmt.Sprintf("FlowDSL version %v -> %v", old.Document["flowdsl"], new.Document["flowdsl"])})
	}
	if err := c.compareFlows(); err != nil {
		return nil, err
	}
	if err := c.compareComponents(); err != nil {
		return nil, err
	}
	c.compareUnusedNodes()
	c.compareLock()
	for _, e := range opts.Extensions {
		if err := e.Compare(c.old, c.new, c.r); err != nil {
			return nil, err
		}
	}
	c.walk("", old.Document, new.Document, true, true, true)
	c.r.finish()
	return c.r, nil
}

type comparer struct {
	old, new      *Revision
	ro, rn        revision.Resolver
	opts          Options
	r             *Report
	usage         map[string]Direction // "#/components/packets/X" -> who uses it
	extClaims     [][]string
	builtinClaims [][]string
}

// ---- claims and the generic walk ----

func splitPath(p string) []string {
	p = strings.TrimPrefix(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

func matches(patterns [][]string, path string) bool {
	segs := splitPath(path)
	for _, pat := range patterns {
		if len(segs) < len(pat) {
			continue
		}
		ok := true
		for i, s := range pat {
			if s != "*" && s != segs[i] {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func (c *comparer) claimed(path string, builtin bool) bool {
	if matches(c.extClaims, path) {
		return true
	}
	return builtin && matches(c.builtinClaims, path)
}

var copyKeys = map[string]bool{
	"title": true, "summary": true, "description": true, "tags": true, "x-ui": true,
	"contact": true, "license": true, "termsOfService": true, "examples": true,
}

// walk reports every difference under path that no rule claimed: copy keys
// as patch, everything else as minor.
func (c *comparer) walk(path string, o, n any, oHas, nHas, builtin bool) {
	if path != "" && c.claimed(path, builtin) {
		return
	}
	if oHas == nHas && reflect.DeepEqual(o, n) {
		return
	}
	om, ok1 := o.(map[string]any)
	nm, ok2 := n.(map[string]any)
	if oHas && nHas && ok1 && ok2 {
		for _, k := range unionKeys(om, nm) {
			ov, oh := om[k]
			nv, nh := nm[k]
			c.walk(path+"/"+escape(k), ov, nv, oh, nh, builtin)
		}
		return
	}
	verb := "changed"
	switch {
	case !oHas:
		verb = "added"
	case !nHas:
		verb = "removed"
	}
	for _, s := range splitPath(path) {
		if copyKeys[s] {
			c.r.Add(Change{Kind: KindCopy, Class: Patch, Path: path, Detail: verb})
			return
		}
	}
	c.r.Add(Change{Kind: KindOther, Class: Minor, Path: path, Detail: verb + " (no specific rule)"})
}

// ---- usage: who depends on each named packet, event or schema ----

func (c *comparer) computeUsage() error {
	for _, side := range []struct {
		rev *Revision
		res revision.Resolver
	}{{c.old, c.ro}, {c.new, c.rn}} {
		flows, _ := side.rev.Document["flows"].(map[string]any)
		for _, fid := range sortedKeys(flows) {
			flow, _ := flows[fid].(map[string]any)
			eps, _ := flow["entrypoints"].([]any)
			for _, ep := range eps {
				if em, ok := ep.(map[string]any); ok {
					c.mark(side.res, em["message"], Accepted, map[string]bool{})
				}
			}
			nodes, _ := flow["nodes"].(map[string]any)
			for _, id := range sortedKeys(nodes) {
				def, err := side.res.Deref(nodes[id])
				if err != nil {
					return fmt.Errorf("compat: flow %q node %q: %w", fid, id, err)
				}
				nd, _ := def.(map[string]any)
				for _, out := range []bool{false, true} {
					d := c.portDir(flow, id, nd, out)
					key := "inputs"
					if out {
						key = "outputs"
					}
					ports, _ := nd[key].([]any)
					for _, p := range ports {
						if pm, ok := p.(map[string]any); ok {
							c.mark(side.res, pm["message"], d, map[string]bool{})
						}
					}
				}
			}
		}
	}
	return nil
}

// portDir is the direction of a node's input or output ports.
func (c *comparer) portDir(flow map[string]any, id string, node map[string]any, output bool) Direction {
	if k, _ := node["kind"].(string); k == "publish" {
		return Produced
	}
	if c.opts.OutputsAreContract && isSink(flow, id) {
		outs, _ := node["outputs"].([]any)
		if output || len(outs) == 0 {
			return Produced
		}
	}
	return Internal
}

func isSink(flow map[string]any, id string) bool {
	for _, s := range revision.SinkNodes(flow) {
		if s == id {
			return true
		}
	}
	return false
}

// mark records direction d on the packet a message reference points to and
// on everything that packet references.
func (c *comparer) mark(res revision.Resolver, msg any, d Direction, seen map[string]bool) {
	m, ok := msg.(map[string]any)
	if !ok {
		return
	}
	if ref, ok := m["$ref"].(string); ok {
		c.markRef(res, ref, d, seen)
		return
	}
	if s, ok := m["schema"]; ok {
		c.markNested(res, s, d, seen)
	}
}

func (c *comparer) markRef(res revision.Resolver, ref string, d Direction, seen map[string]bool) {
	if !revision.IsLocalRef(ref) {
		return
	}
	c.usage[ref] |= d
	if seen[ref] {
		return
	}
	seen[ref] = true
	target, err := res.Pointer(ref)
	if err != nil {
		return
	}
	if strings.HasPrefix(ref, "#/components/events/") {
		if ev, ok := target.(map[string]any); ok {
			c.mark(res, ev["payload"], d, seen)
		}
		return
	}
	c.markNested(res, target, d, seen)
}

func (c *comparer) markNested(res revision.Resolver, v any, d Direction, seen map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		if ref, ok := t["$ref"].(string); ok {
			c.markRef(res, ref, d, seen)
		}
		for _, k := range sortedKeys(t) {
			if k != "$ref" {
				c.markNested(res, t[k], d, seen)
			}
		}
	case []any:
		for _, e := range t {
			c.markNested(res, e, d, seen)
		}
	}
}

// ---- flows ----

func (c *comparer) compareFlows() error {
	of, _ := c.old.Document["flows"].(map[string]any)
	nf, _ := c.new.Document["flows"].(map[string]any)
	for _, fid := range unionKeys(of, nf) {
		path := "/flows/" + escape(fid)
		o, oHas := of[fid].(map[string]any)
		n, nHas := nf[fid].(map[string]any)
		switch {
		case !nHas:
			c.r.Add(Change{Kind: KindEntrypoint, Class: Breaking, Path: path, Detail: "flow removed"})
			continue
		case !oHas:
			c.r.Add(Change{Kind: KindEntrypoint, Class: Breaking, Path: path, Detail: "flow added"})
			continue
		}
		c.compareEntrypoints(path, o, n)
		if err := c.compareNodes(path, o, n); err != nil {
			return err
		}
		c.compareEdges(path, o, n)
		if !reflect.DeepEqual(o["defaults"], n["defaults"]) {
			c.r.Add(Change{Kind: KindPolicy, Class: Patch, Path: path + "/defaults", Detail: "flow defaults changed"})
		}
		if c.opts.OutputsAreContract {
			os, ns := revision.SinkNodes(o), revision.SinkNodes(n)
			if !reflect.DeepEqual(os, ns) {
				c.r.Add(Change{Kind: KindFlowOutputs, Class: Breaking, Path: path, Detail: fmt.Sprintf("flow ends at %v, was %v", ns, os)})
			}
		}
		for _, k := range unionKeys(o, n) {
			switch k {
			case "entrypoints", "nodes", "edges", "defaults":
				continue
			}
			ov, oh := o[k]
			nv, nh := n[k]
			c.walk(path+"/"+escape(k), ov, nv, oh, nh, false)
		}
	}
	return nil
}

func (c *comparer) compareEntrypoints(path string, o, n map[string]any) {
	oe, _ := o["entrypoints"].([]any)
	ne, _ := n["entrypoints"].([]any)
	for i := 0; i < len(oe) || i < len(ne); i++ {
		p := path + "/entrypoints/" + strconv.Itoa(i)
		switch {
		case i >= len(ne):
			c.r.Add(Change{Kind: KindEntrypoint, Class: Breaking, Path: p, Detail: "entrypoint removed"})
			continue
		case i >= len(oe):
			c.r.Add(Change{Kind: KindEntrypoint, Class: Breaking, Path: p, Detail: "entrypoint added"})
			continue
		}
		om, _ := oe[i].(map[string]any)
		nm, _ := ne[i].(map[string]any)
		c.compareMessage(p+"/message", om["message"], nm["message"], Accepted)
		if !reflect.DeepEqual(om["filter"], nm["filter"]) {
			c.r.Add(Change{Kind: KindEntrypoint, Class: Minor, Path: p + "/filter", Detail: "entrypoint filter changed"})
		}
		for _, k := range unionKeys(om, nm) {
			if k == "message" || k == "filter" {
				continue
			}
			ov, oh := om[k]
			nv, nh := nm[k]
			c.walk(p+"/"+escape(k), ov, nv, oh, nh, false)
		}
	}
}

func (c *comparer) compareNodes(path string, of, nf map[string]any) error {
	on, _ := of["nodes"].(map[string]any)
	nn, _ := nf["nodes"].(map[string]any)
	for _, id := range unionKeys(on, nn) {
		p := path + "/nodes/" + escape(id)
		ov, oHas := on[id]
		nv, nHas := nn[id]
		switch {
		case !nHas:
			c.r.Add(Change{Kind: KindNodeRemoved, Class: Breaking, Path: p, Detail: "node " + id + " removed"})
			continue
		case !oHas:
			c.r.Add(Change{Kind: KindNodeAdded, Class: Minor, Path: p, Detail: "node " + id + " added"})
			continue
		}
		od, err := c.ro.Deref(ov)
		if err != nil {
			return fmt.Errorf("compat: old %s: %w", p, err)
		}
		nd, err := c.rn.Deref(nv)
		if err != nil {
			return fmt.Errorf("compat: new %s: %w", p, err)
		}
		o, _ := od.(map[string]any)
		n, _ := nd.(map[string]any)
		c.compareNode(p, of, nf, id, o, n)
	}
	return nil
}

func (c *comparer) compareNode(p string, of, nf map[string]any, id string, o, n map[string]any) {
	if reflect.DeepEqual(o, n) {
		return
	}
	for _, k := range unionKeys(o, n) {
		kp := p + "/" + escape(k)
		if c.claimed(kp, false) {
			continue
		}
		ov, oh := o[k]
		nv, nh := n[k]
		if oh == nh && reflect.DeepEqual(ov, nv) {
			continue
		}
		switch k {
		case "operationId":
			c.r.Add(Change{Kind: KindNodeRenamed, Class: Breaking, Path: kp, Detail: fmt.Sprintf("operationId %v -> %v", ov, nv)})
		case "kind", "runtime":
			c.r.Add(Change{Kind: KindNode, Class: Minor, Path: kp, Detail: k + " changed"})
		case "idempotency":
			c.r.Add(Change{Kind: KindNode, Class: Minor, Path: kp, Detail: "idempotency changed"})
		case "execution":
			c.r.Add(Change{Kind: KindPolicy, Class: Patch, Path: kp, Detail: "execution settings changed"})
		case "inputs", "outputs":
			out := k == "outputs"
			d := c.portDir(of, id, o, out) | c.portDir(nf, id, n, out)
			c.comparePorts(kp, ov, nv, d)
		default:
			c.walk(kp, ov, nv, oh, nh, false)
		}
	}
}

func (c *comparer) comparePorts(path string, ov, nv any, d Direction) {
	op, _ := ov.([]any)
	np, _ := nv.([]any)
	contract := d&(Accepted|Produced) != 0
	for i := 0; i < len(op) || i < len(np); i++ {
		p := path + "/" + strconv.Itoa(i)
		cls := Minor
		if contract {
			cls = Breaking
		}
		switch {
		case i >= len(np):
			c.r.Add(Change{Kind: KindNode, Class: cls, Path: p, Detail: "port removed" + dirNote(d)})
			continue
		case i >= len(op):
			c.r.Add(Change{Kind: KindNode, Class: cls, Path: p, Detail: "port added" + dirNote(d)})
			continue
		}
		om, _ := op[i].(map[string]any)
		nm, _ := np[i].(map[string]any)
		c.compareMessage(p+"/message", om["message"], nm["message"], d)
		if !reflect.DeepEqual(om["name"], nm["name"]) {
			c.r.Add(Change{Kind: KindNode, Class: cls, Path: p + "/name", Detail: fmt.Sprintf("port name %v -> %v", om["name"], nm["name"])})
		}
		for _, k := range unionKeys(om, nm) {
			if k == "message" || k == "name" {
				continue
			}
			ovv, oh := om[k]
			nvv, nh := nm[k]
			c.walk(p+"/"+escape(k), ovv, nvv, oh, nh, false)
		}
	}
}

// compareMessage compares two MessageRefs used in direction d. Equal local
// references are skipped: the named target is compared in components.
func (c *comparer) compareMessage(path string, om, nm any, d Direction) {
	oref, oIsRef := revision.RefOf(om)
	if reflect.DeepEqual(om, nm) {
		if om == nil || (oIsRef && revision.IsLocalRef(oref)) || !oIsRef {
			return
		}
		// The same external reference: compare by snapshot content.
	}
	os, oerr := c.ro.Message(orEmpty(om))
	ns, nerr := c.rn.Message(orEmpty(nm))
	if oerr != nil || nerr != nil {
		if reflect.DeepEqual(om, nm) && !c.snapshotChanged(oref) {
			return
		}
		err := oerr
		if err == nil {
			err = nerr
		}
		c.r.Add(Change{Kind: KindSchemaConsumed, Class: Breaking, Path: path, Detail: "cannot compare message: " + err.Error()})
		return
	}
	before := len(c.r.Changes)
	CompareSchema(c.r, KindPacketSchema, path, os, ns, d)
	if len(c.r.Changes) == before && !reflect.DeepEqual(om, nm) {
		c.r.Add(Change{Kind: KindPacketSchema, Class: Patch, Path: path, Detail: "message reference changed, same schema"})
	}
}

func orEmpty(m any) any {
	if m == nil {
		return map[string]any{"schema": map[string]any{}}
	}
	return m
}

// snapshotChanged reports whether the lock digest of the snapshot an
// external reference names differs between the two revisions.
func (c *comparer) snapshotChanged(ref string) bool {
	name, _ := splitExternal(ref)
	var o, n revision.SchemaSnapshot
	var oh, nh bool
	if c.old.Lock != nil {
		o, oh = c.old.Lock.Schema(name)
	}
	if c.new.Lock != nil {
		n, nh = c.new.Lock.Schema(name)
	}
	return oh != nh || o.Digest != n.Digest
}

func (c *comparer) compareEdges(path string, of, nf map[string]any) {
	key := func(list []any) map[string]map[string]any {
		out := map[string]map[string]any{}
		count := map[string]int{}
		for _, e := range list {
			em, _ := e.(map[string]any)
			base := fmt.Sprintf("%v->%v", em["from"], em["to"])
			k := base + "#" + strconv.Itoa(count[base])
			count[base]++
			out[k] = em
		}
		return out
	}
	oe, _ := of["edges"].([]any)
	ne, _ := nf["edges"].([]any)
	om, nm := key(oe), key(ne)
	keys := map[string]bool{}
	for k := range om {
		keys[k] = true
	}
	for k := range nm {
		keys[k] = true
	}
	var sorted []string
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	for _, k := range sorted {
		p := path + "/edges/" + escape(k)
		o, oh := om[k]
		n, nh := nm[k]
		switch {
		case !nh:
			c.r.Add(Change{Kind: KindEdge, Class: Minor, Path: p, Detail: "edge removed"})
			continue
		case !oh:
			c.r.Add(Change{Kind: KindEdge, Class: Minor, Path: p, Detail: "edge added"})
			continue
		}
		for _, f := range unionKeys(o, n) {
			ov, ofh := o[f]
			nv, nfh := n[f]
			if ofh == nfh && reflect.DeepEqual(ov, nv) {
				continue
			}
			fp := p + "/" + escape(f)
			if c.claimed(fp, false) {
				continue
			}
			switch f {
			case "when":
				c.r.Add(Change{Kind: KindEdge, Class: Minor, Path: fp, Detail: fmt.Sprintf("condition %v -> %v", ov, nv)})
			case "delivery", "protocol":
				c.r.Add(Change{Kind: KindPolicy, Class: Patch, Path: fp, Detail: f + " changed"})
			default:
				c.walk(fp, ov, nv, ofh, nfh, false)
			}
		}
	}
}

// ---- components ----

func (c *comparer) compareComponents() error {
	oc, _ := c.old.Document["components"].(map[string]any)
	nc, _ := c.new.Document["components"].(map[string]any)
	for _, section := range []string{"packets", "schemas", "events"} {
		os, _ := oc[section].(map[string]any)
		ns, _ := nc[section].(map[string]any)
		for _, name := range unionKeys(os, ns) {
			path := "/components/" + section + "/" + escape(name)
			d := c.usage["#"+path]
			o, oh := os[name]
			n, nh := ns[name]
			switch {
			case !nh:
				c.r.Add(Change{Kind: KindPacketSchema, Class: Patch, Path: path, Detail: section + " entry removed; references to it are compared where they changed"})
				continue
			case !oh:
				c.r.Add(Change{Kind: KindPacketSchema, Class: Patch, Path: path, Detail: section + " entry added"})
				continue
			}
			if section != "events" {
				CompareSchema(c.r, KindPacketSchema, path, o, n, d)
				continue
			}
			c.compareEvent(path, o, n, d)
		}
	}
	return nil
}

func (c *comparer) compareEvent(path string, ov, nv any, d Direction) {
	o, _ := ov.(map[string]any)
	n, _ := nv.(map[string]any)
	for _, k := range unionKeys(o, n) {
		a, ah := o[k]
		b, bh := n[k]
		if ah == bh && reflect.DeepEqual(a, b) {
			continue
		}
		p := path + "/" + escape(k)
		switch k {
		case "payload":
			c.compareMessage(p, a, b, d)
		case "name", "version", "entityType", "action":
			cls := Minor
			if d&(Accepted|Produced) != 0 {
				cls = Breaking
			}
			if d == 0 {
				cls = Patch
			}
			c.r.Add(Change{Kind: KindPacketSchema, Class: cls, Path: p, Detail: fmt.Sprintf("event %s %v -> %v%s", k, a, b, dirNote(d))})
		default:
			c.walk(p, a, b, ah, bh, false)
		}
	}
}

func (c *comparer) compareUnusedNodes() {
	used := map[string]bool{}
	for _, doc := range []map[string]any{c.old.Document, c.new.Document} {
		flows, _ := doc["flows"].(map[string]any)
		for _, f := range flows {
			fm, _ := f.(map[string]any)
			nodes, _ := fm["nodes"].(map[string]any)
			for _, n := range nodes {
				if ref, ok := revision.RefOf(n); ok {
					used[ref] = true
				}
			}
		}
	}
	oc, _ := c.old.Document["components"].(map[string]any)
	nc, _ := c.new.Document["components"].(map[string]any)
	on, _ := oc["nodes"].(map[string]any)
	nn, _ := nc["nodes"].(map[string]any)
	for _, name := range unionKeys(on, nn) {
		path := "/components/nodes/" + escape(name)
		if used["#"+path] || reflect.DeepEqual(on[name], nn[name]) {
			continue
		}
		c.r.Add(Change{Kind: KindNode, Class: Patch, Path: path, Detail: "node definition not used by any flow"})
	}
}

// ---- lock ----

func (c *comparer) compareLock() {
	var ol, nl revision.Lock
	if c.old.Lock != nil {
		ol = *c.old.Lock
	}
	if c.new.Lock != nil {
		nl = *c.new.Lock
	}
	var orng, nrng string
	if ol.Runtime != nil {
		orng = ol.Runtime.Range
	}
	if nl.Runtime != nil {
		nrng = nl.Runtime.Range
	}
	if orng != nrng {
		c.r.Add(Change{Kind: KindRuntime, Class: Minor, Path: "/lock/runtime", Detail: fmt.Sprintf("runtime range %q -> %q", orng, nrng)})
	}

	oldScopes := map[string]bool{}
	for _, n := range ol.Nodes {
		for prov, list := range n.Scopes {
			for _, s := range list {
				oldScopes[prov+"\x00"+s] = true
			}
		}
	}
	ids := map[string]bool{}
	for _, n := range ol.Nodes {
		ids[n.ID] = true
	}
	for _, n := range nl.Nodes {
		ids[n.ID] = true
	}
	for _, id := range sortedSetKeys(ids) {
		p := "/lock/nodes/" + escape(id)
		on, oh := ol.Node(id)
		nn, nh := nl.Node(id)
		switch {
		case !nh:
			c.r.Add(Change{Kind: KindManifestVersion, Class: Minor, Path: p, Detail: "node manifest no longer locked"})
			continue
		case !oh:
			c.r.Add(Change{Kind: KindManifestVersion, Class: Minor, Path: p, Detail: "node manifest " + nn.Version + " added"})
		case on.Version == nn.Version && on.ManifestDigest != nn.ManifestDigest:
			c.r.Add(Change{Kind: KindManifestVersion, Class: Breaking, Path: p, Detail: "manifest " + nn.Version + " changed without a version change"})
		case on.Version != nn.Version:
			ov, err1 := semver.Parse(on.Version)
			nv, err2 := semver.Parse(nn.Version)
			if err1 != nil || err2 != nil {
				c.r.Add(Change{Kind: KindManifestVersion, Class: Breaking, Path: p, Detail: fmt.Sprintf("manifest %s -> %s (not semver)", on.Version, nn.Version)})
				break
			}
			cls := map[semver.Level]Class{semver.LevelMajor: Breaking, semver.LevelMinor: Minor, semver.LevelPatch: Patch, semver.LevelNone: Patch}[semver.Diff(ov, nv)]
			if semver.Compare(nv, ov) < 0 && cls < Minor {
				cls = Minor // a downgrade is never a silent patch
			}
			c.r.Add(Change{Kind: KindManifestVersion, Class: cls, Path: p, Detail: fmt.Sprintf("manifest %s -> %s", on.Version, nn.Version)})
		}
		if nh {
			for _, prov := range sortedKeys(anyMap(nn.Scopes)) {
				for _, s := range nn.Scopes[prov] {
					if oldScopes[prov+"\x00"+s] {
						continue
					}
					oldScopes[prov+"\x00"+s] = true // report each scope once
					c.r.Add(Change{Kind: KindScopeAdded, Class: Breaking, Path: p + "/scopes/" + escape(prov), Detail: "needs " + prov + " scope " + s})
					c.r.AddScope(ScopeConsent{Provider: prov, Scope: s, Node: id})
				}
			}
		}
	}

	names := map[string]bool{}
	for _, s := range ol.Subflows {
		names[s.Name] = true
	}
	for _, s := range nl.Subflows {
		names[s.Name] = true
	}
	for _, name := range sortedSetKeys(names) {
		p := "/lock/subflows/" + escape(name)
		os, oh := ol.Subflow(name)
		ns, nh := nl.Subflow(name)
		switch {
		case !nh:
			c.r.Add(Change{Kind: KindSubflowInterface, Class: Minor, Path: p, Detail: "sub-flow no longer called"})
		case !oh:
			c.r.Add(Change{Kind: KindSubflowInterface, Class: Minor, Path: p, Detail: "sub-flow " + ns.Package + " added"})
		case os.Revision == ns.Revision && os.Package == ns.Package:
		case os.Interface == ns.Interface && os.Package == ns.Package:
			c.r.Add(Change{Kind: KindSubflowInterface, Class: Minor, Path: p, Detail: "child revision moved, same interface"})
		default:
			oi, ni := c.old.Interfaces[name], c.new.Interfaces[name]
			if oi == nil || ni == nil || os.Package != ns.Package {
				c.r.Add(Change{Kind: KindSubflowInterface, Class: Breaking, Path: p, Detail: "child interface changed (interfaces not supplied)"})
				break
			}
			c.compareInterfaces(p, oi, ni)
		}
	}

	extRefs := map[string]bool{}
	collectExternal(c.old.Document, extRefs)
	collectExternal(c.new.Document, extRefs)
	snames := map[string]bool{}
	for _, s := range ol.Schemas {
		snames[s.Name] = true
	}
	for _, s := range nl.Schemas {
		snames[s.Name] = true
	}
	for _, name := range sortedSetKeys(snames) {
		p := "/lock/schemas/" + escape(name)
		os, oh := ol.Schema(name)
		ns, nh := nl.Schema(name)
		switch {
		case !nh:
			c.r.Add(Change{Kind: KindSchemaConsumed, Class: Minor, Path: p, Detail: "snapshot removed"})
		case !oh:
			c.r.Add(Change{Kind: KindSchemaConsumed, Class: Minor, Path: p, Detail: "snapshot added"})
		case os.Digest != ns.Digest && !extRefs[name]:
			c.r.Add(Change{Kind: KindSchemaConsumed, Class: Patch, Path: p, Detail: "snapshot changed in parts this document does not reference"})
		case os.Digest != ns.Digest:
			// Referenced parts are compared at each message that uses them.
		}
	}
}

func (c *comparer) compareInterfaces(path string, o, n *revision.Interface) {
	if len(o.Entrypoints) != len(n.Entrypoints) {
		c.r.Add(Change{Kind: KindSubflowInterface, Class: Breaking, Path: path + "/entrypoints", Detail: fmt.Sprintf("child entrypoints %d -> %d", len(o.Entrypoints), len(n.Entrypoints))})
	}
	for i := 0; i < len(o.Entrypoints) && i < len(n.Entrypoints); i++ {
		CompareSchema(c.r, KindSubflowInterface, path+"/entrypoints/"+strconv.Itoa(i), o.Entrypoints[i], n.Entrypoints[i], Accepted)
	}
	ids := map[string]bool{}
	for k := range o.Outputs {
		ids[k] = true
	}
	for k := range n.Outputs {
		ids[k] = true
	}
	for _, id := range sortedSetKeys(ids) {
		p := path + "/outputs/" + escape(id)
		os, oh := o.Outputs[id]
		ns, nh := n.Outputs[id]
		if !oh || !nh || len(os) != len(ns) {
			c.r.Add(Change{Kind: KindSubflowInterface, Class: Breaking, Path: p, Detail: "child output changed shape"})
			continue
		}
		for i := range os {
			CompareSchema(c.r, KindSubflowInterface, p+"/"+strconv.Itoa(i), os[i], ns[i], Produced)
		}
	}
}

// ---- helpers ----

// splitExternal splits "openapi:billing#/components/schemas/X" into the
// snapshot name "openapi:billing" and the pointer "#/components/schemas/X".
func splitExternal(ref string) (name, ptr string) {
	if i := strings.IndexByte(ref, '#'); i >= 0 {
		return ref[:i], ref[i:]
	}
	return ref, "#"
}

func snapshotResolver(rev *Revision) revision.ExternalResolver {
	return func(ref string) (any, error) {
		name, ptr := splitExternal(ref)
		snap, ok := rev.Snapshots[name]
		if !ok {
			return nil, fmt.Errorf("%w: no snapshot %q for %s", revision.ErrExternalRef, name, ref)
		}
		doc, ok := snap.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("compat: snapshot %q is not an object", name)
		}
		r := revision.Resolver{Doc: doc}
		target, err := r.Pointer(ptr)
		if err != nil {
			return nil, err
		}
		return r.Expand(target)
	}
}

func collectExternal(v any, out map[string]bool) {
	switch t := v.(type) {
	case map[string]any:
		if ref, ok := t["$ref"].(string); ok && !revision.IsLocalRef(ref) {
			name, _ := splitExternal(ref)
			out[name] = true
		}
		for _, e := range t {
			collectExternal(e, out)
		}
	case []any:
		for _, e := range t {
			collectExternal(e, out)
		}
	}
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func sortedSetKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func anyMap(m map[string][]string) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
