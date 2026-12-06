package revision

import (
	"fmt"
	"sort"
)

// Lock is the resolved dependency set of a revision: the node manifests,
// the sub-flow revisions and the consumed external schema snapshots it was
// tested with. It is part of the revision hash.
//
// Exposed schemas (OpenAPI or AsyncAPI generated from the document) are
// projections of the document, not dependencies, and are not in the lock:
// otherwise a change in the generator would change every revision hash.
type Lock struct {
	// Runtime is the declared runtime range, e.g. ">=0.2.0".
	Runtime *RuntimeRequirement `json:"runtime,omitempty"`
	// Nodes are the node manifests resolved from the declared ranges.
	Nodes []LockedNode `json:"nodes"`
	// Subflows are the child revisions this document calls, by logical name.
	Subflows []LockedSubflow `json:"subflows"`
	// Schemas are snapshots of the documents named in externalDocs.
	Schemas []SchemaSnapshot `json:"schemas"`
}

// RuntimeRequirement is the runtime range a document declares.
type RuntimeRequirement struct {
	Range string `json:"range"`
}

// LockedNode is one node manifest pinned by version and digest.
type LockedNode struct {
	// ID is the manifest id, "namespace/slug".
	ID string `json:"id"`
	// Range is the range the document declared, e.g. "^0.1.0".
	Range string `json:"range"`
	// Version is the exact manifest version the range resolved to.
	Version string `json:"version"`
	// ManifestDigest is sha256(JCS(manifest)).
	ManifestDigest Digest `json:"manifestDigest"`
	// MinRuntimeVersion is copied from the manifest, if it sets one.
	MinRuntimeVersion string `json:"minRuntimeVersion,omitempty"`
	// Source names where the manifest came from, e.g.
	// "github.com/flowdsl/integrations@v0.1.3".
	Source string `json:"source"`
	// Scopes maps a provider to the permission scopes the node needs there
	// (manifest "x-scopes").
	Scopes map[string][]string `json:"scopes,omitempty"`
}

// LockedSubflow pins a child flow by revision and by interface.
type LockedSubflow struct {
	// Name is the logical name a subflow-invoke node uses.
	Name string `json:"name"`
	// Package names the child, e.g. a registry or catalog slug.
	Package string `json:"package"`
	// Revision is the child's revision hash the parent was tested with.
	Revision Digest `json:"revision"`
	// Interface is the child's interface digest (see FlowInterface).
	Interface Digest `json:"interface"`
}

// SchemaSnapshot pins one consumed OpenAPI or AsyncAPI document.
type SchemaSnapshot struct {
	// Name is "openapi", "asyncapi", or "openapi:<name>" / "asyncapi:<name>"
	// for the named form of externalDocs.
	Name string `json:"name"`
	// Type is "openapi" or "asyncapi".
	Type string `json:"type"`
	// URL is the externalDocs URL the snapshot was taken from, if any.
	URL string `json:"url,omitempty"`
	// Digest is sha256(JCS(snapshot document)).
	Digest Digest `json:"digest"`
}

// Canonical validates the lock and returns the plain value that is hashed:
// nodes sorted by id, sub-flows by name, schemas by name, each provider's
// scopes sorted and de-duplicated. The three lists are always present, even
// when empty.
func (l Lock) Canonical() (map[string]any, error) {
	out := map[string]any{}
	if l.Runtime != nil {
		if l.Runtime.Range == "" {
			return nil, fmt.Errorf("revision: lock runtime: empty range")
		}
		out["runtime"] = map[string]any{"range": l.Runtime.Range}
	}

	nodes := append([]LockedNode(nil), l.Nodes...)
	sort.Slice(nodes, func(i, j int) bool { return lessUTF16(nodes[i].ID, nodes[j].ID) })
	nodeVals := make([]any, 0, len(nodes))
	for i, n := range nodes {
		if n.ID == "" || n.Version == "" || n.Range == "" || n.Source == "" {
			return nil, fmt.Errorf("revision: lock node %q: id, range, version and source are required", n.ID)
		}
		if i > 0 && nodes[i-1].ID == n.ID {
			return nil, fmt.Errorf("revision: lock node %q appears twice", n.ID)
		}
		if _, err := ParseDigest(string(n.ManifestDigest)); err != nil {
			return nil, fmt.Errorf("revision: lock node %q: %w", n.ID, err)
		}
		v := map[string]any{
			"id":             n.ID,
			"range":          n.Range,
			"version":        n.Version,
			"manifestDigest": string(n.ManifestDigest),
			"source":         n.Source,
		}
		if n.MinRuntimeVersion != "" {
			v["minRuntimeVersion"] = n.MinRuntimeVersion
		}
		if len(n.Scopes) > 0 {
			scopes := map[string]any{}
			for provider, list := range n.Scopes {
				set := sortedSet(list)
				if len(set) == 0 {
					continue
				}
				vals := make([]any, len(set))
				for k, s := range set {
					vals[k] = s
				}
				scopes[provider] = vals
			}
			if len(scopes) > 0 {
				v["scopes"] = scopes
			}
		}
		nodeVals = append(nodeVals, v)
	}
	out["nodes"] = nodeVals

	subs := append([]LockedSubflow(nil), l.Subflows...)
	sort.Slice(subs, func(i, j int) bool { return lessUTF16(subs[i].Name, subs[j].Name) })
	subVals := make([]any, 0, len(subs))
	for i, s := range subs {
		if s.Name == "" || s.Package == "" {
			return nil, fmt.Errorf("revision: lock subflow %q: name and package are required", s.Name)
		}
		if i > 0 && subs[i-1].Name == s.Name {
			return nil, fmt.Errorf("revision: lock subflow %q appears twice", s.Name)
		}
		if _, err := ParseDigest(string(s.Revision)); err != nil {
			return nil, fmt.Errorf("revision: lock subflow %q revision: %w", s.Name, err)
		}
		if _, err := ParseDigest(string(s.Interface)); err != nil {
			return nil, fmt.Errorf("revision: lock subflow %q interface: %w", s.Name, err)
		}
		subVals = append(subVals, map[string]any{
			"name":      s.Name,
			"package":   s.Package,
			"revision":  string(s.Revision),
			"interface": string(s.Interface),
		})
	}
	out["subflows"] = subVals

	schemas := append([]SchemaSnapshot(nil), l.Schemas...)
	sort.Slice(schemas, func(i, j int) bool { return lessUTF16(schemas[i].Name, schemas[j].Name) })
	schemaVals := make([]any, 0, len(schemas))
	for i, s := range schemas {
		if s.Name == "" {
			return nil, fmt.Errorf("revision: lock schema: name is required")
		}
		if s.Type != "openapi" && s.Type != "asyncapi" {
			return nil, fmt.Errorf("revision: lock schema %q: type must be openapi or asyncapi", s.Name)
		}
		if i > 0 && schemas[i-1].Name == s.Name {
			return nil, fmt.Errorf("revision: lock schema %q appears twice", s.Name)
		}
		if _, err := ParseDigest(string(s.Digest)); err != nil {
			return nil, fmt.Errorf("revision: lock schema %q: %w", s.Name, err)
		}
		v := map[string]any{"name": s.Name, "type": s.Type, "digest": string(s.Digest)}
		if s.URL != "" {
			v["url"] = s.URL
		}
		schemaVals = append(schemaVals, v)
	}
	out["schemas"] = schemaVals
	return out, nil
}

// Node returns the locked node with the given id.
func (l Lock) Node(id string) (LockedNode, bool) {
	for _, n := range l.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return LockedNode{}, false
}

// Subflow returns the locked sub-flow with the given logical name.
func (l Lock) Subflow(name string) (LockedSubflow, bool) {
	for _, s := range l.Subflows {
		if s.Name == name {
			return s, true
		}
	}
	return LockedSubflow{}, false
}

// Schema returns the snapshot with the given name.
func (l Lock) Schema(name string) (SchemaSnapshot, bool) {
	for _, s := range l.Schemas {
		if s.Name == name {
			return s, true
		}
	}
	return SchemaSnapshot{}, false
}

func sortedSet(list []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(list))
	for _, s := range list {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return lessUTF16(out[i], out[j]) })
	return out
}
