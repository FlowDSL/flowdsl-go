package runtime

import "time"

// Status is the lifecycle state of an execution or step.
type Status string

const (
	StatusPending   Status = "pending"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusRetrying  Status = "retrying"
	StatusPaused    Status = "paused"
	StatusSkipped   Status = "skipped"
)

// DeliveryMode describes how packets are transported between nodes.
type DeliveryMode string

const (
	DeliveryDirect     DeliveryMode = "direct"
	DeliveryEphemeral  DeliveryMode = "ephemeral"
	DeliveryCheckpoint DeliveryMode = "checkpoint"
	DeliveryDurable    DeliveryMode = "durable"
	DeliveryStream     DeliveryMode = "stream"
)

// ExecutionRecord is the top-level persisted record for a flow run.
type ExecutionRecord struct {
	ID          string         `json:"id"`
	FlowID      string         `json:"flowId"`
	Status      Status         `json:"status"`
	Input       map[string]any `json:"input,omitempty"`
	Output      map[string]any `json:"output,omitempty"`
	Error       string         `json:"error,omitempty"`
	Steps       []*StepRecord  `json:"steps,omitempty"`
	StartedAt   time.Time      `json:"startedAt"`
	CompletedAt time.Time      `json:"completedAt,omitempty"`
}

// StepRecord is a persisted record of one node's execution.
type StepRecord struct {
	ExecutionID string         `json:"executionId"`
	NodeID      string         `json:"nodeId"`
	OperationID string         `json:"operationId"`
	Status      Status         `json:"status"`
	Attempt     int            `json:"attempt"`
	Input       map[string]any `json:"input,omitempty"`
	Output      map[string]any `json:"output,omitempty"`
	Error       string         `json:"error,omitempty"`
	StartedAt   time.Time      `json:"startedAt"`
	CompletedAt time.Time      `json:"completedAt,omitempty"`
}

// DeliveryPacket is the envelope for data moving between nodes.
type DeliveryPacket struct {
	ExecutionID string         `json:"executionId"`
	FromNodeID  string         `json:"fromNodeId"`
	FromPort    string         `json:"fromPort"`
	ToNodeID    string         `json:"toNodeId"`
	ToPort      string         `json:"toPort"`
	Payload     map[string]any `json:"payload"`
	Mode        DeliveryMode   `json:"mode"`
	TraceID     string         `json:"traceId,omitempty"`
}

// RetryPolicy configures retry behaviour for a node or edge.
type RetryPolicy struct {
	MaxAttempts   int           `json:"maxAttempts"`
	InitialDelay  time.Duration `json:"initialDelay"`
	BackoffFactor float64       `json:"backoffFactor"`
	MaxDelay      time.Duration `json:"maxDelay"`
}

// DefaultRetryPolicy is no retries (single attempt).
var DefaultRetryPolicy = RetryPolicy{MaxAttempts: 1}
