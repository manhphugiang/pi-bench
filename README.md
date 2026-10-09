# Pi-Bench

Cluster Benchmark & Load Suite in Go featuring CPU, memory, disk I/O, and HTTP load benchmarks, p50/p95/p99 latency histograms, `pprof` profiling endpoints, an embedded web dashboard, Prometheus `/metrics`, and a node-pinned CLI runner for Argo Workflows fan-out.

## Quick Start

### Server Mode (Web UI + API + Prometheus + pprof on `:8080`)
```bash
go run ./cmd/pi-bench serve --addr :8080
```

Endpoints:
- `GET /` — Interactive Web Dashboard
- `GET /api/info` — Node & Go runtime telemetry
- `GET /api/runs` — Recent benchmark results
- `POST /api/bench` — Trigger `cpu`, `memory`, `disk`, or `http` benchmark
- `GET /api/echo` — Lightweight HTTP load target
- `GET /metrics` — Prometheus metrics (`pibench_runs_total`, `pibench_op_latency_seconds`, `pibench_latency_percentile_ms`, `pibench_throughput_ops_per_sec`, `pibench_throughput_mb_per_sec`)
- `GET /debug/pprof/` — Go `pprof` profiling endpoints
- `GET /healthz`, `GET /readyz` — Health probes

### Worker / Runner CLI Mode (Argo Workflows Node-Pinned Fan-Out)
```bash
go run ./cmd/pi-bench run --suite all --workers 4 --duration 5s --output json --out-file /tmp/result.json
```

## Testing & Benchmarks
```bash
go test -v -race ./...
go test -bench=. ./...
```

## Container Image
Multi-arch image (`linux/amd64`, `linux/arm64`) published to `ghcr.io/manhphugiang/pi-bench:latest`.
