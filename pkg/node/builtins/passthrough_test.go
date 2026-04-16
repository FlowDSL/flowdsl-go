package builtins
package builtins

import (
	"context"
	"testing"

	"github.com/flowdsl/flowdsl-go/pkg/node"
)

func TestPassthroughOperationID(t *testing.T) {
	p := NewPassthrough("flowdsl/http-source")
	if p.OperationID() != "flowdsl/http-source" {
		t.Fatalf("expected flowdsl/http-source, got %s", p.OperationID())
	}
}

func TestPassthroughInit(t *testing.T) {
	p := NewPassthrough("flowdsl/http-source")
	if err := p.Init(nil); err != nil {
		t.Fatalf("Init should be no-op: %v", err)
	}
}

func TestPassthroughCopiesKnownPorts(t *testing.T) {
	p := NewPassthrough("flowdsl/http-source")

	input := node.NewMockInputMulti(map[string]map[string]any{
		"request": {"method": "POST", "path": "/hook"},
		"data":    {"key": "value"},
	})

	out, err := p.Handle(context.Background(), input)
	if err != nil {
		t.Fatalf("Handle error: %v", err)
	}

	// Should have forwarded both ports
	if !out.HasPort("request") {
		t.Error("expected output on port 'request'")
	}
	if !out.HasPort("data") {
		t.Error("expected output on port 'data'")
	}

	// Verify data integrity
	pkt := out.Packet("request")
	if m, ok := pkt.GetString("method"); !ok || m != "POST" {
		t.Errorf("expected method POST, got %v", m)
	}
}

func TestPassthroughSkipsMissingPorts(t *testing.T) {
	p := NewPassthrough("flowdsl/grpc-source")

	// Only provide "request" — other ports should be silently skipped
	input := node.NewMockInput("request", map[string]any{
		"service": "myapp.UserService",
		"method":  "CreateUser",
	})

	out, err := p.Handle(context.Background(), input)
	if err != nil {
		t.Fatalf("Handle error: %v", err)
	}

	if !out.HasPort("request") {
		t.Error("expected output on port 'request'")
	}

	// Should NOT have other ports
	if out.HasPort("data") {
		t.Error("unexpected output on port 'data'")
	}
}
