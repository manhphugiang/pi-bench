package stats

import (
	"sync"
	"testing"
	"time"
)

func TestHistogramEmpty(t *testing.T) {
	h := NewHistogram(100)
	s := h.Summarize()
	if s.Count != 0 || s.P50Ms != 0 || s.P99Ms != 0 {
		t.Fatalf("expected empty summary, got %+v", s)
	}
}

func TestHistogramPercentiles(t *testing.T) {
	h := NewHistogram(1000)
	for i := 1; i <= 100; i++ {
		h.Record(time.Duration(i) * time.Millisecond)
	}
	s := h.Summarize()
	if s.Count != 100 {
		t.Fatalf("expected count=100, got %d", s.Count)
	}
	if s.MinMs != 1 || s.MaxMs != 100 {
		t.Fatalf("expected min=1 max=100, got min=%v max=%v", s.MinMs, s.MaxMs)
	}
	if s.P50Ms < 50 || s.P50Ms > 51 {
		t.Fatalf("unexpected p50: %v", s.P50Ms)
	}
	if s.P95Ms < 95 || s.P95Ms > 96 {
		t.Fatalf("unexpected p95: %v", s.P95Ms)
	}
	if s.P99Ms < 99 || s.P99Ms > 100 {
		t.Fatalf("unexpected p99: %v", s.P99Ms)
	}
}

func TestHistogramReservoirAndMerge(t *testing.T) {
	h1 := NewHistogram(50)
	h2 := NewHistogram(50)
	for i := 0; i < 200; i++ {
		h1.Record(time.Millisecond)
		h2.Record(2 * time.Millisecond)
	}
	if len(h1.samples) != 50 {
		t.Fatalf("expected reservoir capped at 50, got %d", len(h1.samples))
	}
	h1.Merge(h2)
	s := h1.Summarize()
	if s.Count != 400 {
		t.Fatalf("expected merged count=400, got %d", s.Count)
	}
	if s.MinMs != 1 || s.MaxMs != 2 {
		t.Fatalf("expected min=1 max=2, got min=%v max=%v", s.MinMs, s.MaxMs)
	}
}

func TestSafeHistogramConcurrent(t *testing.T) {
	sh := NewSafeHistogram(500)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				sh.Record(time.Millisecond)
			}
		}()
	}
	wg.Wait()
	if got := sh.Summarize().Count; got != 800 {
		t.Fatalf("expected count=800, got %d", got)
	}
}

func BenchmarkHistogramRecord(b *testing.B) {
	h := NewHistogram(10000)
	d := 250 * time.Microsecond
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		h.Record(d)
	}
}
