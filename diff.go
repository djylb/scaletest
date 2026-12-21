// Package scaletest measures cost growth and tests incremental algorithms
// against a reference implementation on a reproducible sequence of changes.
package scaletest

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Diff compares two caller-owned states after batches of generated changes.
// Callbacks run synchronously. Start each replay with fresh states and generate
// changes in deterministic order, including when choosing from a map.
type Diff[C any] struct {
	// Gen generates one change using the run's private random source.
	Gen func(*rand.Rand) C
	// Incremental and Full apply the same batch to their respective states.
	// Each receives its own slice. Use Clone for mutable data inside C.
	Incremental func([]C)
	Full        func([]C)
	// Compare reports the first discrepancy between the states.
	Compare func() error
	// Clone optionally deep-copies each change for both implementations
	// before the next Gen call. A nil Clone copies C by assignment.
	Clone func(C) C
	// Seed selects the sequence. Every value, including zero, is reproducible.
	Seed uint64
	// Steps is the number of batches. Zero selects 10,000.
	Steps int
	// MaxBatch is the inclusive upper batch size. Zero selects 3.
	MaxBatch int
	// Every compares once per interval and always after the last batch.
	// Zero selects 1.
	Every int
}

// Run logs the replay seed before invoking callbacks and fails the test
// on invalid configuration or the first mismatch (with its 1-based step).
func (d Diff[C]) Run(tb testing.TB) {
	tb.Helper()
	tb.Logf("scaletest: Diff: seed=%d", d.Seed)
	if d.Gen == nil || d.Incremental == nil || d.Full == nil || d.Compare == nil {
		tb.Fatal("scaletest: Diff: Gen, Incremental, Full and Compare are required")
	}
	if d.Steps < 0 || d.MaxBatch < 0 || d.Every < 0 {
		tb.Fatal("scaletest: Diff: Steps, MaxBatch and Every must be nonnegative")
	}
	if d.Steps == 0 {
		d.Steps = 10_000
	}
	if d.MaxBatch == 0 {
		d.MaxBatch = 3
	}
	if d.Every == 0 {
		d.Every = 1
	}

	// The second PCG word is mixed with the golden ratio increment.
	const goldenRatio64 = 0x9e3779b97f4a7c15
	r := rand.New(rand.NewPCG(d.Seed, d.Seed^goldenRatio64)) //nolint:gosec // Replaying changes requires a seeded generator.
	for i := range d.Steps {
		batch, inc := d.batch(r)
		d.Incremental(inc)
		d.Full(batch)
		step := i + 1
		if step%d.Every == 0 || step == d.Steps {
			if err := d.Compare(); err != nil {
				tb.Fatalf("scaletest: Diff: seed=%d step=%d: %v", d.Seed, step, err)
			}
		}
	}
}

func (d Diff[C]) batch(r *rand.Rand) ([]C, []C) {
	batch := make([]C, 1+r.IntN(d.MaxBatch))
	if d.Clone == nil {
		for j := range batch {
			batch[j] = d.Gen(r)
		}
		return batch, slices.Clone(batch)
	}
	inc := make([]C, len(batch))
	for j := range batch {
		change := d.Gen(r)
		batch[j], inc[j] = d.Clone(change), d.Clone(change)
	}
	return batch, inc
}
