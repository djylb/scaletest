package scaletest

import "testing"

func BenchmarkFixedRunSampling(b *testing.B) {
	const calls = 100000
	var observed int
	for b.Loop() {
		sample(func() { observed++ }, Sampling{Runs: calls})
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*calls), "ns/call")
}
