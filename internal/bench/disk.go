package bench

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/manhphugiang/pi-bench/internal/stats"
)

// RunDisk executes a multi-goroutine disk I/O benchmark (write + fsync + read)
// in cfg.DiskDir using blocks of cfg.BlockSizeKB. Temporary files are removed on exit.
func RunDisk(ctx context.Context, cfg Config, obs Observer) (Result, error) {
	cfg.Normalize()
	if err := os.MkdirAll(cfg.DiskDir, 0o755); err != nil {
		return Result{}, fmt.Errorf("create disk benchmark dir: %w", err)
	}

	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()

	blockSize := cfg.BlockSizeKB * 1024
	const blocksPerCycle = 32

	var (
		wg         sync.WaitGroup
		totalOps   atomic.Int64
		totalBytes atomic.Int64
		errCount   atomic.Int64
	)

	hists := make([]*stats.Histogram, cfg.Workers)
	for i := range cfg.Workers {
		hists[i] = stats.NewHistogram(0)
		wg.Add(1)
		go func(workerID int, h *stats.Histogram) {
			defer wg.Done()
			payload := make([]byte, blockSize)
			_, _ = rand.Read(payload)
			readBuf := make([]byte, blockSize)

			path := filepath.Join(cfg.DiskDir, fmt.Sprintf("pibench-%d-%d.tmp", started.UnixNano(), workerID))
			f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|os.O_TRUNC, 0o600)
			if err != nil {
				errCount.Add(1)
				return
			}
			defer func() {
				_ = f.Close()
				_ = os.Remove(path)
			}()

			for cycle := 0; ; cycle++ {
				if runCtx.Err() != nil {
					break
				}
				// Write phase
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					errCount.Add(1)
					continue
				}
				for b := 0; b < blocksPerCycle && runCtx.Err() == nil; b++ {
					opStart := time.Now()
					n, err := f.Write(payload)
					if err != nil {
						errCount.Add(1)
						break
					}
					dur := time.Since(opStart)
					h.Record(dur)
					if obs != nil {
						obs.ObserveOp(SuiteDisk, dur)
					}
					totalOps.Add(1)
					totalBytes.Add(int64(n))
				}
				_ = f.Sync()

				// Read phase
				if _, err := f.Seek(0, io.SeekStart); err != nil {
					errCount.Add(1)
					continue
				}
				for b := 0; b < blocksPerCycle && runCtx.Err() == nil; b++ {
					opStart := time.Now()
					n, err := io.ReadFull(f, readBuf)
					if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
						errCount.Add(1)
						break
					}
					dur := time.Since(opStart)
					h.Record(dur)
					if obs != nil {
						obs.ObserveOp(SuiteDisk, dur)
					}
					totalOps.Add(1)
					totalBytes.Add(int64(n))
				}
			}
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
		ID:          newRunID(SuiteDisk),
		Suite:       SuiteDisk,
		NodeName:    NodeHostname(),
		OS:          runtime.GOOS,
		Arch:        runtime.GOARCH,
		NumCPU:      runtime.NumCPU(),
		Workers:     cfg.Workers,
		DurationMs:  float64(elapsed.Milliseconds()),
		OpsPerSec:   opsPerSec,
		MBPerSec:    mbPerSec,
		BytesTotal:  bytes,
		Errors:      errCount.Load(),
		Latency:     merged.Summarize(),
		StartedAt:   started,
		CompletedAt: time.Now(),
		Details: map[string]any{
			"disk_dir":      cfg.DiskDir,
			"block_size_kb": cfg.BlockSizeKB,
		},
	}, nil
}
