# FlowDSL — flowdsl-go repo

## What this repo is
The Go specification SDK for FlowDSL — types, validation, node manifest
handling, and abstract runtime interfaces. This is the **open-source,
framework-agnostic** package that any Go project can import to work with
FlowDSL documents and implement FlowDSL nodes.

This repo does NOT contain concrete transport or storage implementations.
Those belong in integration layers (e.g. redelay/go-flowdsl for the redelay
framework, or flowdsl/cloud-runtime for the managed platform).

## Design principle
**Specification and abstraction only.** Zero infrastructure dependencies.
A consumer of this SDK should never be forced to pull in MongoDB, Redis,
Kafka, or any other driver just to parse a flow, validate it, or implement
a node handler.

### What lives here vs. integration repos

| Concern | flowdsl-go (this repo) | redelay/go-flowdsl | cloud-runtime |
|---------|------------------------|---------------------|---------------|
| FlowDSL doc types | ✓ pkg/spec | — | — |
| JSON Schema validator | ✓ pkg/spec | — | — |
| Node handler interface | ✓ pkg/node | — | — |
| Node manifest types + loader | ✓ pkg/node | — | — |
| Abstract runtime interfaces | ✓ pkg/runtime | — | — |
| IR (intermediate representation) | — | ✓ ir/ | — |
| Execution engine | — | ✓ runtime/engine | — |
| Mongo/Redis/ClickHouse stores | — | ✓ (via framework) | ✓ |
| Kafka/NATS/Redis delivery | — | ✓ (via go-events) | ✓ |
| Module codegen (modgen, nodegen) | — | ✓ | — |
| SVG diagram generator | — | ✓ modsvg/ | — |
| Managed orchestrator | — | — | ✓ |

## Stack
- Go 1.23+
- Zero external dependencies for core packages (pkg/node, pkg/spec, pkg/runtime, pkg/revision, pkg/compat, pkg/semver)

## Repo structure
```
pkg/
  node/                 Node SDK — used by anyone implementing FlowDSL nodes
    handler.go          NodeHandler interface, NodeInput, NodeOutput, Handler (simple)
    packet.go           Packet interface with typed getters, NewPacket
    output.go           NodeOutput struct with Send/SendMap chaining
    settings.go         Settings map with typed getters
    errors.go           NodeError, ErrorCode constants, IsRetriable
    context.go          ExecutionContext struct, context helpers
    testing.go          MockNodeInput, NewMockInput, NewMockInputMulti
    manifest.go         Manifest type matching flowdsl-node.schema.json
    loader.go           Load/parse/write .flowdsl-node.json files
  spec/                 FlowDSL document parser and validator
    types.go            Go structs matching flowdsl.schema.json
    loader.go           Load .flowdsl.json or .flowdsl.yaml
    validator.go        Validate structure, refs, and schema compliance (FDL001–FDL050)
  runtime/              Abstract runtime interfaces (no implementations)
    interfaces.go       Engine, Checkpoint, DeliveryAdapter, NodeRegistry
    types.go            ExecutionRecord, StepRecord, DeliveryPacket, DeliveryMode, RetryPolicy
  revision/             Revision recipe (spec docs/reference/revisions.md)
    jcs.go              Strict JSON parse (duplicate keys rejected) + RFC 8785 canonical form
    revision.go         Digest, DocumentHash, RevisionHash, Compute
    lock.go             Lock (nodes, subflows, schema snapshots) and its canonical form
    resolve.go          $ref resolver: local pointers, events -> payload, external via callback
    interface.go        FlowInterface + interface digest (what a parent pins for a sub-flow)
  compat/               Compatibility classifier
    report.go           Class, Change, Consent, Report
    schema.go           Direction-aware JSON Schema diff (accepted / produced / internal)
    document.go         Compare(old, new Revision, Options): flows, nodes, edges, packets, lock
    inputs.go           CompareInputs (settings / setup answers), CheckBump
    manifest.go         CompareManifests (ports, settingsSchema, x-scopes)
  semver/               Semantic versions and ranges
cmd/
  flowdsl-validate/     CLI tool to validate .flowdsl.json files
  flowdsl-revision/     CLI: hash, interface, compat, manifest, bump (JSON output)
```

## Core interfaces

### NodeHandler (implement this to write a node)
```go
type NodeHandler interface {
    OperationID() string
    Init(settings Settings) error
    Handle(ctx context.Context, input NodeInput) (NodeOutput, error)
}

type NodeInput interface {
    Packet(portName string) (Packet, error)
    Context() ExecutionContext
}
```

### Packet — typed getters over map[string]any
```go
type Packet interface {
    GetString(key string) (string, bool)
    GetStringOr(key, defaultVal string) string
    GetInt(key string) (int64, bool)
    GetFloat(key string) (float64, bool)
    GetBool(key string) (bool, bool)
    GetMap(key string) (map[string]any, bool)
    GetSlice(key string) ([]any, bool)
    Data() map[string]any
    Has(key string) bool
}
```

### NodeOutput — method-chaining builder
```go
output := node.NodeOutput{}.
    SendMap("urgent", map[string]any{"priority": "P0"}).
    SendMap("normal", map[string]any{"priority": "P2"})
```

### Abstract runtime interfaces
```go
type Engine interface {
    Start(ctx context.Context, flow *spec.Flow, input map[string]any) (*ExecutionRecord, error)
    Resume(ctx context.Context, executionID string) (*ExecutionRecord, error)
    Status(ctx context.Context, executionID string) (*ExecutionRecord, error)
}

type Checkpoint interface {
    Save(ctx context.Context, exec *ExecutionRecord) error
    Load(ctx context.Context, executionID string) (*ExecutionRecord, error)
    SaveStep(ctx context.Context, step *StepRecord) error
}

type DeliveryAdapter interface {
    Deliver(ctx context.Context, packet *DeliveryPacket) error
    Mode() DeliveryMode
}

type NodeRegistry interface {
    Lookup(operationID string) any
    Register(operationID string, handler any)
}
```

## Delivery modes (spec concept — adapters are external)
| Mode       | Semantics            | Adapter provided by |
|------------|----------------------|---------------------|
| direct     | in-process handoff   | any runtime         |
| ephemeral  | volatile queue       | Redis/NATS adapter  |
| checkpoint | stage-level persist  | Mongo/Postgres adapter |
| durable    | packet-level persist | Mongo/Postgres adapter |
| stream     | durable log          | Kafka/NATS adapter  |

## Validator
The `pkg/spec` validator checks:
- Document structure (version, info.title, flows present)
- Flow structure (entrypoints, nodes, edges)
- Node validity (operationId format, runtime, kind)
- Edge reference integrity (from/to must reference existing nodes)
- Delivery mode validity (direct, ephemeral, checkpoint, durable, stream)
- Server protocol validity (hybrid, kafka, redis, mongo, http, grpc)
- Component $ref resolution

Validation codes: FDL001–FDL050 (errors and warnings).

## Node manifest
The `pkg/node` package provides Go types matching the
[flowdsl-node.schema.json](https://flowdsl.com/schemas/v1/flowdsl-node.schema.json)
specification. Use it to:
- Define node manifests programmatically in Go
- Load/parse .flowdsl-node.json files from disk
- Write manifests to disk
- Register node handlers with a runtime

## Integration with redelay
redelay/go-flowdsl imports this SDK for the Handler and Manifest types.
The redelay integration provides:
- Concrete execution engine (runtime/engine.go)
- IR layer with module codegen (ir/, modgen/, nodegen/)
- FlowDSLNodesProvider interface in go-framework/modules
- Kafka/NATS/Redis delivery via go-events transport layer
- MongoDB/ClickHouse persistence via framework modules
- SVG diagram generation (modsvg/)

## Do not
- Do not add concrete storage implementations (MongoDB, Redis, ClickHouse) — those belong in integration repos
- Do not add concrete transport/delivery implementations (Kafka, NATS) — those belong in integration repos
- Do not put UI code here — that's flowdsl/studio
- Do not implement node business logic here — nodes are implemented by consumers
- Do not add redelay-specific code — this is the framework-agnostic open-source SDK
- Do not duplicate the IR layer — that lives in redelay/go-flowdsl
