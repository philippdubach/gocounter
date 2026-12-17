package main

import (
	"math"
	"math/bits"
	"slices"
)

// spread holds numbers of which a quantile is wanted. A few are kept in a list.
// Of many, it counts how often each occurs, so that a million reading times take
// a few kilobytes. The answer is exact either way. Numbers are not negative.
type spread struct {
	n      int
	counts []int32 // How often each number below its length occurs.
	list   []int32 // The others, in any order.
}

// listed is how many numbers are kept before counting is worth it.
const listed = 128

func (s *spread) add(v int32) {
	s.n++
	if int(v) < len(s.counts) {
		s.counts[v]++
		return
	}
	s.list = append(s.list, v)
	if len(s.list) >= listed && len(s.list) == cap(s.list) {
		s.settle()
	}
}

// settle counts what is in the list, as far as the counts take no more memory
// than two lists of all numbers would.
func (s *spread) settle() {
	size := min(1<<bits.Len32(uint32(slices.Max(s.list))), 1<<(bits.Len(uint(s.n))))
	if size > len(s.counts) {
		s.grow(size)
	}
}

func (s *spread) grow(size int) {
	counts := make([]int32, size)
	copy(counts, s.counts)
	s.counts = counts
	rest := s.list[:0]
	for _, v := range s.list {
		if int(v) < size {
			counts[v]++
		} else {
			rest = append(rest, v)
		}
	}
	s.list = rest
}

func (s *spread) merge(o *spread) {
	if o.n == 0 {
		return
	}
	if len(o.counts) > len(s.counts) {
		s.grow(len(o.counts))
	}
	addTo(s.counts, o.counts)
	s.n += o.n - len(o.list) // add counts those in the list.
	for _, v := range o.list {
		s.add(v)
	}
}

// quantile is quantile_cont, or nil without numbers.
func (s *spread) quantile(q float64) *float64 {
	if s.n == 0 {
		return nil
	}
	pos := float64(s.n-1) * q
	at, frac := int(pos), pos-math.Floor(pos)
	slices.Sort(s.list) // All are higher than those counted.
	a, b := s.pair(at)
	return new(float64(a) + float64(b-a)*frac)
}

// pair returns the number at a place in order, and the next one if there is one.
// The list is sorted.
func (s *spread) pair(at int) (a, b int32) {
	next, before := min(at+1, s.n-1), 0
	a = -1
	for v, c := range s.counts {
		before += int(c)
		if a < 0 && before > at {
			a = int32(v)
		}
		if before > next {
			return a, int32(v)
		}
	}
	if a < 0 {
		a = s.list[at-before]
	}
	return a, s.list[next-before]
}
