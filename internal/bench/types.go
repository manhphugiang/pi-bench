package bench

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/manhphugiang/pi-bench/internal/stats"
)

// Suite identifies a benchmark workload type.
type Suite string

const (
	SuiteCPU    Suite = "cpu"
	SuiteMemory Suite = "memory"
	SuiteDisk   Suite = "disk"
	SuiteHTTP   Suite = "http"
)

// Observer receives real-time per-operation latency samples during a benchmark run.
type Observer interface {
	ObserveOp(suite Suite, d time.Duration)
}

// Config parameterizes a benchmark run.
type Config struct {
	Suite       Suite         `json:"suite"`
	Workers     int           `json:"workers"`
	Duration    time.Duration `json:"duration"`
	TargetURL   string        `json:"target_url,omitempty"`
	DiskDir     string        `json:"disk_dir,omitempty"`
	BlockSizeKB int           `json:"block_size_kb,omitempty"`
	MemSizeMB   int           `json:"mem_size_mb,omitempty"`
}

// Normalize applies sensible defaults to Config.
func (c *Config) Normalize() {
	if c.Workers <= 0 {
		c.Workers = runtime.NumCPU()
	}
	if c.Workers > 256 {
		c.Workers = 256
	}
	if c.Duration <= 0 {
		c.Duration = 3 * time.Second
	}
	if c.Duration > 5*time.Minute {
		c.Duration = 5 * time.Minute
	}
	if c.BlockSizeKB <= 0 {
		c.BlockSizeKB = 64
	}
	if c.MemSizeMB <= 0 {
		c.MemSizeMB = 16
	}
	if c.DiskDir == "" {
		c.DiskDir = os.TempDir()
	}
}

// Result captures the outcome of a completed benchmark run.
type Result struct {
	ID          string         `json:"id"`
	Suite       Suite          `json:"suite"`
	NodeName    string         `json:"node_name"`
	OS          string         `json:"os"`
	Arch        string         `json:"arch"`
	NumCPU      int            `json:"num_cpu"`
	Workers     int            `json:"workers"`
	DurationMs  float64        `json:"duration_ms"`
	OpsPerSec   float64        `json:"ops_per_sec"`
	MBPerSec    float64        `json:"mb_per_sec,omitempty"`
	BytesTotal  int64          `json:"bytes_total,omitempty"`
	Errors      int64          `json:"errors"`
	Latency     stats.Summary  `json:"latency"`
	StartedAt   time.Time      `json:"started_at"`
	CompletedAt time.Time      `json:"completed_at"`
	Details     map[string]any `json:"details,omitempty"`
}

// NodeHostname returns the current host name, falling back to "unknown".
func NodeHostname() string {
	if n := os.Getenv("NODE_NAME"); n != "" {
		return n
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		return h
	}
	return "unknown"
}

func newRunID(suite Suite) string {
	return fmt.Sprintf("%s-%d", suite, time.Now().UnixNano())
}

// Run executes the configured benchmark suite.
func Run(ctx context.Context, cfg Config, obs Observer) (Result, error) {
	cfg.Normalize()
	switch cfg.Suite {
	case SuiteCPU:
		return RunCPU(ctx, cfg, obs)
	case SuiteMemory:
		return RunMemory(ctx, cfg, obs)
	case SuiteDisk:
		return RunDisk(ctx, cfg, obs)
	case SuiteHTTP:
		return RunHTTP(ctx, cfg, obs)
	default:
		return Result{}, fmt.Errorf("unknown benchmark suite %q", cfg.Suite)
	}
}
