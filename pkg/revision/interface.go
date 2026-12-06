package revision

import (
	"fmt"
	"sort"
)

// Interface is what a caller of a flow depends on: the packets the flow
// accepts at its entrypoints and the packets it ends with. A parent flow
// pins a child's interface digest next to its revision hash, so a child
// can change internally without breaking the parent.
type Interface struct {
	// Entrypoints holds the expanded payload schema of each entrypoint, in
	// document order.
	Entrypoints []any `json:"entrypoints"`
	// Outputs maps each sink node (a node with no outgoing edge in the flow)
	// to the expanded schemas of its output ports, in port order. A sink
	// with no output ports ends with the packet it received, so its input
	// ports are used instead.
	Outputs map[string][]any `json:"outputs"`
}

// FlowInterface computes the interface of flow flowID in doc. External
// references are resolved through ext; pass nil to reject them.
func FlowInterface(doc map[string]any, flowID string, ext ExternalResolver) (*Interface, error) {
	r := Resolver{Doc: doc, External: ext}
	flows, _ := doc["flows"].(map[string]any)
	flow, ok := flows[flowID].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("revision: flow %q not found", flowID)
	}

	iface := &Interface{Entrypoints: []any{}, Outputs: map[string][]any{}}
	eps, _ := flow["entrypoints"].([]any)
	for i, ep := range eps {
		epm, ok := ep.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("revision: flow %q entrypoint %d is not an object", flowID, i)
		}
		s, err := r.Message(epm["message"])
		if err != nil {
			return nil, fmt.Errorf("revision: flow %q entrypoint %d: %w", flowID, i, err)
		}
		iface.Entrypoints = append(iface.Entrypoints, s)
	}

	for _, id := range SinkNodes(flow) {
		nodes, _ := flow["nodes"].(map[string]any)
		def, err := r.Deref(nodes[id])
		if err != nil {
			return nil, fmt.Errorf("revision: flow %q node %q: %w", flowID, id, err)
		}
		node, _ := def.(map[string]any)
		ports, _ := node["outputs"].([]any)
		if len(ports) == 0 {
			ports, _ = node["inputs"].([]any)
		}
		schemas := []any{}
		for i, p := range ports {
			pm, ok := p.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("revision: flow %q node %q port %d is not an object", flowID, id, i)
			}
			msg, ok := pm["message"]
			if !ok {
				schemas = append(schemas, map[string]any{}) // an untyped port accepts anything
				continue
			}
			s, err := r.Message(msg)
			if err != nil {
				return nil, fmt.Errorf("revision: flow %q node %q port %d: %w", flowID, id, i, err)
			}
			schemas = append(schemas, s)
		}
		iface.Outputs[id] = schemas
	}
	return iface, nil
}

// SinkNodes returns the ids of the nodes in flow with no outgoing edge,
// sorted.
func SinkNodes(flow map[string]any) []string {
	nodes, _ := flow["nodes"].(map[string]any)
	hasOut := map[string]bool{}
	edges, _ := flow["edges"].([]any)
	for _, e := range edges {
		if em, ok := e.(map[string]any); ok {
			if from, ok := em["from"].(string); ok {
				hasOut[from] = true
			}
		}
	}
	var out []string
	for id := range nodes {
		if !hasOut[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

// Value returns the envelope that is hashed.
func (i *Interface) Value() map[string]any {
	eps := make([]any, len(i.Entrypoints))
	copy(eps, i.Entrypoints)
	outs := make(map[string]any, len(i.Outputs))
	for k, v := range i.Outputs {
		list := make([]any, len(v))
		copy(list, v)
		outs[k] = list
	}
	return map[string]any{
		"flowdslInterface": float64(InterfaceRecipeVersion),
		"entrypoints":      eps,
		"outputs":          outs,
	}
}

// Digest returns sha256(JCS(i.Value())).
func (i *Interface) Digest() (Digest, error) { return SumValue(i.Value()) }
