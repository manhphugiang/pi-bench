package bench

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"
)

func TestRunCPU(t *testing.T) {
	res, err := Run(context.Background(), Config{
		Suite:    SuiteCPU,
		Workers:  2,
		Duration: 150 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatalf("RunCPU failed: %v", err)
	}
	if res.OpsPerSec <= 0 || res.Latency.Count <= 0 {
		t.Fatalf("expected positive ops/sec and count, got %+v", res)
	}
}

func TestRunMemory(t *testing.T) {
	res, err := Run(context.Background(), Config{
		Suite:     SuiteMemory,
		Workers:   2,
		Duration:  150 * time.Millisecond,
		MemSizeMB: 4,
	}, nil)
	if err != nil {
		t.Fatalf("RunMemory failed: %v", err)
	}
	if res.MBPerSec <= 0 || res.BytesTotal <= 0 {
		t.Fatalf("expected positive MB/s and bytes, got %+v", res)
	}
}

func TestRunDisk(t *testing.T) {
	dir := t.TempDir()
	res, err := Run(context.Background(), Config{
		Suite:       SuiteDisk,
		Workers:     2,
		Duration:    150 * time.Millisecond,
		DiskDir:     dir,
		BlockSizeKB: 16,
	}, nil)
	if err != nil {
		t.Fatalf("RunDisk failed: %v", err)
	}
	if res.OpsPerSec <= 0 || res.BytesTotal <= 0 {
		t.Fatalf("expected positive ops and bytes, got %+v", res)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected temp files to be cleaned up, found %d", len(entries))
	}
}

func TestRunHTTP(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("pong"))
	}))
	defer ts.Close()

	res, err := Run(context.Background(), Config{
		Suite:     SuiteHTTP,
		Workers:   2,
		Duration:  150 * time.Millisecond,
		TargetURL: ts.URL,
	}, nil)
	if err != nil {
		t.Fatalf("RunHTTP failed: %v", err)
	}
	if res.OpsPerSec <= 0 || res.Errors != 0 {
		t.Fatalf("expected positive ops and 0 errors, got %+v", res)
	}
}

func TestRunInvalidConfig(t *testing.T) {
	if _, err := Run(context.Background(), Config{Suite: "bogus"}, nil); err == nil {
		t.Fatal("expected error for unknown suite")
	}
	if _, err := Run(context.Background(), Config{Suite: SuiteHTTP}, nil); err == nil {
		t.Fatal("expected error for missing target_url")
	}
}

func BenchmarkCPUWorkload(b *testing.B) {
	for i := 0; i < b.N; i++ {
		if countPrimes(1000) == 0 {
			b.Fatal("unexpected zero primes")
		}
	}
}
