package node

import "fmt"

// MockNodeInput is a test helper that simulates incoming packets on named ports.
//
//	input := NewMockInput("in", map[string]any{"field": "value"})
//	output, err := myNode.Handle(ctx, input)
type MockNodeInput struct {
	ports   map[string]Packet
	execCtx ExecutionContext
}

// NewMockInput creates a MockNodeInput with a single port.
func NewMockInput(portName string, data map[string]any) *MockNodeInput {
	return &MockNodeInput{
		ports: map[string]Packet{portName: NewPacket(data)},
		execCtx: ExecutionContext{
			FlowID:      "test-flow",
			ExecutionID: "test-exec-001",
			NodeID:      "test-node",
		},
	}
}

// NewMockInputMulti creates a MockNodeInput with multiple ports.
func NewMockInputMulti(ports map[string]map[string]any) *MockNodeInput {
	m := &MockNodeInput{
		ports: make(map[string]Packet, len(ports)),
		execCtx: ExecutionContext{
			FlowID:      "test-flow",
			ExecutionID: "test-exec-001",
			NodeID:      "test-node",
		},
	}
	for name, data := range ports {
		m.ports[name] = NewPacket(data)
	}
	return m
}

// WithContext sets the execution context on the mock.
func (m *MockNodeInput) WithContext(ec ExecutionContext) *MockNodeInput {
	m.execCtx = ec
	return m
}

// Packet implements NodeInput.
func (m *MockNodeInput) Packet(portName string) (Packet, error) {
	p, ok := m.ports[portName]
	if !ok {
		return nil, NewNodeError(ErrCodeInputMissing,
			fmt.Sprintf("no packet on port %q", portName), nil)
	}
	return p, nil
}

// Context implements NodeInput.
func (m *MockNodeInput) Context() ExecutionContext {
	return m.execCtx
}
