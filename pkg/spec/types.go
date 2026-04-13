// Package spec provides Go types, parsing, and validation for FlowDSL documents.
//
// These types match the canonical FlowDSL JSON Schema at
// https://flowdsl.com/schemas/v1/flowdsl.schema.json
package spec

// Document is the root of a FlowDSL document (.flowdsl.json / .flowdsl.yaml).
type Document struct {
	// FlowDSL is the spec version (e.g. "1.0.0").
	FlowDSL string `json:"flowdsl" yaml:"flowdsl"`

	// Info holds document metadata.
	Info Info `json:"info" yaml:"info"`

	// Servers maps server names to runtime server definitions.
	Servers map[string]Server `json:"servers,omitempty" yaml:"servers,omitempty"`

	// ExternalDocs links to AsyncAPI/OpenAPI documents for $ref resolution.
	ExternalDocs *ExternalDocs `json:"externalDocs,omitempty" yaml:"externalDocs,omitempty"`

	// Flows maps flow IDs to flow definitions.
	Flows map[string]Flow `json:"flows" yaml:"flows"`

	// Components holds reusable definitions (events, packets, policies, nodes).
	Components *Components `json:"components,omitempty" yaml:"components,omitempty"`
}

// Info holds document metadata.
type Info struct {
	Title       string   `json:"title" yaml:"title"`
	Version     string   `json:"version" yaml:"version"`
	Description string   `json:"description,omitempty" yaml:"description,omitempty"`
	Contact     *Contact `json:"contact,omitempty" yaml:"contact,omitempty"`
	License     *License `json:"license,omitempty" yaml:"license,omitempty"`
}

// Contact holds author or organization information.
type Contact struct {
	Name  string `json:"name,omitempty" yaml:"name,omitempty"`
	URL   string `json:"url,omitempty" yaml:"url,omitempty"`
	Email string `json:"email,omitempty" yaml:"email,omitempty"`
}

// License holds SPDX license information.
type License struct {
	Name string `json:"name" yaml:"name"`
	URL  string `json:"url,omitempty" yaml:"url,omitempty"`
}

// Server describes a runtime server.
type Server struct {
	URL         string                       `json:"url" yaml:"url"`
	Protocol    string                       `json:"protocol" yaml:"protocol"`
	Description string                       `json:"description,omitempty" yaml:"description,omitempty"`
	Variables   map[string]ServerVariable     `json:"variables,omitempty" yaml:"variables,omitempty"`
}

// ServerVariable describes a server variable.
type ServerVariable struct {
	Default     string `json:"default,omitempty" yaml:"default,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// ExternalDocs links to AsyncAPI/OpenAPI documents.
type ExternalDocs struct {
	AsyncAPI    string `json:"asyncapi,omitempty" yaml:"asyncapi,omitempty"`
	OpenAPI     string `json:"openapi,omitempty" yaml:"openapi,omitempty"`
	Description string `json:"description,omitempty" yaml:"description,omitempty"`
}

// Flow is a named executable flow graph.
type Flow struct {
	Summary     string            `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description string            `json:"description,omitempty" yaml:"description,omitempty"`
	Tags        []string          `json:"tags,omitempty" yaml:"tags,omitempty"`
	Entrypoints []Entrypoint      `json:"entrypoints" yaml:"entrypoints"`
	Nodes       map[string]Node   `json:"nodes" yaml:"nodes"`
	Edges       []Edge            `json:"edges" yaml:"edges"`
	Defaults    *FlowDefaults     `json:"defaults,omitempty" yaml:"defaults,omitempty"`
}

// Entrypoint is a trigger message that starts a flow.
type Entrypoint struct {
	Message     MessageRef `json:"message" yaml:"message"`
	Description string     `json:"description,omitempty" yaml:"description,omitempty"`
	Filter      string     `json:"filter,omitempty" yaml:"filter,omitempty"`
}

// MessageRef references a message (event or packet) by name or $ref.
type MessageRef struct {
	Ref     string         `json:"$ref,omitempty" yaml:"$ref,omitempty"`
	Name    string         `json:"name,omitempty" yaml:"name,omitempty"`
	Payload map[string]any `json:"payload,omitempty" yaml:"payload,omitempty"`
}

// Node is an executable processing unit in a flow.
type Node struct {
	OperationID string           `json:"operationId" yaml:"operationId"`
	Title       string           `json:"title,omitempty" yaml:"title,omitempty"`
	Summary     string           `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description string           `json:"description,omitempty" yaml:"description,omitempty"`
	Kind        string           `json:"kind,omitempty" yaml:"kind,omitempty"`
	Runtime     NodeRuntime      `json:"runtime" yaml:"runtime"`
	Inputs      []NodePort       `json:"inputs,omitempty" yaml:"inputs,omitempty"`
	Outputs     []NodePort       `json:"outputs,omitempty" yaml:"outputs,omitempty"`
	Execution   *ExecutionConfig `json:"execution,omitempty" yaml:"execution,omitempty"`
	Idempotency *IdempotencyConfig `json:"idempotency,omitempty" yaml:"idempotency,omitempty"`
	Settings    map[string]any   `json:"settings,omitempty" yaml:"settings,omitempty"`

	// Ref is used when this node is a $ref to a component.
	Ref string `json:"$ref,omitempty" yaml:"$ref,omitempty"`
}

// NodeRuntime specifies language, handler, and invocation mode.
type NodeRuntime struct {
	Language string   `json:"language" yaml:"language"`
	Handler  string   `json:"handler" yaml:"handler"`
	Supports []string `json:"supports,omitempty" yaml:"supports,omitempty"`
}

// NodePort describes a named input or output port.
type NodePort struct {
	Name        string         `json:"name" yaml:"name"`
	Message     string         `json:"message,omitempty" yaml:"message,omitempty"`
	Description string         `json:"description,omitempty" yaml:"description,omitempty"`
	Schema      map[string]any `json:"schema,omitempty" yaml:"schema,omitempty"`
}

// Edge connects two nodes and defines delivery semantics.
type Edge struct {
	From     string          `json:"from" yaml:"from"`
	FromPort string          `json:"fromPort,omitempty" yaml:"fromPort,omitempty"`
	To       string          `json:"to" yaml:"to"`
	ToPort   string          `json:"toPort,omitempty" yaml:"toPort,omitempty"`
	Delivery *DeliveryPolicy `json:"delivery,omitempty" yaml:"delivery,omitempty"`
}

// DeliveryPolicy specifies how a packet is delivered between nodes.
type DeliveryPolicy struct {
	Mode  string       `json:"mode" yaml:"mode"`
	Retry *RetryPolicy `json:"retry,omitempty" yaml:"retry,omitempty"`
}

// RetryPolicy configures retry behaviour on an edge.
type RetryPolicy struct {
	MaxAttempts   int     `json:"maxAttempts,omitempty" yaml:"maxAttempts,omitempty"`
	InitialDelay  string  `json:"initialDelay,omitempty" yaml:"initialDelay,omitempty"`
	BackoffFactor float64 `json:"backoffFactor,omitempty" yaml:"backoffFactor,omitempty"`
	MaxDelay      string  `json:"maxDelay,omitempty" yaml:"maxDelay,omitempty"`
}

// ExecutionConfig configures node execution behaviour.
type ExecutionConfig struct {
	Timeout        string `json:"timeout,omitempty" yaml:"timeout,omitempty"`
	MaxConcurrency int    `json:"maxConcurrency,omitempty" yaml:"maxConcurrency,omitempty"`
}

// IdempotencyConfig configures idempotency checking.
type IdempotencyConfig struct {
	Key string `json:"key,omitempty" yaml:"key,omitempty"`
	TTL string `json:"ttl,omitempty" yaml:"ttl,omitempty"`
}

// FlowDefaults provides default policies for all edges/nodes in a flow.
type FlowDefaults struct {
	Delivery *DeliveryPolicy  `json:"delivery,omitempty" yaml:"delivery,omitempty"`
	Execution *ExecutionConfig `json:"execution,omitempty" yaml:"execution,omitempty"`
}

// Components holds reusable component definitions.
type Components struct {
	Events   map[string]Event   `json:"events,omitempty" yaml:"events,omitempty"`
	Packets  map[string]Packet  `json:"packets,omitempty" yaml:"packets,omitempty"`
	Nodes    map[string]Node    `json:"nodes,omitempty" yaml:"nodes,omitempty"`
	Policies map[string]DeliveryPolicy `json:"policies,omitempty" yaml:"policies,omitempty"`
}

// Event defines a named event in the components section.
type Event struct {
	Name        string         `json:"name,omitempty" yaml:"name,omitempty"`
	Summary     string         `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description string         `json:"description,omitempty" yaml:"description,omitempty"`
	Payload     map[string]any `json:"payload,omitempty" yaml:"payload,omitempty"`
}

// Packet defines a named data packet in the components section.
type Packet struct {
	Name        string         `json:"name,omitempty" yaml:"name,omitempty"`
	Summary     string         `json:"summary,omitempty" yaml:"summary,omitempty"`
	Description string         `json:"description,omitempty" yaml:"description,omitempty"`
	Schema      map[string]any `json:"schema,omitempty" yaml:"schema,omitempty"`
}
