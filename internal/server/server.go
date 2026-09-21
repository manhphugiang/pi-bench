package server

import (
	"embed"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"runtime"
	"sync"
	"time"

	"github.com/manhphugiang/pi-bench/internal/bench"
	"github.com/manhphugiang/pi-bench/internal/metrics"
)

//go:embed web/index.html
var webFS embed.FS

const maxStoredRuns = 50

// Config configures the Pi-Bench HTTP server.
type Config struct {
	Addr    string
	DiskDir string
	Logger  *slog.Logger
}

// Server serves the Pi-Bench dashboard UI, REST API, Prometheus /metrics, and pprof endpoints.
type Server struct {
	cfg       Config
	logger    *slog.Logger
	metrics   *metrics.Recorder
	startedAt time.Time
	mux       *http.ServeMux

	mu   sync.RWMutex
	runs []bench.Result
}

// New constructs a configured Server with all routes registered.
func New(cfg Config, rec *metrics.Recorder) *Server {
	if cfg.Addr == "" {
		cfg.Addr = ":8080"
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if rec == nil {
		rec = metrics.NewRecorder()
	}

	s := &Server{
		cfg:       cfg,
		logger:    cfg.Logger,
		metrics:   rec,
		startedAt: time.Now(),
		mux:       http.NewServeMux(),
		runs:      make([]bench.Result, 0, maxStoredRuns),
	}
	s.registerRoutes()
	return s
}

func (s *Server) registerRoutes() {
	sub, _ := fs.Sub(webFS, "web")
	fileServer := http.FileServer(http.FS(sub))

	s.mux.Handle("/", fileServer)
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /readyz", s.handleHealth)
	s.mux.HandleFunc("GET /api/info", s.handleInfo)
	s.mux.HandleFunc("GET /api/runs", s.handleRuns)
	s.mux.HandleFunc("POST /api/bench", s.handleBench)
	s.mux.HandleFunc("GET /api/echo", s.handleEcho)
	s.mux.Handle("GET /metrics", s.metrics.Handler())

	// pprof endpoints
	s.mux.HandleFunc("/debug/pprof/", pprof.Index)
	s.mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	s.mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	s.mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	s.mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.mux
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status": "ok",
		"node":   bench.NodeHostname(),
	})
}

func (s *Server) handleEcho(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`{"ok":true}`))
}

func (s *Server) handleInfo(w http.ResponseWriter, _ *http.Request) {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)

	writeJSON(w, http.StatusOK, map[string]any{
		"node_name":     bench.NodeHostname(),
		"os":            runtime.GOOS,
		"arch":          runtime.GOARCH,
		"num_cpu":       runtime.NumCPU(),
		"go_version":    runtime.Version(),
		"goroutines":    runtime.NumGoroutine(),
		"heap_alloc_mb": float64(ms.HeapAlloc) / (1024 * 1024),
		"uptime_sec":    time.Since(s.startedAt).Seconds(),
	})
}

func (s *Server) handleRuns(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	out := make([]bench.Result, len(s.runs))
	copy(out, s.runs)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, out)
}

type benchRequest struct {
	Suite       bench.Suite `json:"suite"`
	Workers     int         `json:"workers"`
	DurationSec int         `json:"duration_sec"`
	TargetURL   string      `json:"target_url"`
	BlockSizeKB int         `json:"block_size_kb"`
	MemSizeMB   int         `json:"mem_size_mb"`
}

func (s *Server) handleBench(w http.ResponseWriter, r *http.Request) {
	var req benchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid JSON payload", http.StatusBadRequest)
		return
	}

	target := req.TargetURL
	if req.Suite == bench.SuiteHTTP && target == "" {
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		target = scheme + "://" + r.Host + "/api/echo"
	}

	cfg := bench.Config{
		Suite:       req.Suite,
		Workers:     req.Workers,
		Duration:    time.Duration(req.DurationSec) * time.Second,
		TargetURL:   target,
		DiskDir:     s.cfg.DiskDir,
		BlockSizeKB: req.BlockSizeKB,
		MemSizeMB:   req.MemSizeMB,
	}

	s.metrics.ActiveRuns.Inc()
	defer s.metrics.ActiveRuns.Dec()

	res, err := bench.Run(r.Context(), cfg, s.metrics)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}

	s.metrics.RecordResult(res)
	s.appendRun(res)
	s.logger.Info("benchmark completed",
		"suite", res.Suite,
		"workers", res.Workers,
		"ops_per_sec", res.OpsPerSec,
		"p99_ms", res.Latency.P99Ms,
	)
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) appendRun(res bench.Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.runs = append([]bench.Result{res}, s.runs...)
	if len(s.runs) > maxStoredRuns {
		s.runs = s.runs[:maxStoredRuns]
	}
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
