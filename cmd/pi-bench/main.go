package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/manhphugiang/pi-bench/internal/bench"
	"github.com/manhphugiang/pi-bench/internal/metrics"
	"github.com/manhphugiang/pi-bench/internal/server"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "run" {
		if err := runCLI(os.Args[2:]); err != nil {
			fmt.Fprintf(os.Stderr, "pi-bench run: %v\n", err)
			os.Exit(1)
		}
		return
	}

	args := os.Args[1:]
	if len(args) > 0 && args[0] == "serve" {
		args = args[1:]
	}
	if err := serveCLI(args); err != nil {
		fmt.Fprintf(os.Stderr, "pi-bench serve: %v\n", err)
		os.Exit(1)
	}
}

func serveCLI(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	defaultAddr := ":8080"
	if p := os.Getenv("PORT"); p != "" {
		if !strings.HasPrefix(p, ":") {
			p = ":" + p
		}
		defaultAddr = p
	}
	addr := fs.String("addr", defaultAddr, "HTTP listen address")
	diskDir := fs.String("disk-dir", os.TempDir(), "Directory for disk benchmark scratch files")
	_ = fs.Parse(args)

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	rec := metrics.NewRecorder()
	srv := server.New(server.Config{
		Addr:    *addr,
		DiskDir: *diskDir,
		Logger:  logger,
	}, rec)

	httpSrv := &http.Server{
		Addr:              *addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("starting pi-bench server", "addr", *addr, "node", bench.NodeHostname())
		if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutting down pi-bench server")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return httpSrv.Shutdown(shutdownCtx)
	}
}

func runCLI(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	suite := fs.String("suite", "cpu", "Benchmark suite: cpu, memory, disk, http, or all")
	workers := fs.Int("workers", 0, "Number of concurrent workers (default NumCPU)")
	duration := fs.Duration("duration", 3*time.Second, "Benchmark duration per suite")
	targetURL := fs.String("target", "", "Target URL for http suite")
	diskDir := fs.String("disk-dir", os.TempDir(), "Directory for disk benchmark scratch files")
	blockKB := fs.Int("block-kb", 64, "Block size in KB for disk suite")
	memMB := fs.Int("mem-mb", 16, "Total memory buffer in MB for memory suite")
	output := fs.String("output", "json", "Output format: json or text")
	outFile := fs.String("out-file", "", "Optional path to write JSON results (for Argo Workflows outputs)")
	_ = fs.Parse(args)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var suites []bench.Suite
	if *suite == "all" {
		suites = []bench.Suite{bench.SuiteCPU, bench.SuiteMemory, bench.SuiteDisk}
		if *targetURL != "" {
			suites = append(suites, bench.SuiteHTTP)
		}
	} else {
		suites = []bench.Suite{bench.Suite(*suite)}
	}

	results := make([]bench.Result, 0, len(suites))
	for _, s := range suites {
		res, err := bench.Run(ctx, bench.Config{
			Suite:       s,
			Workers:     *workers,
			Duration:    *duration,
			TargetURL:   *targetURL,
			DiskDir:     *diskDir,
			BlockSizeKB: *blockKB,
			MemSizeMB:   *memMB,
		}, nil)
		if err != nil {
			return err
		}
		results = append(results, res)
	}

	var payload any = results
	if len(results) == 1 {
		payload = results[0]
	}

	encoded, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}

	if *outFile != "" {
		if err := os.WriteFile(*outFile, encoded, 0o644); err != nil {
			return fmt.Errorf("write out-file: %w", err)
		}
	}

	if *output == "text" {
		for _, r := range results {
			fmt.Printf("[%s] node=%s workers=%d ops/s=%.1f mb/s=%.1f p50=%.3fms p95=%.3fms p99=%.3fms errors=%d\n",
				r.Suite, r.NodeName, r.Workers, r.OpsPerSec, r.MBPerSec,
				r.Latency.P50Ms, r.Latency.P95Ms, r.Latency.P99Ms, r.Errors)
		}
		return nil
	}

	fmt.Println(string(encoded))
	return nil
}
