# Mini-Rockset Architecture

## Overview

Mini-Rockset is a high-performance data ingestion and storage pipeline designed to handle 10k-100k records/sec with strict typing, durability guarantees, and efficient columnar storage.

## Architecture Layers

### Layer 1: Protocol Buffers (Protobuf)
- **Purpose**: Define a strict, language-agnostic data contract
- **Benefit**: Single source of truth for both Go and C++ code generation
- **Files**: `proto/record.proto`, `buf.yaml`, `buf.gen.yaml`
- **Generated Code**: 
  - Go: `gen/go/mini_rockset/record/`
  - C++: `gen/cpp/`

### Layer 2: Go Ingestion Service
- **Purpose**: Fast, lightweight entry point for data submission
- **Responsibilities**:
  - Accept Protobuf-serialized Records via HTTP
  - Enforce backpressure (HTTP 429) when queue is saturated
  - Maintain worker pool to prevent goroutine explosion
  - Route validated data to message bus (Phase 3)
- **Key Patterns**:
  - Worker Pool: Pre-allocated goroutines with bounded queue
  - Backpressure: Queue depth monitoring, HTTP 429 on threshold
- **Files**: `cmd/ingestion-service/`, `internal/server/`, `internal/worker/`, `internal/backpressure/`

### Layer 3: Message Bus (NATS JetStream)
- **Purpose**: Durable buffer between fast ingestion and potentially slower storage
- **Responsibilities**:
  - Persist records to disk (configurable retention window)
  - Provide at-least-once delivery semantics
  - Support multiple consumers (storage engine, analytics, etc.)
- **Deployment**: Docker Compose for dev, Kubernetes for prod
- **Files**: `docker-compose.yml`, `internal/publisher/nats.go`, `internal/consumer/`

### Layer 4: C++ Storage Engine
- **Purpose**: High-performance columnar storage and query engine
- **Responsibilities**:
  - Consume records from NATS JetStream
  - Store in columnar format (Parquet or custom binary)
  - Provide time-range and metadata-based query interface
  - Efficient memory management (in-memory hot cache + disk for cold data)
- **Files**: `cpp/src/`, `cpp/include/`, `cpp/CMakeLists.txt`

## Data Flow

```
Client → Ingestion Service (HTTP) → Worker Pool → Publisher → NATS JetStream
                                                                    ↓
                                                          C++ Storage Engine
                                                          (Query Interface)
```

## Operational Considerations

### Throughput Targets
- **Ingestion**: 10k-100k records/sec (tuned via worker pool size)
- **Message Bus**: At-least-once delivery, configurable retention
- **Storage**: Write throughput > ingestion; query latency < 100ms for 1-hour ranges

### High Availability
- **Ingestion Service**: Stateless, can be scaled horizontally (multiple instances)
- **NATS**: Single-node in dev; multi-node replication in production
- **Storage Engine**: Single instance in MVP; replication deferred

### Failure Modes
- **Ingestion down**: Clients receive errors; must retry
- **Message bus down**: Ingestion service queues in memory (bounded), returns backpressure/errors
- **Storage engine down**: NATS retains data; storage catches up when available

## Dependencies by Phase

```
Phase 1: Protobuf Schema
  ↓
Phase 2: Go Ingestion Service (relies on Phase 1)
  ↓
Phase 3: NATS Integration (relies on Phase 2)
  ↓
Phase 4: C++ Storage Engine (relies on Phase 3 + Phase 1)
```

## Technology Stack

| Component | Technology | Rationale |
|-----------|------------|-----------|
| Schema | Protocol Buffers 3 | Language-agnostic, efficient, strong typing |
| Ingestion Service | Go 1.22+ | Fast, built-in concurrency, memory safe |
| Message Bus | NATS JetStream | Lightweight, in-Go, at-least-once delivery |
| Storage | C++ | Maximum performance for columnar operations |
| Build (Protobuf) | buf | Enforces best practices, multi-language support |
| Build (C++) | CMake | Portable, industry-standard |

## Configuration

### Environment Variables
- `INGESTION_WORKERS` — Number of worker goroutines (default: 1000)
- `INGESTION_QUEUE_SIZE` — Maximum pending records per queue (default: 10000)
- `INGESTION_PORT` — HTTP server port (default: 8080)
- `NATS_URL` — NATS server URL (default: nats://localhost:4222)
- `NATS_STREAM_NAME` — Stream name (default: records)
- `NATS_RETENTION_MS` — Record retention in ms (default: 86400000 = 24 hours)

## Development Setup

See [DEV_SETUP.md](DEV_SETUP.md) for local development instructions.

## Deployment

See [DEPLOYMENT.md](DEPLOYMENT.md) for production deployment guide.

## Testing

See each Phase documentation for testing strategy.
