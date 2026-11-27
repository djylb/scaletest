package scaletest

import (
	"math"
	"testing"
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

// Options configures one growth assertion. Small and Large are required;
// the remaining zero values check allocations with the default bound.
type Options struct {
	// Small and Large are the measured sizes, 0 < Small < Large.
	Small, Large int
	// Allocs defaults to Factor 2, Log 1, Abs 16 when nil. Bytes is checked
	// only when set. A non-nil &Bound{} requires zero cost.
	Allocs, Bytes *Bound
	// Time defaults to Factor 4, Log 2 when nil and TimeCheck is enabled.
	Time *Bound
	// Sampling applies to each size.
	Sampling
	// TimeCheck enables the timing assertion. Host load can affect this measurement.
	TimeCheck bool
}

// AssertScaling measures the entire operation f(n) at each size. It is
// AssertScalingPrepared with an empty preparation step. The test and its
// ancestors must run serially.
func AssertScaling(tb testing.TB, f func(n int), o Options) {
	tb.Helper()
	if f == nil {
		tb.Fatal("scaletest: missing operation")
	}
	AssertScalingPrepared(tb, func(n int) func() { return func() { f(n) } }, o)
}

// AssertScalingPrepared calls prepare once per size, outside the measurement.
// Its returned operation must support repeated calls on the same state. Log
// output includes both measured costs. Register fixture cleanup with tb.Cleanup.
func AssertScalingPrepared(tb testing.TB, prepare func(n int) func(), o Options) {
	tb.Helper()
	if o.Small <= 0 || o.Large <= o.Small {
		tb.Fatalf("scaletest: sizes %d, %d: want 0 < Small < Large", o.Small, o.Large)
	}
	if prepare == nil {
		tb.Fatal("scaletest: prepare is required")
	}
	o.Sampling = o.Sampling.resolve(tb)
	if o.Allocs == nil {
		const factor, logSlope, slack = 2, 1, 16
		o.Allocs = &Bound{Factor: factor, Log: logSlope, Abs: slack}
	}
	if o.Time == nil && o.TimeCheck {
		const factor, logSlope = 4, 2
		o.Time = &Bound{Factor: factor, Log: logSlope}
	}
	for _, b := range [...]*Bound{o.Allocs, o.Bytes, o.Time} {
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
		c := sample(op, o.Sampling)
		tb.Logf("n=%d: %.2f allocs/op, %.2f bytes/op, %v/op (%d calls)", n, c.Allocs, c.Bytes, c.Time, c.Calls)
		return c
	}
	a, b := at(o.Small), at(o.Large)
	o.compare(tb, a, b)
}

func (o Options) compare(tb testing.TB, a, b Cost) {
	tb.Helper()
	ratio := float64(o.Large) / float64(o.Small)
	check := func(name string, bound *Bound, baseline, observed float64) {
		tb.Helper()
		if bound != nil {
			if limit := bound.limit(baseline, ratio); observed > limit {
				tb.Fatalf("scaletest: %s %g at n=%d, %g at n=%d, limit %g", name, baseline, o.Small, observed, o.Large, limit)
			}
		}
	}
	check("allocs/op", o.Allocs, a.Allocs, b.Allocs)
	check("bytes/op", o.Bytes, a.Bytes, b.Bytes)
	if o.TimeCheck {
		check("ns/op", o.Time, float64(a.Time), float64(b.Time))
	}
}
