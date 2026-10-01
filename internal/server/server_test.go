package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/manhphugiang/pi-bench/internal/bench"
	"github.com/manhphugiang/pi-bench/internal/metrics"
)

func TestServerEndpoints(t *testing.T) {
	srv := New(Config{DiskDir: t.TempDir()}, metrics.NewRecorder())
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	for _, path := range []string{"/", "/healthz", "/readyz", "/api/info", "/api/echo", "/debug/pprof/"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s expected 200, got %d", path, resp.StatusCode)
		}
	}

	// Trigger a short CPU benchmark via POST /api/bench
	body := bytes.NewBufferString(`{"suite":"cpu","workers":2,"duration_sec":1}`)
	resp, err := http.Post(ts.URL+"/api/bench", "application/json", body)
	if err != nil {
		t.Fatalf("POST /api/bench failed: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/bench expected 200, got %d", resp.StatusCode)
	}

	var res bench.Result
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode bench result: %v", err)
	}
	if res.Suite != bench.SuiteCPU || res.OpsPerSec <= 0 {
		t.Fatalf("unexpected bench result: %+v", res)
	}

	// Verify /api/runs lists the completed run
	runsResp, err := http.Get(ts.URL + "/api/runs")
	if err != nil {
		t.Fatalf("GET /api/runs failed: %v", err)
	}
	defer runsResp.Body.Close()
	var runs []bench.Result
	if err := json.NewDecoder(runsResp.Body).Decode(&runs); err != nil {
		t.Fatalf("decode /api/runs: %v", err)
	}
	if len(runs) != 1 {
		t.Fatalf("expected 1 recorded run, got %d", len(runs))
	}

	// Verify /metrics exports pibench_runs_total
	mResp, err := http.Get(ts.URL + "/metrics")
	if err != nil {
		t.Fatalf("GET /metrics failed: %v", err)
	}
	defer mResp.Body.Close()
	buf := new(bytes.Buffer)
	_, _ = buf.ReadFrom(mResp.Body)
	if !strings.Contains(buf.String(), "pibench_runs_total") {
		t.Fatalf("expected pibench_runs_total in /metrics output")
	}
}
