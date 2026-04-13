package node

import (
	"context"
	"testing"
)

// sampleNode is a trivial NodeHandler for testing MockNodeInput.
type sampleNode struct{}

func (n *sampleNode) OperationID() string             { return "sample" }
func (n *sampleNode) Init(settings Settings) error     { return nil }
func (n *sampleNode) Handle(ctx context.Context, input NodeInput) (NodeOutput, error) {
	p, err := input.Packet("in")
	if err != nil {
		return NodeOutput{}, err
	}
	name := p.GetStringOr("name", "world")
	return NodeOutput{}.SendMap("out", map[string]any{
		"greeting": "hello " + name,
	}), nil
}

func TestMockNodeInput(t *testing.T) {
	node := &sampleNode{}
	input := NewMockInput("in", map[string]any{"name": "FlowDSL"})

	out, err := node.Handle(context.Background(), input)
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}

	p := out.Packet("out")
	if p == nil {
		t.Fatal("expected packet on 'out' port")
	}
	greeting := p.GetStringOr("greeting", "")
	if greeting != "hello FlowDSL" {
		t.Errorf("greeting = %q; want 'hello FlowDSL'", greeting)
	}
}

func TestMockNodeInputMissingPort(t *testing.T) {
	input := NewMockInput("in", map[string]any{})
	_, err := input.Packet("missing")
	if err == nil {
		t.Error("expected error for missing port")
	}
	var ne *NodeError
	if !AsNodeError(err, &ne) {
		t.Error("expected NodeError")
	} else if ne.Code != ErrCodeInputMissing {
		t.Errorf("code = %q; want INPUT_MISSING", ne.Code)
	}
}

func TestMockNodeInputContext(t *testing.T) {
	input := NewMockInput("in", nil).WithContext(ExecutionContext{
		FlowID:      "my-flow",
		ExecutionID: "exec-123",
		NodeID:      "node-1",
	})

	ec := input.Context()
	if ec.FlowID != "my-flow" {
		t.Errorf("FlowID = %q; want my-flow", ec.FlowID)
	}
}
