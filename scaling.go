package scaletest

import (
	"math"
	"testing"
	"time"
)

// Bound limits the large cost to smallCost × (Factor + Log × log2(sizeRatio))
// + Abs. Coefficients must be finite and nonnegative. Abs is measured in
// allocations, bytes or nanoseconds per call. Bound{} requires zero cost.
type Bound struct {
	Factor, Log, Abs float64
}

func (b Bound) valid() bool {
	for _, x := range [...]float64{b.Factor, b.Log, b.Abs} {
		if x < 0 || math.IsNaN(x) || math.IsInf(x, 1) {
			return false
		}
	}
	return true
}

func (b Bound) limit(smallCost, ratio float64) float64 {
	if smallCost == 0 {
		return b.Abs
	}
	return smallCost*(b.Factor+b.Log*math.Log2(ratio)) + b.Abs
}

// Scaling configures growth assertions. The zero value checks allocations.
type Scaling struct {
	// Allocs defaults to Factor 2, Log 1, Abs 16. Bytes is optional.
	Allocs, Bytes *Bound
	// Time defaults to Factor 4, Log 2 when TimeCheck is enabled.
	Time *Bound
	// MinTime sets the sampling time per size. If MinTime and Runs are both
	// zero, each size is measured for at least 50ms.
	MinTime time.Duration
	// Runs selects an exact number of calls per size instead of a duration.
	// Only one of Runs and MinTime may be positive.
	Runs int64
	// TimeCheck enables the timing assertion. Host load can affect this measurement.
	TimeCheck bool
}

// AssertScaling measures the entire operation f(n) at each size, requiring
// 0 < small < large. The test and its ancestors must run serially.
func AssertScaling(tb testing.TB, f func(n int), small, large int, opts Scaling) {
	tb.Helper()
	if f == nil {
		tb.Fatal("scaletest: missing operation")
	}
	AssertScalingOp(tb, func(n int) func() { return func() { f(n) } }, small, large, opts)
}

// AssertScalingOp calls prepare once per size, outside the measurement. Its
// returned operation must support repeated calls on the same state. Log output
// includes both measured costs. Register fixture cleanup with tb.Cleanup.
func AssertScalingOp(tb testing.TB, prepare func(n int) func(), small, large int, opts Scaling) {
	tb.Helper()
	if small <= 0 || large <= small {
		tb.Fatalf("scaletest: sizes %d, %d: want 0 < small < large", small, large)
	}
	if prepare == nil || opts.MinTime < 0 {
		tb.Fatal("scaletest: prepare is required and MinTime must be nonnegative")
	}
	if opts.Runs < 0 || opts.Runs > 0 && opts.MinTime > 0 {
		tb.Fatal("scaletest: Runs must be nonnegative and cannot be combined with MinTime")
	}
	if opts.MinTime == 0 && opts.Runs == 0 {
		const defaultDuration = 50 * time.Millisecond
		opts.MinTime = defaultDuration
	}
	if opts.Allocs == nil {
		const factor, logSlope, slack = 2, 1, 16
		opts.Allocs = &Bound{Factor: factor, Log: logSlope, Abs: slack}
	}
	if opts.Time == nil && opts.TimeCheck {
		const factor, logSlope = 4, 2
		opts.Time = &Bound{Factor: factor, Log: logSlope}
	}
	for _, b := range [...]*Bound{opts.Allocs, opts.Bytes, opts.Time} {
		if b != nil && !b.valid() {
			tb.Fatal("scaletest: bound coefficients must be finite and nonnegative")
		}
	}
	serial(tb)
	at := func(n int) Cost {
		tb.Helper()
		op := prepare(n)
		if op == nil {
			tb.Fatalf("scaletest: prepare(%d) returned a nil operation", n)
		}
		c := sample(op, opts.MinTime, opts.Runs)
		tb.Logf("n=%d: %.2f allocs/op, %.2f bytes/op, %v/op (%d calls)", n, c.Allocs, c.Bytes, c.Time, c.Calls)
		return c
	}
	a, b := at(small), at(large)
	opts.compare(tb, small, large, a, b)
}

func (s Scaling) compare(tb testing.TB, small, large int, a, b Cost) {
	tb.Helper()
	ratio := float64(large) / float64(small)
	check := func(name string, bound *Bound, baseline, observed float64) {
		tb.Helper()
		if bound != nil {
			if limit := bound.limit(baseline, ratio); observed > limit {
				tb.Fatalf("scaletest: %s %g at n=%d, %g at n=%d, limit %g", name, baseline, small, observed, large, limit)
			}
		}
	}
	check("allocs/op", s.Allocs, a.Allocs, b.Allocs)
	check("bytes/op", s.Bytes, a.Bytes, b.Bytes)
	if s.TimeCheck {
		check("ns/op", s.Time, float64(a.Time), float64(b.Time))
	}
}
