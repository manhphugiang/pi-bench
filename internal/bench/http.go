package bench

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/manhphugiang/pi-bench/internal/stats"
)

// RunHTTP executes a concurrent HTTP load benchmark against cfg.TargetURL.
func RunHTTP(ctx context.Context, cfg Config, obs Observer) (Result, error) {
	cfg.Normalize()
	if cfg.TargetURL == "" {
		return Result{}, fmt.Errorf("target_url is required for http benchmark")
	}

	started := time.Now()
	runCtx, cancel := context.WithTimeout(ctx, cfg.Duration)
	defer cancel()

	transport := &http.Transport{
		MaxIdleConns:        cfg.Workers * 2,
		MaxIdleConnsPerHost: cfg.Workers * 2,
		IdleConnTimeout:     30 * time.Second,
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   10 * time.Second,
	}
	defer transport.CloseIdleConnections()

	var (
		wg         sync.WaitGroup
		totalOps   atomic.Int64
		totalBytes atomic.Int64
		errCount   atomic.Int64
		status2xx  atomic.Int64
		status4xx  atomic.Int64
		status5xx  atomic.Int64
	)

	hists := make([]*stats.Histogram, cfg.Workers)
	for i := range cfg.Workers {
		hists[i] = stats.NewHistogram(0)
		wg.Add(1)
		go func(h *stats.Histogram) {
			defer wg.Done()
			for {
				if runCtx.Err() != nil {
					break
				}
				req, err := http.NewRequestWithContext(runCtx, http.MethodGet, cfg.TargetURL, nil)
				if err != nil {
					errCount.Add(1)
					continue
				}
				opStart := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					if runCtx.Err() == nil {
						errCount.Add(1)
					}
					continue
				}
				n, copyErr := io.Copy(io.Discard, resp.Body)
				_ = resp.Body.Close()
				dur := time.Since(opStart)

				if copyErr != nil {
					errCount.Add(1)
				} else {
					totalBytes.Add(n)
				}
				switch {
				case resp.StatusCode >= 200 && resp.StatusCode < 300:
					status2xx.Add(1)
				case resp.StatusCode >= 400 && resp.StatusCode < 500:
					status4xx.Add(1)
				case resp.StatusCode >= 500:
					status5xx.Add(1)
				}

				h.Record(dur)
				if obs != nil {
					obs.ObserveOp(SuiteHTTP, dur)
				}
				totalOps.Add(1)
			}
		}(hists[i])
	}
	wg.Wait()

	merged := stats.NewHistogram(0)
	for _, h := range hists {
		merged.Merge(h)
	}

	elapsed := time.Since(started)
	ops := totalOps.Load()
	bytes := totalBytes.Load()
	sec := elapsed.Seconds()
	opsPerSec, mbPerSec := 0.0, 0.0
	if sec > 0 {
		opsPerSec = float64(ops) / sec
		mbPerSec = float64(bytes) / (1024 * 1024) / sec
	}

	return Result{
		ID:          newRunID(SuiteHTTP),
		Suite:       SuiteHTTP,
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
			"target_url": cfg.TargetURL,
			"status_2xx": status2xx.Load(),
			"status_4xx": status4xx.Load(),
			"status_5xx": status5xx.Load(),
		},
	}, nil
}
