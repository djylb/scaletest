package scaletest

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

var errIndex = errors.New("index differs")

func TestDiffReplay(t *testing.T) {
	run := func(seed uint64) [][]int {
		var batches [][]int
		var checks []int
		var total int
		rec := &recorder{TB: t}
		Diff[int]{
			Seed: seed, Steps: 7, Every: 3, MaxBatch: 4,
			Gen: func(r *rand.Rand) int {
				if len(rec.logs) != 1 || rec.logs[0] != fmt.Sprintf("scaletest: Diff: seed=%d", seed) {
					t.Fatal("missing replay seed before generation", rec.logs)
				}
				return 1 + r.IntN(100)
			},
			Incremental: func(b []int) {
				if len(b) < 1 || len(b) > 4 {
					t.Fatal("batch size", len(b))
				}
				for _, n := range b {
					total += n
				}
				clear(b)
			},
			Full: func(b []int) { batches = append(batches, b) },
			Compare: func() error {
				checks = append(checks, len(batches))
				var rebuilt int
				for _, b := range batches {
					for _, n := range b {
						rebuilt += n
					}
				}
				if rebuilt != total {
					return fmt.Errorf("%w: incremental %d, rebuilt %d", errIndex, total, rebuilt)
				}
				return nil
			},
		}.Run(rec)
		if !slices.Equal(checks, []int{3, 6, 7}) {
			t.Fatal(checks)
		}
		return batches
	}
	first := run(0)
	if !slices.EqualFunc(first, run(0), slices.Equal[[]int]) || slices.EqualFunc(first, run(1), slices.Equal[[]int]) {
		t.Fatal("seed did not select a reproducible sequence")
	}
}

func TestDiffCloneAndFirstMismatch(t *testing.T) {
	rec := &recorder{TB: t}
	steps := 0
	d := Diff[[]byte]{
		Seed: 17, Steps: 8, Every: 2, MaxBatch: 1,
		Gen:         func(*rand.Rand) []byte { return []byte{7} },
		Clone:       slices.Clone[[]byte],
		Incremental: func(b [][]byte) { b[0][0]++ },
		Full: func(b [][]byte) {
			if b[0][0] != 7 {
				t.Fatal("shared change")
			}
			steps++
		},
		Compare: func() error { return errIndex },
	}
	wantFatal(t, "seed=17 step=2: index differs", func() { d.Run(rec) })
	if steps != 2 {
		t.Fatal("continued after mismatch", steps)
	}
}

func TestDiffDefaultsAndValidation(t *testing.T) {
	var steps, checks int
	d := Diff[int]{
		Gen: func(*rand.Rand) int { return 1 },
		Incremental: func(b []int) {
			if len(b) < 1 || len(b) > 3 {
				t.Fatal(len(b))
			}
		},
		Full:    func([]int) { steps++ },
		Compare: func() error { checks++; return nil },
	}
	d.Run(t)
	if steps != 10_000 || checks != steps {
		t.Fatal(steps, checks)
	}
	for _, edit := range []func(*Diff[int]){
		func(d *Diff[int]) { d.Steps = -1 }, func(d *Diff[int]) { d.MaxBatch = -1 }, func(d *Diff[int]) { d.Every = -1 },
		func(d *Diff[int]) { d.Gen = nil }, func(d *Diff[int]) { d.Incremental = nil },
		func(d *Diff[int]) { d.Full = nil }, func(d *Diff[int]) { d.Compare = nil },
	} {
		invalid := d
		edit(&invalid)
		rec := &recorder{TB: t}
		wantFatal(t, "scaletest: Diff:", func() { invalid.Run(rec) })
		if len(rec.logs) != 1 || !strings.Contains(rec.logs[0], "seed=0") {
			t.Fatal(rec.logs)
		}
	}
	if steps != 10_000 {
		t.Fatal("invalid input ran callbacks")
	}
}

func TestDiffClonesReusedGeneratorStorage(t *testing.T) {
	checkDiffClones(t, 0, 10, 1, 4)
}

func FuzzDiffClones(f *testing.F) {
	f.Add(uint64(0), uint8(9), uint8(0), uint8(3))
	f.Add(uint64(313), uint8(9), uint8(0), uint8(7))
	f.Add(uint64(0), uint8(7), uint8(3), uint8(4))
	f.Add(uint64(321), uint8(31), uint8(11), uint8(1))
	f.Fuzz(func(t *testing.T, seed uint64, stepByte, everyByte, batchByte uint8) {
		const maxSteps, maxEvery, maxBatch = 64, 16, 8
		steps, every, width := 1+int(stepByte%maxSteps), 1+int(everyByte%maxEvery), 1+int(batchByte%maxBatch)
		first := checkDiffClones(t, seed, steps, every, width)
		replay := checkDiffClones(t, seed, steps, every, width)
		if !slices.EqualFunc(first, replay, slices.Equal[[]int]) {
			t.Fatal("same seed and configuration produced different batches")
		}
	})
}

func checkDiffClones(t *testing.T, seed uint64, steps, every, maxBatch int) [][]int {
	t.Helper()
	var scratch [1]int
	var generated, checks []int
	var retained [][]int
	var batches [][]int
	var incremental, full int
	Diff[[]int]{
		Steps: steps, Every: every, Seed: seed, MaxBatch: maxBatch,
		Gen: func(r *rand.Rand) []int {
			const values = 1024
			scratch[0] = r.IntN(values)
			generated = append(generated, scratch[0])
			return scratch[:]
		},
		Clone: slices.Clone[[]int],
		Incremental: func(batch [][]int) {
			for _, change := range batch {
				incremental += change[0]
				change[0] = -1
			}
			clear(batch)
		},
		Full: func(batch [][]int) {
			if len(batch) < 1 || len(batch) > maxBatch {
				t.Fatal("batch size", len(batch))
			}
			values := make([]int, len(batch))
			for i, change := range batch {
				if len(change) != 1 || change[0] < 0 {
					t.Fatal("incremental callback changed full input")
				}
				values[i] = change[0]
				full += change[0]
			}
			batches = append(batches, values)
			retained = append(retained, batch...)
		},
		Compare: func() error {
			checks = append(checks, len(batches))
			if incremental != full {
				return errIndex
			}
			return nil
		},
	}.Run(t)
	var want []int
	for i := 1; i <= steps; i++ {
		if i%every == 0 || i == steps {
			want = append(want, i)
		}
	}
	if len(batches) != steps || !slices.Equal(checks, want) {
		t.Fatalf("steps=%d checks=%v, want %d %v", len(batches), checks, steps, want)
	}
	if !slices.EqualFunc(retained, generated, func(c []int, v int) bool { return len(c) == 1 && c[0] == v }) {
		t.Fatalf("retained %v, generated %v", retained, generated)
	}
	return batches
}

// Avoid accumulating a seed log entry for each benchmark iteration.
type quietBenchmark struct{ *testing.B }

func (quietBenchmark) Logf(_ string, _ ...any) {}

func BenchmarkDiff(b *testing.B) {
	const values = 1024
	b.ReportAllocs()
	for b.Loop() {
		var incremental, full int
		Diff[int]{
			Seed: 7, Steps: 64, MaxBatch: 4, Every: 7,
			Gen: func(r *rand.Rand) int { return r.IntN(values) },
			Incremental: func(batch []int) {
				for _, v := range batch {
					incremental += v
				}
			},
			Full: func(batch []int) {
				for _, v := range batch {
					full += v
				}
			},
			Compare: func() error {
				if incremental != full {
					return errIndex
				}
				return nil
			},
		}.Run(quietBenchmark{b})
	}
}
