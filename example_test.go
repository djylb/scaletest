package scaletest_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/djylb/scaletest"
)

var errTotal = errors.New("running total differs from rebuild")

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
		}, scaletest.Options{Small: 16, Large: 4096, Sampling: scaletest.Sampling{Runs: 32}})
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
