# FlowDSL — flowdsl-go repo

## What this repo is
The Go runtime, orchestrator, and node SDK for FlowDSL.
Reads FlowDSL documents and executes flows.
Builds on top of the existing redelay/go-events library.

## Stack
- Go 1.21+
- MongoDB (mongo-driver) — durable packet store
- Redis (go-redis) — ephemeral queue backend
- Kafka (confluent-go-kafka or sarama) — eventBus delivery mode
- ClickHouse (clickhouse-go) — execution analytics and audit

## Repo structure
```
cmd/
  flowdsl-runtime/    main entrypoint — starts the flow runtime
  flowdsl-validate/   CLI tool to validate .flowdsl.json files
pkg/
  spec/               FlowDSL document parser and validator
    loader.go         load .flowdsl.json or .flowdsl.yaml
    validator.go      validate against JSON Schema
    types.go          Go structs matching flowdsl.schema.json
  runtime/            flow execution engine
    engine.go         main orchestration loop
    scheduler.go      flow trigger and entrypoint scheduler
    invoker.go        node invocation (inProcess, http, kafka)
    registry.go       node handler registry
  delivery/           delivery mode adapters
    direct.go         in-process handoff
    ephemeral.go      Redis stream adapter
    checkpoint.go     checkpoint manager
    durable.go        MongoDB packet store
    eventbus.go       Kafka publisher
  node/               base node SDK — used by node implementors
    handler.go        NodeHandler interface
    input.go          typed input packet
    output.go         typed output packet
    context.go        execution context (logger, metrics, trace)
  store/
    mongo.go          MongoDB collections: flow_runs, flow_packets,
                      node_executions, side_effects, dead_letters
    redis.go          Redis ephemeral queue operations
    clickhouse.go     execution log writes
  retry/
    policy.go         retry policy executor
    lease.go          lease manager for durable packets
  idempotency/
    checker.go        idempotency key check and record
  tracing/
    tracer.go         OpenTelemetry trace integration
internal/
  config/             runtime configuration (env + YAML)
  logger/             structured logger
```

## Core interfaces

### NodeHandler interface (implement this to write a node)
```go
type NodeHandler interface {
    Handle(ctx context.Context, input *Input) (*Output, error)
}
```

### Input
```go
type Input struct {
    FlowID      string
    RunID       string
    NodeID      string
    OperationID string
    Payload     []byte          // JSON-encoded payload
    Schema      string          // $ref to input message schema
    TraceID     string
}
```

### Output
```go
type Output struct {
    Name    string   // matches node output port name
    Payload []byte   // JSON-encoded output payload
    Schema  string   // $ref to output message schema
}
```

## Delivery mode routing
The runtime reads edge.delivery.mode and routes accordingly:
- direct        → calls next node handler in-goroutine
- ephemeralQueue → writes to Redis stream, worker reads and invokes
- checkpoint    → writes checkpoint to MongoDB, continues
- durableQueue  → writes FlowPacket to MongoDB, worker picks up
- eventBus      → publishes to Kafka topic via go-events

## MongoDB collections
```
flow_runs           one document per flow execution instance
flow_packets        durable packet-level handoff between nodes
node_executions     execution history per node attempt
side_effects        idempotency records for external actions
flow_dead_letters   terminal failures after retry exhaustion
checkpoints         stage-level snapshots for high-throughput flows
```

## ClickHouse tables
```
flow_execution_log    per-node execution events (append-only)
  flow_id, run_id, node_id, operation_id, status,
  duration_ms, input_hash, output_hash, created_at
```

## Integration with redelay/go-events
- go-events provides Kafka producer/consumer abstractions
- flowdsl-go uses go-events for eventBus delivery mode
- go-events eventgen CLI generates typed Go structs from AsyncAPI
- Import: github.com/redelay/go-events

## Configuration (environment variables)
```
FLOWDSL_MONGO_URI           mongodb://localhost:27017
FLOWDSL_MONGO_DATABASE      flowdsl
FLOWDSL_REDIS_URI           redis://localhost:6379
FLOWDSL_KAFKA_BROKERS       localhost:9092
FLOWDSL_CLICKHOUSE_DSN      clickhouse://localhost:9000/flowdsl
FLOWDSL_ASYNCAPI_URL        http://localhost:8000/asyncapi.json
FLOWDSL_SPEC_PATH           ./flows.flowdsl.json
FLOWDSL_NODE_REGISTRY_PATH  ./node-registry.yaml
```

## Node registry file format
```yaml
nodes:
  - operationId: run_domain_rule_filter
    handler: app.nodes.domain.RuleFilterNode
    language: go
    invocation: inProcess
  - operationId: run_llm_analysis
    handler: http://python-nodes:8001/nodes/llm_analysis
    language: python
    invocation: http
```

## Do not
- Do not put UI code here
- Do not implement node business logic here — this is the runtime only
- Do not couple directly to redelay Python internals — use HTTP or Kafka
- Do not skip ClickHouse execution logging — it powers the Studio live monitor
