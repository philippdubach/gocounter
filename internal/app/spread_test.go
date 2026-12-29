package app

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// Whether listed, counted or both, and in one part or several, the quantile is
// the one of the sorted numbers.
func TestSpread(t *testing.T) {
	for _, n := range []int{0, 1, 2, listed - 1, listed, listed + 1, 1000, 30_000} {
		for _, top := range []int32{1, 50, 14_400, 600_000} {
			for _, parts := range []int{1, 2, 8} {
				r := rand.New(rand.NewPCG(uint64(n), uint64(top)))
				all, of := []int32{}, make([]spread, parts)
				for range n {
					v := r.Int32N(top)
					if r.IntN(100) == 0 {
						v = r.Int32N(600_001) // A few far from the others.
					}
					all = append(all, v)
					of[r.IntN(parts)].add(v, new(int))
				}
				s := &of[0]
				for i := range of[1:] {
					s.merge(&of[i+1])
				}
				slices.Sort(all)
				if s.n != n {
					t.Fatalf("%d numbers up to %d in %d parts: counted %d", n, top, parts, s.n)
				}
				for _, q := range []float64{0, 0.5, 0.75, 1} {
					got := s.quantile(q)
					if n == 0 {
						if got != nil {
							t.Fatal("a quantile of nothing")
						}
						continue
					}
					pos := float64(n-1) * q
					a, b := all[int(pos)], all[min(int(pos)+1, n-1)]
					want := float64(a) + float64(b-a)*(pos-math.Floor(pos))
					if *got != want {
						t.Errorf("%d numbers up to %d in %d parts: quantile %v is %v, not %v", n, top, parts, q, *got, want)
					}
				}
				if held := len(s.counts) + cap(s.list); n == 30_000 && top <= 14_400 && held > 40_000 {
					t.Errorf("%d numbers up to %d take %d places", n, top, held)
				}
			}
		}
	}
}

// Samples answer as the sorted numbers do, however many chunks and parts.
func TestSamples(t *testing.T) {
	for _, n := range []int{0, 1, firstChunk, firstChunk + 1, 100, 5000} {
		for _, parts := range []int{1, 3} {
			r := rand.New(rand.NewPCG(uint64(n), uint64(parts)))
			all, of := []int32{}, make([]samples, parts)
			for range n {
				v := r.Int32N(600_000)
				all = append(all, v)
				of[r.IntN(parts)].add(v, new(int))
			}
			s := &of[0]
			for i := range of[1:] {
				s.merge(&of[i+1])
			}
			slices.Sort(all)
			var buf []int32
			for _, q := range []float64{0, 0.5, 0.75, 1} {
				var got *float64
				got, buf = s.quantile(q, buf)
				if n == 0 {
					if got != nil {
						t.Fatal("a quantile of nothing")
					}
					continue
				}
				pos := float64(n-1) * q
				a, b := all[int(pos)], all[min(int(pos)+1, n-1)]
				if want := float64(a) + float64(b-a)*(pos-math.Floor(pos)); *got != want {
					t.Errorf("%d numbers in %d parts: quantile %v is %v, not %v", n, parts, q, *got, want)
				}
			}
		}
	}
	var one samples
	one.add(7, new(int))
	if c := cap(one.head.vals); c != firstChunk {
		t.Errorf("one number takes a chunk of %d", c)
	}
}
