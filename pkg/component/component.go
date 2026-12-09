// Package component is the contract between a host runtime and a component
// module: a Go module that carries FlowDSL node implementations (connectors
// and steps). A runner composed from several modules lists their sets and
// builds each node from the set that declares it, so it needs no per-node
// tables of its own.
//
// A module exports one Set, usually as a function:
//
//	func Set() component.Set {
//		return component.Set{Source: "github.com/acme/erp-nodes", Nodes: []component.Node{
//			{ID: "acme/erp-lookup", Input: component.FieldsOf(OrderQuery{}), New: newLookup},
//		}}
//	}
//
// A host provides what the nodes need through a Host, keyed by type, and
// indexes the sets it carries:
//
//	h := component.NewHost()
//	component.Provide[connect.Credentials](h, vault)
//	idx, err := component.NewIndex(integrations.Set(), erpnodes.Set())
//	n, _ := idx.Node("acme/erp-lookup")
//	handler, err := n.New(h)
//
// Handlers are flowdsl-go node.NodeHandler values: Init once per placement
// with the node's settings, then Handle once per packet.
package component

import (
	"context"
	"fmt"
	"reflect"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/flowdsl/flowdsl-go/pkg/node"
)

// Set is one component module's nodes.
type Set struct {
	// Source is the module path, e.g. "github.com/flowdsl/integrations".
	Source string
	// Nodes are the nodes the module carries.
	Nodes []Node
}

// Node is one node of a set: what a host needs to know to run it, and how
// to build its handler.
type Node struct {
	// ID is the node's id in a FlowDSL document (actionRef), e.g.
	// "flowdsl/mail-draft". It starts with the set's namespace.
	ID string

	// Input lists the JSON fields of the packet the node reads. A host
	// passes only these fields (nodes may decode strictly, and routers in
	// front of them add fields of their own). Nil means the node takes the
	// packet as it comes. If Input has "idempotencyKey" and the packet has
	// none, the host sets it to the step's idempotency key.
	Input []string

	// Ports are the output ports the node may emit on. Nil means one port.
	Ports []string

	// Effect says what the node does outside the run.
	Effect Effect

	// DryRunVerb is what a dry run records instead of a write, e.g.
	// "label" (recorded as "would_label"). Only for EffectWrite and
	// EffectActsAsPerson.
	DryRunVerb string

	// Change is the change a host records for a successful write when the
	// node's output has no "change" field of its own, e.g. "drafted".
	Change string

	// Check validates a packet the way the node would, without doing
	// anything, so a dry run fails where the live run would. Optional.
	Check func(settings node.Settings, in node.Packet) error

	// New builds one handler, for one placement of the node in a flow.
	New func(h *Host) (node.NodeHandler, error)
}

// Effect is what a node does outside the run.
type Effect string

const (
	// EffectNone: the node reads or routes. It runs for real in a dry run.
	EffectNone Effect = ""
	// EffectWrite: the node changes something (labels an email, saves a
	// draft, posts an alert). A dry run records DryRunVerb instead.
	EffectWrite Effect = "write"
	// EffectActsAsPerson: the node acts in the person's name (sends an
	// email, answers an invitation). A host may require the person's
	// approval on every run.
	EffectActsAsPerson Effect = "acts_as_person"
)

// Host holds what a runner provides to nodes, keyed by type.
type Host struct {
	m map[reflect.Type]any
}

// NewHost returns an empty Host.
func NewHost() *Host { return &Host{m: map[reflect.Type]any{}} }

// Provide makes v available to nodes as a T. Use an interface type for T.
func Provide[T any](h *Host, v T) {
	h.m[reflect.TypeOf((*T)(nil)).Elem()] = v
}

// Lookup returns the T the host provides, if any.
func Lookup[T any](h *Host) (T, bool) {
	var zero T
	if h == nil {
		return zero, false
	}
	v, ok := h.m[reflect.TypeOf((*T)(nil)).Elem()].(T)
	return v, ok
}

// Need returns the T the host provides, or an error naming it: for a node's
// New when the node can't work without it.
func Need[T any](h *Host) (T, error) {
	v, ok := Lookup[T](h)
	if !ok {
		return v, fmt.Errorf("component: the host provides no %s", reflect.TypeOf((*T)(nil)).Elem())
	}
	return v, nil
}

// Index is the nodes of several sets, by id.
type Index struct {
	nodes  map[string]Node
	source map[string]string
	sets   []Set
}

// NewIndex indexes sets. It refuses an empty id, a node without New, and
// two nodes with the same id, in one set or across sets.
func NewIndex(sets ...Set) (*Index, error) {
	idx := &Index{nodes: map[string]Node{}, source: map[string]string{}, sets: sets}
	for _, s := range sets {
		if s.Source == "" {
			return nil, fmt.Errorf("component: a set has no source")
		}
		for _, n := range s.Nodes {
			switch {
			case n.ID == "":
				return nil, fmt.Errorf("component: %s has a node without an id", s.Source)
			case n.New == nil:
				return nil, fmt.Errorf("component: %s: %s has no New", s.Source, n.ID)
			}
			if prev, dup := idx.source[n.ID]; dup {
				return nil, fmt.Errorf("component: %s is in both %s and %s", n.ID, prev, s.Source)
			}
			idx.nodes[n.ID] = n
			idx.source[n.ID] = s.Source
		}
	}
	return idx, nil
}

// Node returns the node with this id.
func (x *Index) Node(id string) (Node, bool) {
	n, ok := x.nodes[id]
	return n, ok
}

// Source returns the module that carries the node with this id.
func (x *Index) Source(id string) string { return x.source[id] }

// IDs returns every node id, sorted.
func (x *Index) IDs() []string {
	out := make([]string, 0, len(x.nodes))
	for id := range x.nodes {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// Sets returns the indexed sets, in order.
func (x *Index) Sets() []Set { return x.sets }

// Version returns the version of module source linked into this binary, from
// its build info: "v0.3.0", "(devel)" for the main module, "" if unknown.
// A runner reports it with the set (its inventory).
func Version(source string) string {
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	if bi.Main.Path == source {
		return bi.Main.Version
	}
	for _, d := range bi.Deps {
		if d.Path == source {
			if d.Replace != nil {
				return d.Replace.Version
			}
			return d.Version
		}
	}
	return ""
}

// FieldsOf returns the JSON field names of a packet struct (or a pointer to
// one), for Node.Input.
func FieldsOf(v any) []string {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return nil
	}
	var out []string
	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		switch name {
		case "-":
			continue
		case "":
			name = f.Name
		}
		out = append(out, name)
	}
	return out
}

// RequireFields is a Check that fails when any of fields is missing or an
// empty string in the packet, with a validation error naming the node.
func RequireFields(id string, fields ...string) func(node.Settings, node.Packet) error {
	return func(_ node.Settings, in node.Packet) error {
		for _, f := range fields {
			if s, _ := in.GetString(f); strings.TrimSpace(s) == "" {
				return node.NewNodeError(node.ErrCodeValidation, id+": "+f+" is required", nil)
			}
		}
		return nil
	}
}

// Func adapts a function to node.NodeHandler for nodes with no settings to
// keep: Init accepts any settings and Handle calls f with them.
type Func struct {
	Op string
	F  func(ctx context.Context, settings node.Settings, in node.NodeInput) (node.NodeOutput, error)
	s  node.Settings
}

// OperationID returns Op.
func (f *Func) OperationID() string { return f.Op }

// Init keeps the settings for Handle.
func (f *Func) Init(s node.Settings) error { f.s = s; return nil }

// Handle calls F.
func (f *Func) Handle(ctx context.Context, in node.NodeInput) (node.NodeOutput, error) {
	return f.F(ctx, f.s, in)
}
