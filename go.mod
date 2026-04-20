module github.com/Steven-Yabann/mini-Rockset

go 1.22

require (
	// Protobuf runtime for Go
	google.golang.org/protobuf v1.34.0

	// NATS Go client (for Phase 3 ingestion service)
	github.com/nats-io/nats.go v1.35.0
	github.com/nats-io/nkeys v0.4.7

	// For HTTP server (Phase 2)
	// Keeping minimal; can add frameworks later if needed
	// Using net/http from stdlib

	// Logging and observability (optional, can add after Phase 1)
	// go.uber.org/zap v1.27.0
	// github.com/prometheus/client_golang v1.19.0
)
