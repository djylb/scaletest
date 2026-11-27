package scaletest

import (
	"fmt"
	"math"
	"os"
	"runtime"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// Capture assertion failures without changing the result of the enclosing
// test. Fatal and Fatalf must terminate the helper immediately.
type fatalMessage string

type recorder struct {
	testing.TB
	logs []string
}

func (r *recorder) Fatal(args ...any)            { panic(fatalMessage(fmt.Sprint(args...))) }
func (r *recorder) Fatalf(f string, args ...any) { panic(fatalMessage(fmt.Sprintf(f, args...))) }
func (r *recorder) Logf(f string, args ...any)   { r.logs = append(r.logs, fmt.Sprintf(f, args...)) }

func wantFatal(t *testing.T, message string, f func()) {
	t.Helper()
	defer func() {
		got := recover()
		if msg, ok := got.(fatalMessage); !ok || !strings.Contains(string(msg), message) {
			t.Fatalf("wanted failure containing %q, got %v", message, got)
		}
	}()
	f()
}

func TestScalingGrowth(t *testing.T) {
	const small, large = 4, 128
	var allocated []*int
	prepare := func(n int) func() {
		allocated = make([]*int, n)
		return func() {
			for i := range allocated {
				allocated[i] = new(int)
			}
		}
	}
	rec := &recorder{TB: t}
	wantFatal(t, "allocs/op", func() {
		AssertScalingOp(rec, prepare, small, large, Scaling{Runs: 16})
	})
	if len(rec.logs) != 2 || !strings.Contains(rec.logs[1], "n=128:") || !strings.Contains(rec.logs[0], "(16 calls)") {
		t.Fatal(rec.logs)
	}
	AssertScalingOp(t, prepare, small, large, Scaling{Allocs: &Bound{Factor: 64, Abs: 16}, Runs: 16})
	var sizes []int
	AssertScalingOp(t, func(n int) func() {
		sizes = append(sizes, n)
		table := make([]int, n)
		return func() { table[0]++ }
	}, small, large, Scaling{})
	if !slices.Equal(sizes, []int{small, large}) {
		t.Fatal(sizes)
	}
}

func TestLimits(t *testing.T) {
	// A 4x increase in size permits 2 * (1 + 2*2) + 3 = 13.
	bound := &Bound{Factor: 1, Log: 2, Abs: 3}
	s := Scaling{Allocs: bound, Bytes: bound, Time: bound, TimeCheck: true}
	base := Cost{Allocs: 2, Bytes: 2, Time: 2}
	atLimit := Cost{Allocs: 13, Bytes: 13, Time: 13}
	s.compare(t, 4, 16, base, atLimit)
	rec := &recorder{TB: t}
	for _, tc := range []struct {
		unit string
		cost Cost
	}{
		{"allocs/op", Cost{Allocs: 14}},
		{"bytes/op", Cost{Bytes: 14}},
		{"ns/op", Cost{Time: 14}},
	} {
		wantFatal(t, tc.unit+" 2 at n=4, 14 at n=16, limit 13", func() { s.compare(rec, 4, 16, base, tc.cost) })
	}
	Scaling{Allocs: &Bound{}, Time: &Bound{}}.compare(t, 4, 16, Cost{}, Cost{Bytes: 99, Time: 99})
	wantFatal(t, "limit 0", func() { Scaling{Bytes: &Bound{}}.compare(rec, 4, 16, Cost{}, Cost{Bytes: 1}) })
	if got := (Bound{Log: math.MaxFloat64, Abs: 7}).limit(0, 4); got != 7 {
		t.Fatal(got)
	}
}

func TestBadMeasurements(t *testing.T) {
	rec := &recorder{TB: t}
	prep := func(int) func() { t.Fatal("invalid configuration reached prepare"); return nil }
	for _, tt := range []struct{ small, large int }{{0, 1}, {-1, 2}, {1, 1}, {2, 1}} {
		wantFatal(t, "sizes", func() { AssertScalingOp(rec, prep, tt.small, tt.large, Scaling{}) })
	}
	for _, o := range []Scaling{
		{Allocs: &Bound{Log: math.NaN()}}, {Bytes: &Bound{Abs: math.Inf(-1)}},
		{Time: &Bound{Factor: math.Inf(1)}}, {Allocs: &Bound{Factor: -1}},
	} {
		wantFatal(t, "bound", func() { AssertScalingOp(rec, prep, 1, 2, o) })
	}
	for _, o := range []Scaling{{Runs: -1}, {MinTime: -1}, {MinTime: 1, Runs: 1}} {
		wantFatal(t, "scaletest:", func() { AssertScalingOp(rec, prep, 1, 2, o) })
	}
	wantFatal(t, "operation", func() { AssertScaling(rec, nil, 1, 2, Scaling{}) })
	wantFatal(t, "prepare", func() { AssertScalingOp(rec, nil, 1, 2, Scaling{}) })
	wantFatal(t, "prepare(2)", func() {
		AssertScalingOp(rec, func(n int) func() {
			if n == 1 {
				return func() {}
			}
			return nil
		}, 1, 2, Scaling{Runs: 1})
	})
	wantFatal(t, "duration", func() { Measure(rec, func() {}, -1) })
	wantFatal(t, "operation", func() { Measure(rec, nil, 0) })
}

func TestMeasure(t *testing.T) {
	var buf []byte
	c := Measure(t, func() { buf = make([]byte, 4096) }, 0)
	runtime.KeepAlive(buf)
	if c.Calls != 1 || c.Bytes < 4096 || c.Allocs < 1 {
		t.Fatal(c)
	}
	synctest.Test(t, func(t *testing.T) {
		const perCall = 2 * time.Millisecond
		c := Measure(t, func() { time.Sleep(perCall) }, 5*time.Millisecond)
		if c.Calls != 3 || c.Time != perCall {
			t.Fatal(c)
		}
		AssertScaling(t, func(int) { time.Sleep(perCall) }, 1, 2, Scaling{TimeCheck: true})
	})
}

func TestHeapAlloc(t *testing.T) {
	// A freshly allocated backing array is retained across the sample.
	buf := make([]byte, 1<<18)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	if got := HeapAlloc(); got < int64(len(buf)) {
		t.Fatal(got)
	}
	runtime.KeepAlive(buf)
	runtime.ReadMemStats(&after)
	if after.NumGC-before.NumGC < 2 {
		t.Fatal("heap sampled before two collections")
	}
}

func TestSerialMeasurements(t *testing.T) {
	const key = "SCALETEST_SERIAL"
	before, set := os.LookupEnv(key)
	t.Run("serial first", func(t *testing.T) {
		Measure(t, func() {}, 0)
		defer func() {
			if recover() == nil {
				t.Fatal("Parallel after Measure succeeded")
			}
		}()
		t.Parallel()
	})
	if value, ok := os.LookupEnv(key); ok != set || value != before {
		t.Fatalf("environment changed: %q, %v", value, ok)
	}
	t.Run("parallel first", func(t *testing.T) {
		t.Parallel()
		rejected := func(t *testing.T) {
			t.Helper()
			rec := &recorder{TB: t}
			wantFatal(t, "serial", func() {
				AssertScalingOp(rec, func(int) func() {
					t.Fatal("parallel setup ran")
					return nil
				}, 1, 2, Scaling{})
			})
			wantFatal(t, "serial", func() { Measure(rec, func() { t.Fatal("parallel operation ran") }, 0) })
		}
		rejected(t)
		t.Run("serial child", rejected)
	})
}
