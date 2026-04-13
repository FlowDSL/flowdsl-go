package node

import "context"

// ExecutionContext carries flow-level metadata for a node invocation.
type ExecutionContext struct {
	// FlowID is the flow definition ID.
	FlowID string `json:"flowId"`

	// ExecutionID is the unique execution instance ID.
	ExecutionID string `json:"executionId"`

	// NodeID is the current node's ID in the flow graph.
	NodeID string `json:"nodeId"`

	// IdempotencyKey is the edge's idempotency key (empty if not set).
	IdempotencyKey string `json:"idempotencyKey,omitempty"`

	// TraceHeaders carries distributed tracing headers (e.g. W3C traceparent).
	TraceHeaders map[string]string `json:"traceHeaders,omitempty"`
}

// contextKey is unexported to prevent collisions.
type contextKey struct{}

// WithExecutionContext stores an ExecutionContext in a context.Context.
func WithExecutionContext(ctx context.Context, ec ExecutionContext) context.Context {
	return context.WithValue(ctx, contextKey{}, ec)
}

// TraceFromContext extracts the ExecutionContext from a context.Context.
// Returns a zero-value ExecutionContext if not present.
func TraceFromContext(ctx context.Context) ExecutionContext {
	ec, _ := ctx.Value(contextKey{}).(ExecutionContext)
	return ec
}
