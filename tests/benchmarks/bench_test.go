package benchmarks

import "testing"

func BenchmarkNoop(b *testing.B) {
	for i := 0; i < b.N; i++ {
		_ = i
	}
}
