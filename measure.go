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

// Measure collects process-wide allocation counters and monotonic elapsed
// time. A zero minTime runs op exactly once. A positive duration repeats it
// until that interval has elapsed. Call on the serial test or benchmark
// goroutine and keep unrelated allocating goroutines idle while sampling.
func Measure(tb testing.TB, op func(), minTime time.Duration) Cost {
	tb.Helper()
	if op == nil || minTime < 0 {
		tb.Fatal("scaletest: Measure requires an operation and a nonnegative duration")
	}
	serial(tb)
	return sample(op, minTime, 0)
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

func sample(op func(), minTime time.Duration, runs int64) Cost {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	var calls int64
	var elapsed time.Duration
	for {
		op()
		calls++
		elapsed = time.Since(start)
		if calls == runs || (runs == 0 && elapsed >= minTime) {
			break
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
