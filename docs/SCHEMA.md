# Data Contract & Schema

## Core Messages

### Record

The fundamental unit of data in Mini-Rockset. Represents a single data point submitted by a client.

```protobuf
message Record {
  string id = 1;                          // Unique identifier
  int64 timestamp = 2;                    // Timestamp in ms since epoch
  bytes payload = 3;                      // Opaque data payload
  map<string, string> metadata = 4;       // Key-value tags for filtering
}
```

**Fields**:

| Field | Type | Required | Description |
|-------|------|----------|-------------|
| `id` | string | Yes | Unique identifier. Can be UUID, hash, or sequential ID. Used for deduplication in storage. |
| `timestamp` | int64 | Yes | Milliseconds since Unix epoch (Jan 1, 1970 00:00:00 UTC). Used for time-series ordering and range queries. |
| `payload` | bytes | Yes | Binary data blob. Opaque to the ingestion service; consumers interpret according to their domain. Can be JSON, MessagePack, or custom binary. |
| `metadata` | map[string, string] | No | Flexible key-value tags for: routing, filtering, source identification, region tagging, etc. Examples: `event_type="click"`, `source="mobile-app"`, `region="us-west-2"`. |

**Design Rationale**:
- **Opaque Payload**: Allows maximum flexibility; schema evolution handled by consumers, not platform.
- **Metadata**: Enables filtering and routing without parsing payload.
- **Timestamp Required**: Critical for time-series workloads; enforced at ingestion.

---

### RecordBatch

Groups multiple Records for efficient transmission, reducing overhead and latency.

```protobuf
message RecordBatch {
  repeated Record records = 1;
  map<string, string> batch_metadata = 2;
}
```

**Fields**:

| Field | Type | Description |
|-------|------|-------------|
| `records` | repeated Record | List of individual records. Can be 1-10000+ depending on client batching strategy. |
| `batch_metadata` | map[string, string] | Optional metadata applied to the entire batch (e.g., `source_batch_id`, `priority`). |

**Constraints**:
- Recommended batch size: 100-1000 records for optimal throughput.
- Maximum payload per batch: ~100MB (tunable via server config).

---

### WriteResponse

Server's response to an ingest request. Indicates success, failure, or backpressure.

```protobuf
message WriteResponse {
  enum Status {
    UNKNOWN = 0;
    ACCEPTED = 1;         // Records queued for processing
    REJECTED = 2;         // Records rejected (invalid schema, etc.)
    BACKPRESSURE = 3;     // Service overloaded; retry after delay
  }
  Status status = 1;
  string message = 2;
  int32 records_accepted = 3;
  string error_details = 4;
  int32 retry_after_ms = 5;
}
```

**Status Codes**:

| Status | HTTP Code | Meaning | Client Action |
|--------|-----------|---------|---------------|
| ACCEPTED | 200 OK | Records were accepted and queued. Not yet persisted; waiting for NATS publish. | Safe to consider delivered; NATS handles durability. |
| REJECTED | 400 Bad Request | Records invalid (e.g., missing required fields, malformed protobuf). | Fix payload; do not retry same request. |
| BACKPRESSURE | 429 Too Many Requests | Service queue saturated. | Respect `retry_after_ms`; exponential backoff. |
| UNKNOWN | 500 Internal Server Error | Service error. | Retry with exponential backoff. |

**Response Fields**:

| Field | Description |
|-------|-------------|
| `message` | Human-readable explanation. E.g., "Queue at 85% capacity, retry in 100ms". |
| `records_accepted` | Number of records from batch that were accepted. For single-record requests, 0 or 1. |
| `error_details` | Detailed error info for debugging (e.g., which record failed and why). |
| `retry_after_ms` | Milliseconds to wait before retrying. Used for backpressure (HTTP 429) and exponential backoff. |

---

### BackpressureSignal

Internal message for monitoring queue depth and flow control. Not exposed via API.

```protobuf
message BackpressureSignal {
  int32 queue_depth = 1;
  int32 queue_capacity = 2;
  int32 utilization_percent = 3;
  bool backpressure_active = 4;
  int64 timestamp = 5;
}
```

**Used for**:
- Internal metrics and alerting
- Monitoring dashboards (queue depth trends)
- Deciding when to trigger backpressure to clients

---

## API Contracts

### Ingest Records (HTTP POST)

**Request**:
```
POST /v1/ingest
Content-Type: application/protobuf
Accept: application/protobuf

[binary RecordBatch payload]
```

**Response**:
```
200 OK / 429 Too Many Requests / 400 Bad Request / 500 Internal Server Error
Content-Type: application/protobuf

[binary WriteResponse payload]
```

**Backpressure Behavior**:
- When queue depth > 80% capacity: Return HTTP 429 with `retry_after_ms` in WriteResponse.
- Client should wait `retry_after_ms` before retrying.
- Clients MUST implement exponential backoff to avoid thundering herd.

**Example Client Flow**:
```
1. Client sends RecordBatch
2. Server returns: Status=ACCEPTED, records_accepted=1000, HTTP 200
   → All 1000 records queued and sent to NATS
3. (Later) Server is overloaded: returns Status=BACKPRESSURE, HTTP 429, retry_after_ms=100
   → Client waits 100ms, retries request
4. If backpressure persists, client implements exponential backoff (100ms → 200ms → 400ms → ...)
```

---

### Health Check (HTTP GET)

**Request**:
```
GET /health
```

**Response**:
```
200 OK

{
  "status": "healthy",
  "uptime_seconds": 3600,
  "queue_depth": 150,
  "queue_capacity": 10000,
  "workers_active": 50,
  "nats_connected": true
}
```

---

## Future Extensibility

### Schema Versioning
- Protobuf supports adding new fields with default values; existing clients continue to work.
- To introduce breaking changes, create a new message type (e.g., `RecordV2`) and phase out `Record` over time.

### Field Additions
- Reserved field numbers 5-10 in `Record` for future use.
- When adding: use next available number, update `reserved` directive.

### Metadata Standards
- Suggested standard metadata keys (optional):
  - `event_type` — Classification of event (e.g., "user_click", "api_call")
  - `source_service` — Originating service (e.g., "mobile-app", "backend-service")
  - `region` — Geographic region (e.g., "us-west-2", "eu-central-1")
  - `user_id` — End-user identifier (optional, for privacy-aware workloads)
  - `correlation_id` — Trace correlation ID for distributed tracing

---

## Example Usage

### Sending a Single Record

```go
record := &Record{
  Id:        "record-123",
  Timestamp: 1713607200000,  // 2024-04-20 10:00:00 UTC
  Payload:   []byte(`{"event": "click", "button": "subscribe"}`),
  Metadata: map[string]string{
    "event_type":     "user_click",
    "source_service": "web-app",
    "region":         "us-west-2",
  },
}

batch := &RecordBatch{
  Records: []*Record{record},
}

data, _ := proto.Marshal(batch)
// Send via HTTP POST to /v1/ingest
```

### Batch Insert

```go
batch := &RecordBatch{
  Records: make([]*Record, 1000),
  BatchMetadata: map[string]string{
    "source_batch_id": "batch-20240420-001",
    "priority":        "high",
  },
}

for i := 0; i < 1000; i++ {
  batch.Records[i] = &Record{
    Id:        fmt.Sprintf("record-%d", i),
    Timestamp: time.Now().UnixMilli(),
    Payload:   []byte(eventData),
    Metadata: map[string]string{
      "event_type": "impression",
    },
  }
}
```

---

## Data Constraints

| Constraint | Limit | Notes |
|-----------|-------|-------|
| Record ID length | < 256 bytes | De-duplication key; should be efficiently indexable |
| Metadata keys | < 100 keys per record | Reasonable for filtering/tagging |
| Metadata key length | < 128 bytes | |
| Metadata value length | < 4KB | Avoid storing large data in metadata |
| Payload size | < 10MB | Single record payload limit |
| Batch size | < 100MB | Total serialized RecordBatch size |
| Timestamp range | Unix epoch ± ~300 years | Normal 64-bit int63 constraint |

---

## Storage Guarantees

### Ingestion → NATS
- **Delivery**: At-least-once (NATS JetStream guarantee)
- **Ordering**: Across a single producer to a single subject
- **Durability**: Persisted to disk per NATS configuration

### NATS → Storage Engine
- **Delivery**: At-least-once (consumer acknowledges after successful write)
- **Ordering**: Per-subject ordering maintained
- **Query**: Time-range queries, metadata filtering

---

## Backward Compatibility

All changes must maintain backward compatibility with existing clients:
1. New fields: Added with default values; old clients can ignore.
2. Field removal: Deprecated fields zeroed; reserved to prevent reuse.
3. Enum additions: New enum values have no effect on old clients.
4. Breaking changes: Introduced in new message type; old type deprecated gradually.
