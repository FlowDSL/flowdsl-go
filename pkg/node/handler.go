package node

import "context"

// NodeHandler is the interface every FlowDSL node must implement.
// The runtime calls Init once at startup, then Handle for each incoming packet.
type NodeHandler interface {
	// OperationID returns the snake_case identifier that matches the
	// operationId in the FlowDSL document.
	OperationID() string

	// Init is called once at startup with the node's static settings
	// from the flow document.
	Init(settings Settings) error

	// Handle is called once per incoming packet.
	Handle(ctx context.Context, input NodeInput) (NodeOutput, error)
}

// NodeInput wraps the incoming data for a node invocation.
type NodeInput interface {
	// Packet reads the packet arriving on the named input port.
	Packet(portName string) (Packet, error)

	// Context returns the execution context with flow metadata and tracing.
	Context() ExecutionContext
}

// Handler is a simplified handler interface for nodes with a single unnamed
// input/output (the common case). Use NodeHandler for multi-port nodes.
type Handler interface {
	Handle(ctx context.Context, input *Input) (*Output, error)
}

// HandlerFunc adapts a plain function to the Handler interface.
type HandlerFunc func(ctx context.Context, input *Input) (*Output, error)

// Handle calls f(ctx, input).
func (f HandlerFunc) Handle(ctx context.Context, input *Input) (*Output, error) {
	return f(ctx, input)
}

// Input is the low-level data envelope delivered to a simple Handler.
type Input struct {
	FlowID      string `json:"flowId"`
	RunID       string `json:"runId"`
	NodeID      string `json:"nodeId"`
	OperationID string `json:"operationId"`
	Payload     []byte `json:"payload"`
	Schema      string `json:"schema,omitempty"`
	TraceID     string `json:"traceId,omitempty"`
}

// Output is the low-level data envelope produced by a simple Handler.
type Output struct {
	// Name matches the output port name from the manifest.
	Name    string `json:"name"`
	Payload []byte `json:"payload"`
	Schema  string `json:"schema,omitempty"`
}
