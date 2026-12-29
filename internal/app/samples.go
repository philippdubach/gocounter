package app

// samples holds many numbers of which one quantile is wanted, such as the LCP
// of every page view. They are kept in chunks so that a growing page copies
// nothing, and merging workers links their chunks without copying them. Chunks
// start small and grow, because most pages of a large site have few views, and
// each worker keeps its own samples of every page.
type samples struct {
	head, tail *sampleChunk
	n          int
}

type sampleChunk struct {
	next *sampleChunk
	vals []int32
}

// firstChunk and lastChunk bound the number of values in one chunk.
const firstChunk, lastChunk = 4, 256

func (s *samples) add(v int32, grown *int) {
	c := s.tail
	if c == nil || len(c.vals) == cap(c.vals) {
		c = s.newChunk()
		*grown += 32 + 4*cap(c.vals)
	}
	c.vals = append(c.vals, v)
	s.n++
}

func (s *samples) newChunk() *sampleChunk {
	size := firstChunk
	if s.tail != nil {
		size = min(4*cap(s.tail.vals), lastChunk)
	}
	c := &sampleChunk{vals: make([]int32, 0, size)}
	if s.tail == nil {
		s.head = c
	} else {
		s.tail.next = c
	}
	s.tail = c
	return c
}

func (s *samples) merge(o *samples) {
	if o.n == 0 {
		return
	}
	if s.n == 0 {
		*s = *o
	} else {
		s.tail.next = o.head
		s.tail = o.tail
		s.n += o.n
	}
	o.head, o.tail, o.n = nil, nil, 0
}

func (s *samples) quantile(q float64, buf []int32) (*float64, []int32) {
	if s.n == 0 {
		return nil, buf
	}
	if cap(buf) < s.n {
		buf = make([]int32, s.n)
	} else {
		buf = buf[:s.n]
	}
	i := 0
	for c := s.head; c != nil; c = c.next {
		i += copy(buf[i:], c.vals)
	}
	return quantileList(buf, q), buf
}
