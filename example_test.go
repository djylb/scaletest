package scaletest_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/djylb/scaletest"
)

var errTotal = errors.New("running total differs from rebuild")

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

func ExampleDiff_Run() {
	// In a test pass its *testing.T directly to Run.
	result := testing.Benchmark(func(b *testing.B) {
		b.Helper()
		total := 0
		var history []int
		scaletest.Diff[int]{
			Seed: 19, Steps: 20,
			Gen: func(r *rand.Rand) int { return r.IntN(10) },
			Incremental: func(batch []int) {
				for _, change := range batch {
					total += change
				}
			},
			Full: func(batch []int) { history = append(history, batch...) },
			Compare: func() error {
				var rebuilt int
				for _, change := range history {
					rebuilt += change
				}
				if rebuilt != total {
					return errTotal
				}
				return nil
			},
		}.Run(b)
	})
	fmt.Println(result.N > 0)
	// Output: true
}

func ExampleAssertScalingPrepared() {
	// Allocate the table once per size and measure only its updates.
	result := testing.Benchmark(func(b *testing.B) {
		b.Helper()
		scaletest.AssertScalingPrepared(b, func(n int) func() {
			table := make([]int, n)
			return func() { table[n/2]++ }
		}, scaletest.Options{Small: 16, Large: 4096, Runs: 32})
	})
	fmt.Println(result.N > 0)
	// Output: true
}

func ExampleMeasure() {
	var cost scaletest.Cost
	testing.Benchmark(func(b *testing.B) {
		b.Helper()
		cost = scaletest.Measure(b, func() {}, scaletest.Sampling{Runs: 1})
	})
	fmt.Println(cost.Calls)
	// Output: 1
}

func ExampleHeapAlloc() {
	fmt.Println(scaletest.HeapAlloc() > 0)
	// Output: true
}
