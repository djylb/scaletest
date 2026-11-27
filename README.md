# scaletest

Test how an operation's cost grows with input size, and check that incremental updates agree with a full rebuild. The package uses only the Go standard library.

```sh
go get github.com/djylb/scaletest
```

## Check growth in a test

```go
package lookup_test

import (
	"testing"

	"github.com/djylb/scaletest"
)

func TestLookupGrowth(t *testing.T) {
	scaletest.AssertScalingPrepared(t, func(n int) func() {
		table := make([]int, n)
		return func() { table[n/2]++ }
	}, scaletest.Options{Small: 16, Large: 4096})
}
```

`AssertScalingPrepared` prepares each size once and repeatedly measures its returned operation. Arrange for the operation to remain meaningful on every call. Use `t.Cleanup` for any resources acquired during setup. `AssertScaling` takes a `func(n int)` when the entire operation should be measured; it is `AssertScalingPrepared` with an empty preparation step. The test log records both sizes, call counts, allocations, bytes and mean elapsed time. Use `go test -v` to see successful samples.

A `Bound` permits a large cost up to `smallCost × (Factor + Log × log2(largeSize / smallSize)) + Abs`. Set `Abs` in the units of the measured cost. `Options.Small` and `Options.Large` are required: both must be positive and `Large` must exceed `Small`.

| `Options` field | Default and meaning |
| --- | --- |
| `Allocs` | Allocation count per call. Defaults to `Factor: 2, Log: 1, Abs: 16`. |
| `Small`, `Large` | The two measured sizes. Required. |
| `Bytes` | Set a bound to check allocated bytes per call. |
| `TimeCheck`, `Time` | Enable to check elapsed nanoseconds per call. The default time bound has `Factor: 4, Log: 2`. |
| `Sampling` | `MinTime` or `Runs`. Samples for at least 50 ms by default. Set a positive duration or an exact call count, not both. |

A nil bound uses the default; an explicit `&scaletest.Bound{}` requires zero cost. Coefficients must be finite and nonnegative. Timing is opt-in because scheduler load and timer resolution affect elapsed time. For a coarse timer, select a sample duration long enough to cover many ticks. A fixed call count is useful for expensive operations.

`Measure(tb, op, sampling)` returns a `Cost` for one operation with the same `Sampling` rules; `Sampling{Runs: 1}` runs it once. `HeapAlloc()` returns a signed heap byte count after two garbage collections. Subtract two samples to estimate retained memory and call `runtime.KeepAlive` after the second sample for any objects whose lifetime matters. A negative delta can mean that other objects were collected between samples.

Allocation counters and heap samples cover the whole process. Run measurements on the test or benchmark goroutine with unrelated work idle. `Measure` and both assertions reject a parallel test or ancestor. Calling `t.Parallel()` later in the same test also fails. Use elapsed-time sampling with a clock that advances while the operation runs.

## Compare an incremental algorithm with a rebuild

A `Diff[C]` drives two caller-owned states. `Gen` draws one change from the supplied `*rand.Rand`. `Incremental` and `Full` each receive a batch, then `Compare` returns an error if the states disagree. All callbacks finish synchronously. The default run makes 10,000 batches of one to three changes and compares after each batch. Set `Steps`, `MaxBatch` and `Every` to control the sequence and comparison interval. The last batch is always checked.

Set `Seed` to the replay value. Zero is a valid seed. `Run(tb)` logs it before the first callback and includes it and the first failing comparison's batch number in mismatch reports. For a replay, start from fresh states with the same configuration and generation logic. Generate in a deterministic order when choosing from a map. The two implementations own separate batch slices. If changes contain mutable slices, maps or pointers, supply `Clone func(C) C` to copy their contents before either side runs.

[Runnable examples](example_test.go)
