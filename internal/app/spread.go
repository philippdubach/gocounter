package app

import "math"

// spread holds numbers of which a quantile is wanted. A few are kept inline,
// then in a list. Of many that lie close together, it counts how often each
// occurs in a dense array, so that a million reading times take a few
// kilobytes. Wide ranges stay in the list and are selected only when a quantile
// is asked for: a dense array would be larger than the numbers themselves. The
// answer is exact either way. Numbers are not negative.
type spread struct {
	n      int
	high   int32 // The largest number seen; the dense array need not reach it.
	smallN int32
	small  [listed]int32
	counts []int32 // How often each number below its length occurs.
	list   []int32 // The others, in any order. All are at least len(counts).
}

// listed is how many numbers are kept inline before a list or counts are made.
const listed = 8

const listStart = 32

// maxCounted caps a dense array; numbers above it stay in the list.
const maxCounted = 16_384

// countStep rounds a dense array up so that the next value above the first
// maximum is usually already counted, without a slow-path trip.
const countStep = 128

// add adds one number, and to grown the bytes that this took.
func (s *spread) add(v int32, grown *int) {
	s.n++
	if uint32(v) < uint32(len(s.counts)) {
		s.counts[v]++
		return
	}
	s.addSlow(v, grown)
}

func (s *spread) addSlow(v int32, grown *int) {
	was := cap(s.list) + len(s.counts)
	s.place(v)
	*grown += 4 * (cap(s.list) + len(s.counts) - was)
}

func (s *spread) place(v int32) {
	if v > s.high {
		s.high = v
	}
	if len(s.counts) == 0 && s.smallN < listed {
		s.small[s.smallN] = v
		s.smallN++
		if s.smallN == listed {
			s.settle()
		}
		return
	}
	if s.list == nil {
		s.list = make([]int32, 0, listStart)
	}
	s.list = append(s.list, v)
	if len(s.list) == cap(s.list) {
		s.settle()
	}
}

// settle counts the list when a dense array costs no more than the numbers,
// and leaves it alone when the range is too wide to pay for itself.
func (s *spread) settle() {
	size := (int(s.high) + countStep) &^ (countStep - 1)
	if size <= len(s.counts) || size > 8*s.n || size > maxCounted {
		return
	}
	s.grow(size)
}

func (s *spread) grow(size int) {
	counts := make([]int32, size)
	copy(counts, s.counts)
	s.counts = counts
	if s.smallN > 0 {
		for i := int32(0); i < s.smallN; i++ {
			v := s.small[i]
			if int(v) < size {
				counts[v]++
			} else {
				s.list = append(s.list, v)
			}
		}
		s.smallN = 0
	}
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
	var grown int // Not asked: what was counted fits already.
	if o.n == 0 {
		return
	}
	if s.n == 0 {
		*s = *o
		o.n, o.high, o.smallN = 0, 0, 0
		o.counts, o.list = nil, nil
		return
	}
	if o.high > s.high {
		s.high = o.high
	}
	if len(s.counts) == 0 && len(o.counts) == 0 {
		for i := int32(0); i < o.smallN; i++ {
			s.add(o.small[i], &grown)
		}
		for _, v := range o.list {
			s.add(v, &grown)
		}
		return
	}
	if len(o.counts) > len(s.counts) {
		s.grow(len(o.counts))
	}
	addTo(s.counts, o.counts)
	// Values in o's counts are added here; its small and list values go via add.
	s.n += o.n - len(o.list) - int(o.smallN)
	for i := int32(0); i < o.smallN; i++ {
		s.add(o.small[i], &grown)
	}
	for _, v := range o.list {
		s.add(v, &grown)
	}
}

// quantile is quantile_cont, or nil without numbers.
func (s *spread) quantile(q float64) *float64 {
	if s.n == 0 {
		return nil
	}
	if len(s.counts) == 0 {
		if s.smallN > 0 {
			// Only small numbers are held; move them into the list for selection.
			// Quantiles are asked after counting, so this is the rare uncounted case.
			if s.list == nil {
				s.list = make([]int32, 0, s.smallN)
			}
			s.list = append(s.list, s.small[:s.smallN]...)
			s.smallN = 0
		}
		return quantileList(s.list, q)
	}
	pos := float64(s.n-1) * q
	at, frac := int(pos), pos-math.Floor(pos)
	next := min(at+1, s.n-1)
	a := s.at(at)
	b := a
	if next != at {
		b = s.at(next)
	}
	return new(float64(a) + float64(b-a)*frac)
}

func quantileList(a []int32, q float64) *float64 {
	if len(a) == 0 {
		return nil
	}
	pos := float64(len(a)-1) * q
	at, frac := int(pos), pos-math.Floor(pos)
	next := min(at+1, len(a)-1)
	lo := selectInt32(a, at)
	hi := lo
	if next != at {
		hi = a[next]
		for _, v := range a[next+1:] {
			if v < hi {
				hi = v
			}
		}
	}
	return new(float64(lo) + float64(hi-lo)*frac)
}

// at returns the number at a place in sorted order.
func (s *spread) at(t int) int32 {
	counted := s.n - len(s.list)
	if t >= counted {
		return selectInt32(s.list, t-counted)
	}
	before := 0
	for v, c := range s.counts {
		before += int(c)
		if before > t {
			return int32(v)
		}
	}
	panic("spread order")
}

// selectInt32 puts the kth smallest number at k, in three-way partitions.
func selectInt32(a []int32, k int) int32 {
	lo, hi := 0, len(a)-1
	for lo < hi {
		mid := lo + (hi-lo)/2
		x, y, z := a[lo], a[mid], a[hi]
		if x > y {
			x, y = y, x
		}
		if y > z {
			y, z = z, y
		}
		if x > y {
			x, y = y, x
		}
		pivot := y
		lt, i, gt := lo, lo, hi
		for i <= gt {
			switch {
			case a[i] < pivot:
				a[lt], a[i] = a[i], a[lt]
				lt++
				i++
			case a[i] > pivot:
				a[i], a[gt] = a[gt], a[i]
				gt--
			default:
				i++
			}
		}
		switch {
		case k < lt:
			hi = lt - 1
		case k > gt:
			lo = gt + 1
		default:
			return pivot
		}
	}
	return a[lo]
}
