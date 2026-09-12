package bench

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/manhphugiang/pi-bench/internal/stats"
)

// RunMemory executes a multi-goroutine memory bandwidth and access benchmark.
// Each worker allocates a buffer of MemSizeMB/Workers (at least 1MB) and performs
// sequential write + strided read passes while measuring per-pass latency and MB/s.
func RunMemory(ctx context.Context, cfg Config, obs Observer) (Result, error) {
	cfg.Normalize()
	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()

	perWorkerMB := max(1, cfg.MemSizeMB/cfg.Workers)
	bufBytes := perWorkerMB * 1024 * 1024

	var (
		wg         sync.WaitGroup
		totalBytes atomic.Int64
		totalOps   atomic.Int64
		sink       atomic.Uint64
	)

	hists := make([]*stats.Histogram, cfg.Workers)
	for i := range cfg.Workers {
		hists[i] = stats.NewHistogram(0)
		wg.Add(1)
		go func(workerID int, h *stats.Histogram) {
			defer wg.Done()
			buf := make([]byte, bufBytes)
			var acc uint64
			for pass := 0; ; pass++ {
				if runCtx.Err() != nil {
					break
				}
				opStart := time.Now()
				fill := byte((pass + workerID) & 0xff)
				// Sequential write stride (64-byte cache line)
				for idx := 0; idx < len(buf); idx += 64 {
					buf[idx] = fill
				}
				// Sequential read pass
				for idx := 0; idx < len(buf); idx += 64 {
					acc += uint64(buf[idx])
				}
				dur := time.Since(opStart)

				h.Record(dur)
				if obs != nil {
					obs.ObserveOp(SuiteMemory, dur)
				}
				totalOps.Add(1)
				totalBytes.Add(int64(bufBytes * 2))
			}
			sink.Add(acc)
		}(i, hists[i])
	}
	wg.Wait()

	merged := stats.NewHistogram(0)
	for _, h := range hists {
		merged.Merge(h)
	}

	elapsed := time.Since(started)
	bytes := totalBytes.Load()
	ops := totalOps.Load()
	sec := elapsed.Seconds()
	opsPerSec, mbPerSec := 0.0, 0.0
	if sec > 0 {
		opsPerSec = float64(ops) / sec
		mbPerSec = float64(bytes) / (1024 * 1024) / sec
	}

	return Result{
		ID:          newRunID(SuiteMemory),
		Suite:       SuiteMemory,
		NodeName:    NodeHostname(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		NumCPU:      runtime.NumCPU(),
		Workers:     cfg.Workers,
		DurationMs:  float64(elapsed.Milliseconds()),
		OpsPerSec:   opsPerSec,
		MBPerSec:    mbPerSec,
		BytesTotal:  bytes,
		Latency:     merged.Summarize(),
		StartedAt:   started,
		CompletedAt: time.Now(),
		Details: map[string]any{
			"buffer_mb_per_worker": perWorkerMB,
			"checksum":             sink.Load(),
		},
	}, nil
}
