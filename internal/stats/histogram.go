package stats

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"time"
)

const defaultMaxSamples = 10000

// Summary holds computed latency percentiles and aggregate statistics in milliseconds.
type Summary struct {
	Count  int64   `json:"count"`
	MinMs  float64 `json:"min_ms"`
	MeanMs float64 `json:"mean_ms"`
	P50Ms  float64 `json:"p50_ms"`
	P95Ms  float64 `json:"p95_ms"`
	P99Ms  float64 `json:"p99_ms"`
	MaxMs  float64 `json:"max_ms"`
}

// Histogram records operation durations using bounded reservoir sampling
// to compute accurate p50/p95/p99 percentiles without unbounded memory growth.
type Histogram struct {
	maxSamples int
	samples    []float64
	count      int64
	sumNs      float64
	minNs      float64
	maxNs      float64
}

// NewHistogram creates a Histogram with the given reservoir capacity.
// If maxSamples <= 0, defaultMaxSamples (10000) is used.
func NewHistogram(maxSamples int) *Histogram {
	if maxSamples <= 0 {
		maxSamples = defaultMaxSamples
	}
	return &Histogram{
		maxSamples: maxSamples,
		samples:    make([]float64, 0, min(maxSamples, 1024)),
		minNs:      math.MaxFloat64,
	}
}

// Record adds a single duration observation to the histogram.
func (h *Histogram) Record(d time.Duration) {
	ns := float64(d.Nanoseconds())
	if ns < 0 {
		ns = 0
	}
	h.count++
	h.sumNs += ns
	if ns < h.minNs {
		h.minNs = ns
	}
	if ns > h.maxNs {
		h.maxNs = ns
	}

	if len(h.samples) < h.maxSamples {
		h.samples = append(h.samples, ns)
		return
	}
	// Algorithm R reservoir sampling keeps memory bounded at maxSamples.
	j := rand.Int64N(h.count)
	if j < int64(h.maxSamples) {
		h.samples[j] = ns
	}
}

// Merge combines another Histogram's observations into this one.
func (h *Histogram) Merge(other *Histogram) {
	if other == nil || other.count == 0 {
		return
	}
	if h.count == 0 {
		h.minNs = other.minNs
		h.maxNs = other.maxNs
	} else {
		if other.minNs < h.minNs {
			h.minNs = other.minNs
		}
		if other.maxNs > h.maxNs {
			h.maxNs = other.maxNs
		}
	}
	h.count += other.count
	h.sumNs += other.sumNs

	for _, s := range other.samples {
		if len(h.samples) < h.maxSamples {
			h.samples = append(h.samples, s)
		} else {
			j := rand.Int64N(h.count)
			if j < int64(h.maxSamples) {
				h.samples[j] = s
			}
		}
	}
}

// Summarize computes min, mean, p50, p95, p99, and max in milliseconds.
func (h *Histogram) Summarize() Summary {
	if h.count == 0 {
		return Summary{}
	}
	sorted := make([]float64, len(h.samples))
	copy(sorted, h.samples)
	slices.Sort(sorted)

	return Summary{
		Count:  h.count,
		MinMs:  roundMs(h.minNs),
		MeanMs: roundMs(h.sumNs / float64(h.count)),
		P50Ms:  roundMs(percentile(sorted, 0.50)),
		P95Ms:  roundMs(percentile(sorted, 0.95)),
		P99Ms:  roundMs(percentile(sorted, 0.99)),
		MaxMs:  roundMs(h.maxNs),
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	idx := p * float64(n-1)
	lo := int(math.Floor(idx))
	hi := int(math.Ceil(idx))
	if lo == hi {
		return sorted[lo]
	}
	frac := idx - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func roundMs(ns float64) float64 {
	ms := ns / 1e6
	return math.Round(ms*10000) / 10000
}

// SafeHistogram is a concurrency-safe wrapper around Histogram.
type SafeHistogram struct {
	mu sync.Mutex
	h  *Histogram
}

// NewSafeHistogram creates a thread-safe Histogram.
func NewSafeHistogram(maxSamples int) *SafeHistogram {
	return &SafeHistogram{h: NewHistogram(maxSamples)}
}

// Record safely records a duration.
func (s *SafeHistogram) Record(d time.Duration) {
	s.mu.Lock()
	s.h.Record(d)
	s.mu.Unlock()
}

// Summarize safely returns the computed Summary.
func (s *SafeHistogram) Summarize() Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.h.Summarize()
}
