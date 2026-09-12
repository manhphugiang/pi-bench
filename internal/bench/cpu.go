package bench

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/manhphugiang/pi-bench/internal/stats"
)

// RunCPU executes a multi-goroutine CPU benchmark combining prime counting
// and SHA-256 hashing per operation batch.
func RunCPU(ctx context.Context, cfg Config, obs Observer) (Result, error) {
	cfg.Normalize()
	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()

	var (
		wg       sync.WaitGroup
		totalOps atomic.Int64
		sink     atomic.Uint64
	)

	hists := make([]*stats.Histogram, cfg.Workers)
	for i := range cfg.Workers {
		hists[i] = stats.NewHistogram(0)
		wg.Add(1)
		go func(workerID int, h *stats.Histogram) {
			defer wg.Done()
			buf := make([]byte, 4096)
			var localAcc uint64
			for round := uint64(0); ; round++ {
				if runCtx.Err() != nil {
					break
				}
				opStart := time.Now()
				primes := countPrimes(2500)
				binary.LittleEndian.PutUint64(buf[:8], round+uint64(workerID))
				sum := sha256.Sum256(buf)
				localAcc += uint64(primes) + binary.LittleEndian.Uint64(sum[:8])
				dur := time.Since(opStart)

				h.Record(dur)
				if obs != nil {
					obs.ObserveOp(SuiteCPU, dur)
				}
				totalOps.Add(1)
			}
			sink.Add(localAcc)
		}(i, hists[i])
	}
	wg.Wait()

	merged := stats.NewHistogram(0)
	for _, h := range hists {
		merged.Merge(h)
	}

	elapsed := time.Since(started)
	ops := totalOps.Load()
	opsPerSec := 0.0
	if elapsed.Seconds() > 0 {
		opsPerSec = float64(ops) / elapsed.Seconds()
	}

	return Result{
		ID:          newRunID(SuiteCPU),
		Suite:       SuiteCPU,
		NodeName:    NodeHostname(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		NumCPU:      runtime.NumCPU(),
		Workers:     cfg.Workers,
		DurationMs:  float64(elapsed.Milliseconds()),
		OpsPerSec:   opsPerSec,
		Latency:     merged.Summarize(),
		StartedAt:   started,
		CompletedAt: time.Now(),
		Details: map[string]any{
			"workload": "prime_sieve_2500+sha256_4k",
			"checksum": sink.Load(),
		},
	}, nil
}

func countPrimes(limit int) int {
	count := 0
	for n := 2; n <= limit; n++ {
		prime := true
		for d := 2; d*d <= n; d++ {
			if n%d == 0 {
				prime = false
				break
			}
		}
		if prime {
			count++
		}
	}
	return count
}
