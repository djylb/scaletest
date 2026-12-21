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
	checkDiffClones(t, 0, 4)
}

func FuzzDiffClones(f *testing.F) {
	f.Add(uint64(0), uint8(3))
	f.Add(uint64(313), uint8(7))
	f.Fuzz(func(t *testing.T, seed uint64, width uint8) {
		const maxBatch = 8
		checkDiffClones(t, seed, 1+int(width)%maxBatch)
	})
}

func checkDiffClones(t *testing.T, seed uint64, maxBatch int) {
	t.Helper()
	var generated int
	var scratch [1]int
	var retained [][]int
	Diff[[]int]{
		Steps: 10, Seed: seed, MaxBatch: maxBatch,
		Gen: func(*rand.Rand) []int {
			generated++
			scratch[0] = generated
			return scratch[:]
		},
		Incremental: func(batch [][]int) {
			for _, change := range batch {
				change[0] = -1
			}
		},
		Full:    func(batch [][]int) { retained = append(retained, batch...) },
		Clone:   slices.Clone[[]int],
		Compare: func() error { return nil },
	}.Run(t)
	for i, got := range retained {
		if got[0] != i+1 {
			t.Fatalf("change %d = %d, want %d", i, got[0], i+1)
		}
	}
}
