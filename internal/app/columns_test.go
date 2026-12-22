package app

import (
	"context"
	"errors"
	"slices"
	"testing"
)

func TestEachChunk(t *testing.T) {
	s, _ := testServer(t)
	conn, err := s.db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	const rows = 10_000 // Several chunks.
	n, chunks := 0, 0
	err = eachChunk(t.Context(), conn, `select i::bigint, (i * 3)::ubigint, (-i)::integer from range(10000) r(i) order by i`, func(c chunk) {
		chunks++
		a, b, d := column[int64](c, 0), column[uint64](c, 1), column[int32](c, 2)
		for i := range c.rows {
			if a[i] != int64(n) || b[i] != uint64(n)*3 || d[i] != int32(-n) {
				t.Fatalf("row %d is %d, %d, %d", n, a[i], b[i], d[i])
			}
			n++
		}
	})
	if err != nil || n != rows || chunks < 2 {
		t.Errorf("%d rows in %d chunks, %v", n, chunks, err)
	}
	if err := eachChunk(t.Context(), conn, `select 1 from nowhere`, func(chunk) {}); err == nil {
		t.Error("no error from a query that cannot run")
	}
	ctx, cancel := context.WithCancel(t.Context())
	err = eachChunk(ctx, conn, `select i::bigint from range(10000) r(i)`, func(chunk) { cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Errorf("went on after the end: %v", err)
	}
	// The connection still works.
	if err := conn.QueryRowContext(t.Context(), `select count(*) from range(3)`).Scan(&n); err != nil || n != 3 {
		t.Error(n, err)
	}
}

func TestNewSegment(t *testing.T) {
	hits := []indexHit{
		{visitor: 7, ts: 30, seq: 1, page: 1},
		{visitor: 5, ts: 20, seq: 2, page: 2, speed: &speeds{9}},
		{visitor: 7, ts: 10, seq: 3, page: 3},
		{visitor: 5, ts: 20, seq: 1, page: 4},
		{visitor: 3, ts: 20, seq: 5, page: 5},
	}
	was := slices.Clone(hits)
	g := newSegment(hits)
	// By the first hit of a visitor, then the visitor; within, by time and seq.
	if !slices.Equal(g.page, []int32{3, 1, 5, 4, 2}) || !slices.Equal(g.start, []int32{0, 2, 3, 5}) {
		t.Errorf("pages %v, starts %v", g.page, g.start)
	}
	if !slices.Equal(g.speed, []int32{absent, absent, absent, absent, 0}) || g.speeds[0] != (speeds{9}) {
		t.Errorf("speed %v, %v", g.speed, g.speeds)
	}
	if !slices.Equal(g.blocks, []block{{10, 30}}) {
		t.Errorf("blocks %v", g.blocks)
	}
	if !slices.Equal(hits, was) {
		t.Error("changed the hits")
	}
	if g := newSegment(nil); len(g.start) != 1 || len(g.blocks) != 0 {
		t.Errorf("without hits: %+v", g)
	}
}
