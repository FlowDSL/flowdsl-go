// Package builtins provides built-in node handlers that ship with the FlowDSL SDK.
package builtins

import (
	"context"

	"github.com/flowdsl/flowdsl-go/pkg/node"
)

// Passthrough is a node handler that copies input packets directly to
// the output. It is the default runtime handler for design-time-only
// source nodes (http-source, grpc-source) whose real implementation
// is provided by the hosting runtime.
type Passthrough struct {
	opID string
}

// NewPassthrough creates a Passthrough handler with the given operation ID.
func NewPassthrough(operationID string) *Passthrough {
	return &Passthrough{opID: operationID}
}

// OperationID returns the operation identifier.
func (p *Passthrough) OperationID() string { return p.opID }

// Init is a no-op — passthrough needs no configuration.
func (p *Passthrough) Init(_ node.Settings) error { return nil }

// Handle copies every input port's packet to the output unchanged.
func (p *Passthrough) Handle(_ context.Context, input node.NodeInput) (node.NodeOutput, error) {
	var out node.NodeOutput

	// Try the conventional port names. If a port doesn't exist, skip it.
	for _, portName := range []string{"request", "data", "event", "input", "message"} {
		pkt, err := input.Packet(portName)
		if err != nil || pkt == nil {
			continue
		}
		out = out.Send(portName, pkt)
	}

	return out, nil
}
