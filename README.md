# scaletest

**Go tests that fail when an operation gets too expensive for large inputs, or when
a quick update gives another result than a full rebuild.**

Use it when

- a lookup must stay cheap in a table of a million entries, and you want a test
  to notice if somebody makes it copy the table;
- you keep an index, a total or a cache up to date step by step, and want to know
  that it always equals one built from scratch;
- a benchmark would show the problem, but nobody reads benchmarks on every
  commit.

It does not replace benchmarks: it says "grows too fast", not "how fast". It
measures the whole process, so it is no use for tests that run in parallel. For
checking one function with random input, Go's fuzzing is the better tool.

What sets it apart:

- It compares a small and a large input on the same machine, so there is no
  stored baseline and no fixed number to maintain.
- It checks allocations by default, which do not depend on how busy the machine
  is. Bytes and time are optional.
- A failed comparison names the seed and the step, so you can run it again.

```sh
go get github.com/djylb/scaletest
```

Requires Go 1.27 and nothing but the standard library.

## Does the cost grow?

```go
// A lookup in a table 256 times as large may not allocate noticeably more.
func TestLookupGrowth(t *testing.T) {
	scaletest.AssertScalingPrepared(t, func(n int) func() {
		table := make([]int, n)
		for i := range table {
			table[i] = i
		}
		return func() { _, _ = slices.BinarySearch(table, n/3) }
	}, scaletest.Options{Small: 16, Large: 4096})
}
```

The outer function prepares an input of size `n`; only the function it returns is
measured. By default the large cost may be `small × (2 + log2(Large/Small)) + 16`
allocations per call. Set a `Bound` for another limit.

## Does the update match a rebuild?

```go
// A total kept up to date must equal the total of everything so far.
func TestRunningTotal(t *testing.T) {
	var total int
	var history []int
	scaletest.Diff[int]{
		Seed: 19,
		Gen:  func(r *rand.Rand) int { return r.IntN(10) },
		Incremental: func(batch []int) {
			for _, n := range batch {
				total += n
			}
		},
		Full: func(batch []int) { history = append(history, batch...) },
		Compare: func() error {
			var rebuilt int
			for _, n := range history {
				rebuilt += n
			}
			if rebuilt != total {
				return fmt.Errorf("%w: %d, rebuilt %d", errTotal, total, rebuilt)
			}
			return nil
		},
		Steps: 200,
	}.Run(t)
}
```

## Good to know

- Do not call `t.Parallel` in a measuring test or in a test around it. The
  measurement fails if you do.
- `&scaletest.Bound{}` allows no cost at all. A nil bound is the default one.
- Time checks are off unless you set `TimeCheck`, because a busy machine makes
  them fail. `Sampling.Rounds` repeats a sample and keeps the lowest.
- If a change holds slices, maps or pointers, set `Diff.Clone`, so that the two
  sides do not share them.
- `go test -v` prints the measured costs of passing tests.

See the [API reference](https://pkg.go.dev/github.com/djylb/scaletest) for the
rest.

## License

[Apache-2.0](LICENSE)
