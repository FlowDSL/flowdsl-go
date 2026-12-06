package compat

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/flowdsl/flowdsl-go/pkg/semver"
)

// ScopesKey is the manifest extension that lists the permission scopes a
// node needs, per provider: {"x-scopes": {"microsoft-365": ["Mail.Send"]}}.
const ScopesKey = "x-scopes"

var manifestCopyKeys = map[string]bool{
	"name": true, "description": true, "summary": true, "icon": true, "color": true, "tags": true,
	"docsUrl": true, "repoUrl": true, "author": true, "license": true, "x-ui": true,
}

var manifestIgnored = map[string]bool{"version": true, "published": true, "publishedAt": true}

// CompareManifests classifies the change between two versions of a node
// manifest (flowdsl-node.schema.json) decoded to plain values. Input ports
// are accepted, output ports are produced, settingsSchema is compared as
// inputs, and every new scope in x-scopes is a breaking change with a
// consent item.
func CompareManifests(old, new map[string]any) (*Report, error) {
	if old == nil || new == nil {
		return nil, errors.New("compat: both manifests are required")
	}
	r := newReport()
	id, _ := new["id"].(string)
	for _, k := range unionKeys(old, new) {
		ov, oh := old[k]
		nv, nh := new[k]
		if oh == nh && reflect.DeepEqual(ov, nv) {
			continue
		}
		p := "/" + escape(k)
		switch {
		case manifestIgnored[k]:
		case manifestCopyKeys[k]:
			r.Add(Change{Kind: KindCopy, Class: Patch, Path: p, Detail: k + " changed"})
		case k == "id":
			r.Add(Change{Kind: KindNodeRenamed, Class: Breaking, Path: p, Detail: fmt.Sprintf("id %v -> %v", ov, nv)})
		case k == "inputs":
			compareManifestPorts(r, p, ov, nv, Accepted)
		case k == "outputs":
			compareManifestPorts(r, p, ov, nv, Produced)
		case k == "settingsSchema":
			om, _ := ov.(map[string]any)
			nm, _ := nv.(map[string]any)
			CompareInputs(r, p, orEmptyMap(om), orEmptyMap(nm), InputOptions{})
		case k == ScopesKey:
			compareScopes(r, p, ov, nv, id)
		case k == "minRuntimeVersion":
			cls := Minor
			if oh && nh {
				a, e1 := semver.Parse(fmt.Sprint(ov))
				b, e2 := semver.Parse(fmt.Sprint(nv))
				if e1 == nil && e2 == nil && semver.Compare(b, a) < 0 {
					cls = Patch // a lower minimum runs on more runtimes
				}
			} else if !nh {
				cls = Patch
			}
			r.Add(Change{Kind: KindRuntime, Class: cls, Path: p, Detail: fmt.Sprintf("minRuntimeVersion %v -> %v", valOrNone(ov, oh), valOrNone(nv, nh))})
		default:
			r.Add(Change{Kind: KindOther, Class: Minor, Path: p, Detail: k + " changed (no specific rule)"})
		}
	}
	r.finish()
	return r, nil
}

func orEmptyMap(m map[string]any) map[string]any {
	if m == nil {
		return map[string]any{}
	}
	return m
}

func compareManifestPorts(r *Report, path string, ov, nv any, d Direction) {
	byName := func(v any) map[string]any {
		out := map[string]any{}
		list, _ := v.([]any)
		for _, p := range list {
			if pm, ok := p.(map[string]any); ok {
				if n, ok := pm["name"].(string); ok {
					out[n] = pm
				}
			}
		}
		return out
	}
	op, np := byName(ov), byName(nv)
	for _, name := range unionKeys(op, np) {
		p := path + "/" + escape(name)
		o, oh := op[name].(map[string]any)
		n, nh := np[name].(map[string]any)
		switch {
		case !nh:
			r.Add(Change{Kind: KindNode, Class: Breaking, Path: p, Detail: "port " + name + " removed" + dirNote(d)})
			continue
		case !oh:
			r.Add(Change{Kind: KindNode, Class: Minor, Path: p, Detail: "port " + name + " added" + dirNote(d)})
			continue
		}
		os, osh := o["schema"]
		ns, nsh := n["schema"]
		if !osh {
			os = true
		}
		if !nsh {
			ns = true
		}
		CompareSchema(r, KindPacketSchema, p+"/schema", os, ns, d)
		if !reflect.DeepEqual(o["description"], n["description"]) {
			r.Add(Change{Kind: KindCopy, Class: Patch, Path: p + "/description", Detail: "port description changed"})
		}
	}
}

func compareScopes(r *Report, path string, ov, nv any, node string) {
	toSets := func(v any) map[string]map[string]bool {
		out := map[string]map[string]bool{}
		m, _ := v.(map[string]any)
		for prov, list := range m {
			out[prov] = stringSet(list)
		}
		return out
	}
	os, ns := toSets(ov), toSets(nv)
	provs := map[string]bool{}
	for p := range os {
		provs[p] = true
	}
	for p := range ns {
		provs[p] = true
	}
	for _, prov := range sortedSetKeys(provs) {
		for _, s := range sortedSetKeys(ns[prov]) {
			if !os[prov][s] {
				r.Add(Change{Kind: KindScopeAdded, Class: Breaking, Path: path + "/" + escape(prov), Detail: "needs " + prov + " scope " + s})
				r.AddScope(ScopeConsent{Provider: prov, Scope: s, Node: node})
			}
		}
		for _, s := range sortedSetKeys(os[prov]) {
			if !ns[prov][s] {
				r.Add(Change{Kind: KindScopeRemoved, Class: Minor, Path: path + "/" + escape(prov), Detail: "no longer needs " + prov + " scope " + s})
			}
		}
	}
}
