// Package runtime defines abstract interfaces for FlowDSL flow execution.
//
// These interfaces describe the contract that any FlowDSL runtime must
// satisfy. Concrete implementations live in integration repos — e.g.
// redelay/go-flowdsl for the redelay framework, or flowdsl/cloud-runtime
// for the managed platform.
//
// This package has zero external dependencies.
package runtime

import (
	"context"
	"errors"

	"github.com/flowdsl/flowdsl-go/pkg/spec"
)

// Engine executes FlowDSL flow graphs.
type Engine interface {
	// Start begins execution of a flow with the given input.
	Start(ctx context.Context, flow *spec.Flow, input map[string]any) (*ExecutionRecord, error)

	// Resume continues a previously paused or failed execution.
	Resume(ctx context.Context, executionID string) (*ExecutionRecord, error)

	// Status returns the current state of an execution.
	Status(ctx context.Context, executionID string) (*ExecutionRecord, error)
}

// Checkpoint persists and retrieves execution state.
// Implement this to store state in MongoDB, Postgres, Redis, or any backend.
type Checkpoint interface {
	// Save persists an execution record.
	Save(ctx context.Context, exec *ExecutionRecord) error

	// Load retrieves an execution record by ID.
	Load(ctx context.Context, executionID string) (*ExecutionRecord, error)

	// SaveStep persists a single step record.
	SaveStep(ctx context.Context, step *StepRecord) error
}

// DeliveryAdapter routes a packet between two nodes according to delivery mode.
// Each delivery mode (direct, ephemeral, checkpoint, durable, stream) has
// its own adapter implementation.
type DeliveryAdapter interface {
	// Deliver sends a packet from one node to another.
	Deliver(ctx context.Context, packet *DeliveryPacket) error

	// Mode returns the delivery mode this adapter handles.
	Mode() DeliveryMode
}

// NodeRegistry maps operation IDs to node handler implementations.
type NodeRegistry interface {
	// Lookup returns the handler for the given operation ID, or nil if not found.
	Lookup(operationID string) any

	// Register adds a handler for the given operation ID.
	Register(operationID string, handler any)
}

// ErrNotFound is returned by Checkpoint.Load when no record exists.
var ErrNotFound = errors.New("execution not found")
