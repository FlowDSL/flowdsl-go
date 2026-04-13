// Package node defines the FlowDSL node manifest types.
//
// A node manifest describes a single reusable node in the FlowDSL ecosystem:
// its identity, runtime requirements, input/output port contracts, and the
// settings schema used to render configuration forms in FlowDSL Studio.
//
// These types mirror the canonical JSON Schema at
// https://flowdsl.com/schemas/v1/flowdsl-node.schema.json
// and are intentionally kept dependency-free so any Go project can import them.
package node

// Manifest describes a single FlowDSL node.
// It is the Go representation of a .flowdsl-node.json file.
type Manifest struct {
	// ID is the unique node identifier in the registry.
	// Format: <namespace>/<slug>, e.g. "redelay/user-created".
	ID string `json:"id" yaml:"id"`

	// Name is the human-readable display name shown in Studio.
	Name string `json:"name" yaml:"name"`

	// Version is the semver version of this node manifest.
	Version string `json:"version" yaml:"version"`

	// Summary is a one-line description for search results and tooltips.
	Summary string `json:"summary" yaml:"summary"`

	// Description is the full markdown description rendered on the registry.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Kind is the functional category of the node.
	Kind NodeKind `json:"kind" yaml:"kind"`

	// Language is the implementation language of the node handler.
	Language Language `json:"language" yaml:"language"`

	// Author is the node author or publisher.
	Author Author `json:"author" yaml:"author"`

	// License is the SPDX license identifier.
	License string `json:"license" yaml:"license"`

	// Published indicates whether this node is publicly visible.
	Published bool `json:"published" yaml:"published"`

	// RepoURL is the URL of the node's source code repository.
	RepoURL string `json:"repoUrl,omitempty" yaml:"repoUrl,omitempty"`

	// DocsURL is the URL of the node's documentation page.
	DocsURL string `json:"docsUrl,omitempty" yaml:"docsUrl,omitempty"`

	// Icon is an emoji or icon name displayed in Studio.
	Icon string `json:"icon,omitempty" yaml:"icon,omitempty"`

	// Color is a hex color for the node card in Studio.
	Color string `json:"color,omitempty" yaml:"color,omitempty"`

	// Tags are search and filter tags for the registry.
	Tags []string `json:"tags,omitempty" yaml:"tags,omitempty"`

	// Runtime describes how to invoke the node handler.
	Runtime Runtime `json:"runtime" yaml:"runtime"`

	// Inputs are the named input ports that accept messages.
	Inputs []Port `json:"inputs,omitempty" yaml:"inputs,omitempty"`

	// Outputs are the named output ports that emit messages.
	Outputs []Port `json:"outputs,omitempty" yaml:"outputs,omitempty"`

	// SettingsSchema is a JSON Schema object describing the node's
	// configuration properties. Studio renders a form from this.
	SettingsSchema *SettingsSchema `json:"settingsSchema,omitempty" yaml:"settingsSchema,omitempty"`

	// Dependencies are other node IDs required for this node to function.
	Dependencies []string `json:"dependencies,omitempty" yaml:"dependencies,omitempty"`

	// MinRuntimeVersion is the minimum FlowDSL runtime version required.
	MinRuntimeVersion string `json:"minRuntimeVersion,omitempty" yaml:"minRuntimeVersion,omitempty"`

	// PublishedAt is the ISO 8601 timestamp when this version was published.
	PublishedAt string `json:"publishedAt,omitempty" yaml:"publishedAt,omitempty"`

	// Extensions holds vendor extension fields (x-* keys).
	Extensions map[string]any `json:"-" yaml:"-"`

	// ModuleRef is the source module that generated this node.
	// Not part of the FlowDSL spec — used by redelay for traceability.
	ModuleRef string `json:"x-module-ref,omitempty" yaml:"x-module-ref,omitempty"`
}

// NodeKind describes the functional category of a node.
type NodeKind string

const (
	KindSource      NodeKind = "source"
	KindTransform   NodeKind = "transform"
	KindRouter      NodeKind = "router"
	KindLLM         NodeKind = "llm"
	KindAction      NodeKind = "action"
	KindCheckpoint  NodeKind = "checkpoint"
	KindPublish     NodeKind = "publish"
	KindTerminal    NodeKind = "terminal"
	KindIntegration NodeKind = "integration"
	KindSubworkflow NodeKind = "subworkflow"
)

// Language is the implementation language of a node handler.
type Language string

const (
	LangGo     Language = "go"
	LangPython Language = "python"
	LangNodeJS Language = "nodejs"
)

// Author describes the node author or publisher.
type Author struct {
	Name  string `json:"name" yaml:"name"`
	URL   string `json:"url,omitempty" yaml:"url,omitempty"`
	Email string `json:"email,omitempty" yaml:"email,omitempty"`
}

// Runtime describes how to invoke the node handler.
type Runtime struct {
	// Handler is the fully-qualified handler path or class name.
	Handler string `json:"handler" yaml:"handler"`

	// Supports lists the communication protocols the node supports.
	Supports []Protocol `json:"supports" yaml:"supports"`

	// GRPC holds gRPC-specific configuration.
	GRPC *GRPCConfig `json:"grpc,omitempty" yaml:"grpc,omitempty"`

	// NATS holds NATS-specific configuration.
	NATS *NATSConfig `json:"nats,omitempty" yaml:"nats,omitempty"`

	// Redis holds Redis pub/sub configuration.
	Redis *RedisConfig `json:"redis,omitempty" yaml:"redis,omitempty"`

	// ZeroMQ holds ZeroMQ configuration.
	ZeroMQ *ZeroMQConfig `json:"zeromq,omitempty" yaml:"zeromq,omitempty"`

	// RabbitMQ holds RabbitMQ configuration.
	RabbitMQ *RabbitMQConfig `json:"rabbitmq,omitempty" yaml:"rabbitmq,omitempty"`

	// WebSocket holds WebSocket configuration.
	WebSocket *WebSocketConfig `json:"websocket,omitempty" yaml:"websocket,omitempty"`

	// Image is an optional container image for isolated execution.
	Image string `json:"image,omitempty" yaml:"image,omitempty"`
}

// Protocol is a communication protocol supported by a node.
type Protocol string

const (
	ProtoProc      Protocol = "proc"
	ProtoGRPC      Protocol = "grpc"
	ProtoHTTP      Protocol = "http"
	ProtoNATS      Protocol = "nats"
	ProtoKafka     Protocol = "kafka"
	ProtoRedis     Protocol = "redis"
	ProtoZeroMQ    Protocol = "zeromq"
	ProtoRabbitMQ  Protocol = "rabbitmq"
	ProtoWebSocket Protocol = "websocket"
)

// GRPCConfig holds gRPC-specific node configuration.
type GRPCConfig struct {
	Port                 int  `json:"port" yaml:"port"`
	Streaming            bool `json:"streaming,omitempty" yaml:"streaming,omitempty"`
	MaxConcurrentStreams int  `json:"maxConcurrentStreams,omitempty" yaml:"maxConcurrentStreams,omitempty"`
	TLS                  bool `json:"tls,omitempty" yaml:"tls,omitempty"`
}

// NATSConfig holds NATS-specific node configuration.
type NATSConfig struct {
	URL        string `json:"url" yaml:"url"`
	Subject    string `json:"subject" yaml:"subject"`
	QueueGroup string `json:"queueGroup,omitempty" yaml:"queueGroup,omitempty"`
}

// RedisConfig holds Redis pub/sub node configuration.
type RedisConfig struct {
	URL     string `json:"url" yaml:"url"`
	Channel string `json:"channel" yaml:"channel"`
}

// ZeroMQConfig holds ZeroMQ node configuration.
type ZeroMQConfig struct {
	Address string `json:"address" yaml:"address"`
	Pattern string `json:"pattern,omitempty" yaml:"pattern,omitempty"`
}

// RabbitMQConfig holds RabbitMQ node configuration.
type RabbitMQConfig struct {
	URL        string `json:"url" yaml:"url"`
	Exchange   string `json:"exchange,omitempty" yaml:"exchange,omitempty"`
	RoutingKey string `json:"routingKey,omitempty" yaml:"routingKey,omitempty"`
	Queue      string `json:"queue,omitempty" yaml:"queue,omitempty"`
}

// WebSocketConfig holds WebSocket node configuration.
type WebSocketConfig struct {
	URL  string `json:"url" yaml:"url"`
	Path string `json:"path,omitempty" yaml:"path,omitempty"`
}

// Port describes a named input or output port on a node.
type Port struct {
	// Name is the port name (PascalCase for events, camelCase for data).
	Name string `json:"name" yaml:"name"`

	// Description explains what this port carries or expects.
	Description string `json:"description,omitempty" yaml:"description,omitempty"`

	// Schema is a JSON Schema (Draft-07) describing the message shape.
	Schema map[string]any `json:"schema,omitempty" yaml:"schema,omitempty"`
}

// SettingsSchema is a JSON Schema object for node configuration.
type SettingsSchema struct {
	Type       string                    `json:"type" yaml:"type"`
	Required   []string                  `json:"required,omitempty" yaml:"required,omitempty"`
	Properties map[string]SettingsProperty `json:"properties,omitempty" yaml:"properties,omitempty"`
}

// SettingsProperty describes a single setting in the settings schema.
type SettingsProperty struct {
	Type        any            `json:"type,omitempty" yaml:"type,omitempty"`
	Title       string         `json:"title,omitempty" yaml:"title,omitempty"`
	Description string         `json:"description,omitempty" yaml:"description,omitempty"`
	Default     any            `json:"default,omitempty" yaml:"default,omitempty"`
	Enum        []any          `json:"enum,omitempty" yaml:"enum,omitempty"`
	Minimum     *float64       `json:"minimum,omitempty" yaml:"minimum,omitempty"`
	Maximum     *float64       `json:"maximum,omitempty" yaml:"maximum,omitempty"`
	Format      string         `json:"format,omitempty" yaml:"format,omitempty"`
	Items       map[string]any `json:"items,omitempty" yaml:"items,omitempty"`
	Properties  map[string]any `json:"properties,omitempty" yaml:"properties,omitempty"`
	XUI         *SettingsUI    `json:"x-ui,omitempty" yaml:"x-ui,omitempty"`
}

// SettingsUI holds Studio form rendering hints for a settings property.
type SettingsUI struct {
	Placeholder string `json:"placeholder,omitempty" yaml:"placeholder,omitempty"`
	Group       string `json:"group,omitempty" yaml:"group,omitempty"`
	Order       int    `json:"order,omitempty" yaml:"order,omitempty"`
	Secret      bool   `json:"secret,omitempty" yaml:"secret,omitempty"`
}
