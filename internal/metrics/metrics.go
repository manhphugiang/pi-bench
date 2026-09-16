package metrics

import (
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/manhphugiang/pi-bench/internal/bench"
)

// Recorder wraps a Prometheus registry and benchmark metrics.
// It implements bench.Observer so benchmark runners can stream operation latencies.
type Recorder struct {
	Registry          *prometheus.Registry
	RunsTotal         *prometheus.CounterVec
	RunErrorsTotal    *prometheus.CounterVec
	OpLatencySeconds  *prometheus.HistogramVec
	ThroughputOps     *prometheus.GaugeVec
	ThroughputMB      *prometheus.GaugeVec
	LatencyPercentile *prometheus.GaugeVec
	ActiveRuns        prometheus.Gauge
}

// NewRecorder creates a Recorder with a dedicated Prometheus registry
// containing Go, process, and Pi-Bench collectors.
func NewRecorder() *Recorder {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	r := &Recorder{
		Registry: reg,
		RunsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pibench_runs_total",
			Help: "Total number of completed benchmark runs by suite.",
		}, []string{"suite"}),
		RunErrorsTotal: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "pibench_run_errors_total",
			Help: "Total number of errors observed during benchmark runs by suite.",
		}, []string{"suite"}),
		OpLatencySeconds: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "pibench_op_latency_seconds",
			Help:    "Operation latency distribution in seconds by suite.",
			Buckets: []float64{0.00005, 0.0001, 0.0005, 0.001, 0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5},
		}, []string{"suite"}),
		ThroughputOps: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pibench_throughput_ops_per_sec",
			Help: "Last recorded operations per second by suite.",
		}, []string{"suite"}),
		ThroughputMB: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pibench_throughput_mb_per_sec",
			Help: "Last recorded throughput in MB/s by suite.",
		}, []string{"suite"}),
		LatencyPercentile: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "pibench_latency_percentile_ms",
			Help: "Last recorded latency percentile (p50, p95, p99) in milliseconds by suite.",
		}, []string{"suite", "quantile"}),
		ActiveRuns: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "pibench_active_runs",
			Help: "Number of benchmark runs currently executing.",
		}),
	}

	reg.MustRegister(
		r.RunsTotal,
		r.RunErrorsTotal,
		r.OpLatencySeconds,
		r.ThroughputOps,
		r.ThroughputMB,
		r.LatencyPercentile,
		r.ActiveRuns,
	)
	return r
}

// ObserveOp records a single operation duration for the given suite.
func (r *Recorder) ObserveOp(suite bench.Suite, d time.Duration) {
	r.OpLatencySeconds.WithLabelValues(string(suite)).Observe(d.Seconds())
}

// RecordResult updates summary gauges and counters after a benchmark completes.
func (r *Recorder) RecordResult(res bench.Result) {
	s := string(res.Suite)
	r.RunsTotal.WithLabelValues(s).Inc()
	if res.Errors > 0 {
		r.RunErrorsTotal.WithLabelValues(s).Add(float64(res.Errors))
	}
	r.ThroughputOps.WithLabelValues(s).Set(res.OpsPerSec)
	r.ThroughputMB.WithLabelValues(s).Set(res.MBPerSec)
	r.LatencyPercentile.WithLabelValues(s, "p50").Set(res.Latency.P50Ms)
	r.LatencyPercentile.WithLabelValues(s, "p95").Set(res.Latency.P95Ms)
	r.LatencyPercentile.WithLabelValues(s, "p99").Set(res.Latency.P99Ms)
}

// Handler returns the Prometheus HTTP handler for /metrics.
func (r *Recorder) Handler() http.Handler {
	return promhttp.HandlerFor(r.Registry, promhttp.HandlerOpts{EnableOpenMetrics: true})
}
