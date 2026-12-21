package scaletest

import (
	"os"
	"runtime"
	"testing"
	"time"
)

// Cost holds the mean allocations, allocated bytes and elapsed time per
// call, and the total number of calls in the sample.
type Cost struct {
	Allocs, Bytes float64
	Time          time.Duration
	Calls         int64
}

// Sampling selects how many times a measured operation runs. At most one
// field may be positive. The zero value samples for at least 50ms.
type Sampling struct {
	// MinTime repeats the operation until this interval has elapsed.
	MinTime time.Duration
	// Runs selects an exact number of calls.
	Runs int64
}

const defaultMinTime = 50 * time.Millisecond

func (s Sampling) resolve(tb testing.TB) Sampling {
	tb.Helper()
	if s.MinTime < 0 || s.Runs < 0 || s.MinTime > 0 && s.Runs > 0 {
		tb.Fatal("scaletest: Sampling MinTime and Runs must be nonnegative and cannot both be set")
	}
	if s.MinTime == 0 && s.Runs == 0 {
		s.MinTime = defaultMinTime
	}
	return s
}

// Measure collects process-wide allocation counters and monotonic elapsed
// time for op, sampled as s selects. Call on the serial test or benchmark
// goroutine and keep unrelated allocating goroutines idle while sampling.
func Measure(tb testing.TB, op func(), s Sampling) Cost {
	tb.Helper()
	if op == nil {
		tb.Fatal("scaletest: Measure requires an operation")
	}
	s = s.resolve(tb)
	serial(tb)
	return sample(op, s)
}

// Setenv enforces testing's exclusion in both directions, including parallel
// ancestors. The dedicated key is restored by testing when the test exits.
func serial(tb testing.TB) {
	tb.Helper()
	const key = "SCALETEST_SERIAL"
	defer func() {
		if reason := recover(); reason != nil {
			tb.Fatalf("scaletest: measurement requires a serial test: %v", reason)
		}
	}()
	tb.Setenv(key, os.Getenv(key))
}

// sample requires a resolved Sampling: exactly one field positive.
func sample(op func(), s Sampling) Cost {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	calls := s.Runs
	var elapsed time.Duration
	if calls > 0 {
		for range calls {
			op()
		}
		elapsed = time.Since(start)
	} else {
		for elapsed < s.MinTime {
			op()
			calls++
			elapsed = time.Since(start)
		}
	}
	runtime.ReadMemStats(&after)
	return Cost{
		Allocs: float64(after.Mallocs-before.Mallocs) / float64(calls),
		Bytes:  float64(after.TotalAlloc-before.TotalAlloc) / float64(calls),
		Time:   elapsed / time.Duration(calls),
		Calls:  calls,
	}
}

// HeapAlloc samples process-wide allocated heap bytes after two GC cycles.
// Its signed result permits negative deltas when objects have been freed.
// Use runtime.KeepAlive after sampling objects whose retention is measured.
func HeapAlloc() int64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return int64(m.HeapAlloc) //nolint:gosec // The addressable Go heap fits in a signed byte count.
}
