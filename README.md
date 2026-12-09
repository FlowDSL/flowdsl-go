# flowdsl-go

The official Go SDK for [FlowDSL](https://flowdsl.com) — the open specification for executable event-driven flows.

Build FlowDSL node handlers, parse and validate FlowDSL documents, and implement custom runtimes. Zero external dependencies.

[![Go Reference](https://pkg.go.dev/badge/github.com/flowdsl/flowdsl-go.svg)](https://pkg.go.dev/github.com/flowdsl/flowdsl-go)
[![License](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

## Install

```bash
go get github.com/flowdsl/flowdsl-go
```

Requires Go 1.23+.

## Packages

| Package | Import | What it does |
|---------|--------|-------------|
| **pkg/node** | `github.com/flowdsl/flowdsl-go/pkg/node` | Node handler interfaces, Packet, Settings, errors, manifest loader |
| **pkg/spec** | `github.com/flowdsl/flowdsl-go/pkg/spec` | FlowDSL document types, JSON parser, structural validator |
| **pkg/runtime** | `github.com/flowdsl/flowdsl-go/pkg/runtime` | Abstract runtime interfaces (Engine, Checkpoint, DeliveryAdapter) |
| **pkg/revision** | `github.com/flowdsl/flowdsl-go/pkg/revision` | Revision recipe: RFC 8785 canonical JSON, document hash, lock, revision hash, flow interface digest |
| **pkg/compat** | `github.com/flowdsl/flowdsl-go/pkg/compat` | Compatibility classifier (patch / minor / breaking + consent list) for documents, locks and node manifests; semver bump check |
| **pkg/component** | `github.com/flowdsl/flowdsl-go/pkg/component` | The contract between a host and a component module: a `Set` of nodes, each declaring its input fields, ports, effect (none, write, acts as the person), dry-run verb and check, and how it is built from what the host provides (`Host`, `Need[T]`); `NewIndex` refuses two sets that claim one node id |
| **pkg/semver** | `github.com/flowdsl/flowdsl-go/pkg/semver` | Semantic versions and ranges (`^`, `~`, comparators, x-ranges, `\|\|`) |
| **cmd/flowdsl-validate** | CLI | Validate `.flowdsl.json` files from the command line |
| **cmd/flowdsl-revision** | CLI | Print hashes, interface digests, compatibility reports and bump checks as JSON |

## Pin and compare revisions

A revision is a document plus the exact node manifests, sub-flows and external schemas it was tested with (spec: [Revisions](https://github.com/flowdsl/spec/blob/main/docs/reference/revisions.md)).

```go
doc, _ := revision.ParseJSON(data)            // strict: duplicate keys are errors
h, _ := revision.Compute(doc, lock)           // h.Document, h.Revision: "sha256:…"

iface, _ := revision.FlowInterface(doc.(map[string]any), "my_flow", nil)
pin, _ := iface.Digest()                      // what a parent flow pins for a sub-flow

r, _ := compat.Compare(
    compat.Revision{Document: oldDoc, Lock: &oldLock},
    compat.Revision{Document: newDoc, Lock: &newLock},
    compat.Options{},
)
r.Class                 // compat.Patch, compat.Minor or compat.Breaking
r.Consent.NewScopes     // permissions the new revision needs that the old one did not
r.AutoApplicable(compat.Patch)
compat.CheckBump("1.4.2", "1.4.3", r.Class) // error if the declared bump is too small
```

Profiles add their own rules (setup questions, approvals, billing units) with `compat.Extension`.

## Write a node

Every FlowDSL node implements the `NodeHandler` interface:

```go
package main

import (
    "context"
    "github.com/flowdsl/flowdsl-go/pkg/node"
)

type UppercaseNode struct{}

func (n *UppercaseNode) OperationID() string { return "uppercase" }

func (n *UppercaseNode) Init(settings node.Settings) error { return nil }

func (n *UppercaseNode) Handle(ctx context.Context, input node.NodeInput) (node.NodeOutput, error) {
    pkt, err := input.Packet("in")
    if err != nil {
        return node.NodeOutput{}, err
    }

    text := pkt.GetStringOr("text", "")
    return node.NodeOutput{}.SendMap("out", map[string]any{
        "text": strings.ToUpper(text),
    }), nil
}
```

### Multi-port routing

Router nodes send packets to different output ports based on logic:

```go
func (n *FilterNode) Handle(ctx context.Context, input node.NodeInput) (node.NodeOutput, error) {
    pkt, _ := input.Packet("in")
    priority := pkt.GetStringOr("priority", "low")

    if priority == "P0" || priority == "P1" {
        return node.NodeOutput{}.Send("urgent", pkt), nil
    }
    return node.NodeOutput{}.Send("normal", pkt), nil
}
```

### Error handling

Return typed errors so the runtime knows whether to retry:

```go
return node.NodeOutput{}, node.NewNodeError(
    node.ErrCodeRateLimited, // retriable
    "API rate limit hit",
    originalErr,
)
```

| Code | Retriable | Use case |
|------|-----------|----------|
| `ErrCodeValidation` | No | Bad input data |
| `ErrCodeInputMissing` | No | Required port missing |
| `ErrCodePermanent` | No | Unrecoverable failure |
| `ErrCodeTimeout` | Yes | Deadline exceeded |
| `ErrCodeRateLimited` | Yes | Upstream throttling |
| `ErrCodeTemporary` | Yes | Transient failure |

## Parse and validate documents

```go
import "github.com/flowdsl/flowdsl-go/pkg/spec"

// Load a .flowdsl.json file
doc, err := spec.Load("my-flow.flowdsl.json")

// Validate structure and references
result := spec.Validate(doc)
if result.HasErrors() {
    for _, d := range result.Errors() {
        fmt.Println(d) // [error] flows.main.nodes.x.operationId: operationId is required (FDL020)
    }
}
```

The validator checks document structure, node operationId format, edge reference integrity, delivery mode validity, server protocols, and component `$ref` resolution. Diagnostic codes range from FDL001 to FDL050.

## Work with node manifests

Load, parse, and write `.flowdsl-node.json` manifest files:

```go
import "github.com/flowdsl/flowdsl-go/pkg/node"

// Load from file
manifest, err := node.LoadManifest("my-node.flowdsl-node.json")

// Load all manifests from a directory
manifests, err := node.LoadManifestsFromDir("./nodes/")

// Write a manifest
err = node.WriteManifest(manifest, "output.flowdsl-node.json")
```

## Test nodes

The SDK includes mock utilities — no runtime needed:

```go
func TestUppercase(t *testing.T) {
    n := &UppercaseNode{}
    _ = n.Init(nil)

    input := node.NewMockInput("in", map[string]any{"text": "hello"})
    out, err := n.Handle(context.Background(), input)
    if err != nil {
        t.Fatal(err)
    }

    result := out.Packet("out")
    if v, _ := result.GetString("text"); v != "HELLO" {
        t.Errorf("got %q", v)
    }
}
```

For multi-port inputs and custom execution context:

```go
input := node.NewMockInputMulti(map[string]map[string]any{
    "data":   {"value": float64(42)},
    "config": {"mode": "fast"},
}).WithContext(node.ExecutionContext{
    FlowID:      "my-flow",
    ExecutionID: "exec-001",
    NodeID:      "my-node",
})
```

## CLI: flowdsl-validate

Validate FlowDSL documents from the command line:

```bash
go install github.com/flowdsl/flowdsl-go/cmd/flowdsl-validate@latest

flowdsl-validate my-flow.flowdsl.json
# exit 0 = valid, 1 = errors found, 2 = file read failure
```

## Runtime interfaces

The `pkg/runtime` package defines abstract interfaces for building FlowDSL execution engines. These have no concrete implementation in this SDK — they establish the contract that runtimes must satisfy.

```go
type Engine interface {
    Start(ctx context.Context, flow *spec.Flow, input map[string]any) (*ExecutionRecord, error)
    Resume(ctx context.Context, executionID string) (*ExecutionRecord, error)
    Status(ctx context.Context, executionID string) (*ExecutionRecord, error)
}

type Checkpoint interface { /* Save, Load, SaveStep */ }
type DeliveryAdapter interface { /* Deliver, Mode */ }
type NodeRegistry interface { /* Lookup, Register */ }
```

Concrete implementations:

- [**redelay/go-flowdsl**](https://github.com/redelay) — Full runtime using MongoDB, Redis, Kafka via the redelay framework
- **cloud-runtime** (coming soon) — Managed FlowDSL hosting

## Architecture

This SDK is a **specification and abstraction layer** with zero external dependencies. It intentionally does not include concrete transport or storage implementations (MongoDB, Redis, Kafka, ClickHouse). Those belong in integration repos that import this SDK.

```
flowdsl-go (this repo)          Integration repos
┌─────────────────────┐         ┌──────────────────────┐
│  pkg/node           │◄────────│  redelay/go-flowdsl  │
│  pkg/spec           │         │  (Mongo, Redis,      │
│  pkg/runtime        │         │   Kafka, ClickHouse) │
│  cmd/flowdsl-validate│        ├──────────────────────┤
└─────────────────────┘         │  cloud-runtime       │
                                │  (managed platform)  │
                                └──────────────────────┘
```

## FlowDSL ecosystem

| Project | Description |
|---------|-------------|
| [flowdsl/spec](https://github.com/flowdsl/spec) | JSON Schema specification |
| [flowdsl/studio](https://github.com/flowdsl/studio) | Visual flow editor (React + React Flow) |
| **flowdsl/flowdsl-go** | Go SDK (this repo) |
| [flowdsl/flowdsl-py](https://github.com/flowdsl/flowdsl-py) | Python SDK |
| [flowdsl/flowdsl-js](https://github.com/flowdsl/flowdsl-js) | JavaScript/TypeScript SDK |
| [flowdsl/examples](https://github.com/flowdsl/examples) | Example flows |
| [flowdsl/website](https://github.com/flowdsl/website) | flowdsl.com |

## Documentation

- [Go SDK Reference](https://flowdsl.com/docs/tools/go-sdk) — full API reference
- [Writing a Go Node](https://flowdsl.com/docs/tutorials/writing-a-go-node) — step-by-step tutorial
- [FlowDSL Specification](https://flowdsl.com/docs/reference/specification) — the canonical spec

## License

Apache License 2.0 — see [LICENSE](LICENSE).
