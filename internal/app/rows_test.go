package app

import (
	"cmp"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// rows keeps only the best while it goes through all values. That must give the
// same as sorting all of them, also when many are equal.
func TestRowsAreTheBest(t *testing.T) {
	const limit = 10
	for _, n := range []int{0, 1, 5, limit, limit + 1, 500} {
		for _, most := range []int32{1, 3, 1000} {
			w, g, views := newWords(), newGroup(n+1, false), make([]int32, n+1)
			for i := range n {
				w.add(fmt.Sprintf("/%d", rand.IntN(1e9)*1000+i))
			}
			var all []int32
			for id := range g.values {
				if g.values[id].visitors[cur], views[id] = rand.Int32N(most+1), rand.Int32N(most+1); g.values[id].visitors[cur] > 0 {
					all = append(all, int32(id))
				}
			}
			sorted := func(ids []int32, by func(id int32) int32) []int32 {
				return slices.SortedFunc(slices.Values(ids), func(a, b int32) int {
					return cmp.Or(cmp.Compare(by(b), by(a)), strings.Compare(w.text[a], w.text[b]))
				})
			}
			visitors := func(id int32) int32 { return g.values[id].visitors[cur] }
			top := func(ids []int32) []int32 { return ids[:min(limit, len(ids))] }
			best := top(sorted(all, visitors))
			either := slices.Clone(best)
			for _, id := range top(sorted(all, func(id int32) int32 { return views[id] })) {
				if !slices.Contains(either, id) {
					either = append(either, id)
				}
			}
			for _, c := range []struct {
				views []int32
				want  []int32
			}{{nil, best}, {views, sorted(either, visitors)}} {
				got := g.rows(w, true, limit, c.views)
				if len(got) != len(c.want) {
					t.Fatalf("%d values, by views %t: got %d rows, want %d", n, c.views != nil, len(got), len(c.want))
				}
				for i, id := range c.want {
					if got[i].Value != w.text[id] {
						t.Fatalf("%d values, by views %t, row %d: got %s, want %s", n, c.views != nil, i, got[i].Value, w.text[id])
					}
				}
			}
		}
	}
}
