package main

import (
	"cmp"
	"context"
	"math"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
)

// Counting a dashboard view in the index. Every number means the same as in
// stats.go; TestIndexAgrees compares them.

const (
	cur = iota
	prev
	won // In the current period, of visitors who reached the open goal.
)

// group counts the values of one breakdown.
type group struct {
	visitors [3][]int32 // By cur, prev and won.
	seen     []int32    // The last visitor counted, to count each once.
	seconds  [][]int32  // Of measured views in the current period; nil if not asked.
	finished []int32
}

func newGroup(n int, reading bool) *group {
	g := &group{seen: make([]int32, n)}
	for i := range g.visitors {
		g.visitors[i] = make([]int32, n)
	}
	if reading {
		g.seconds, g.finished = make([][]int32, n), make([]int32, n)
	}
	return g
}

func (g *group) count(v int32, visitor int32, period int, hasWon bool) {
	if g.seen[v] == visitor {
		return
	}
	g.seen[v] = visitor
	g.visitors[period][v]++
	if hasWon {
		g.visitors[won][v]++
	}
}

func (g *group) read(v, seconds int32, finished bool) {
	g.seconds[v] = append(g.seconds[v], seconds)
	if finished {
		g.finished[v]++
	}
}

func addTo(to, from []int32) {
	for i, n := range from {
		to[i] += n
	}
}

func (g *group) add(o *group) {
	for i := range g.visitors {
		addTo(g.visitors[i], o.visitors[i])
	}
	addTo(g.finished, o.finished)
	for i, s := range o.seconds {
		g.seconds[i] = append(g.seconds[i], s...)
	}
}

// sums are what Totals is made from.
type sums struct {
	visitors, views, left, could int // could: visitors who could have left after one page.
	seconds                      []int32
	finished                     int
}

func (a *sums) add(b *sums) {
	a.visitors, a.views, a.left, a.could, a.finished = a.visitors+b.visitors, a.views+b.views, a.left+b.left, a.could+b.could, a.finished+b.finished
	a.seconds = append(a.seconds, b.seconds...)
}

func (a *sums) totals() Totals {
	return Totals{Visitors: a.visitors, Views: a.views, Bounce: ratio(a.left, a.could),
		Seconds: quantile(a.seconds, 0.5), Finished: ratio(a.finished, len(a.seconds))}
}

func ratio(a, b int) *float64 {
	if b == 0 {
		return nil
	}
	return new(float64(a) / float64(b))
}

// quantile is quantile_cont. It changes the order of list.
func quantile(list []int32, q float64) *float64 {
	n := len(list)
	if n == 0 {
		return nil
	}
	pos := float64(n-1) * q
	at, frac := int(pos), pos-math.Floor(pos)
	next := min(at+1, n-1)
	var a, b int32
	if top := slices.Max(list); n > 1000 && int(top) < 4*n {
		// Few different numbers: count them instead of sorting.
		times := make([]int32, top+1)
		for _, v := range list {
			times[v]++
		}
		a, b = -1, -1
		before := 0
		for v, c := range times {
			before += int(c)
			if a < 0 && before > at {
				a = int32(v)
			}
			if before > next {
				b = int32(v)
				break
			}
		}
	} else {
		slices.Sort(list)
		a, b = list[at], list[next]
	}
	return new(float64(a) + float64(b-a)*frac)
}

// scan is one query, prepared: what each number in the index means for it.
type scan struct {
	x          *siteIndex
	from, to   [2]int64 // Of the periods cur and prev.
	starts     []int64  // Of the chart's points.
	quarter    int64    // Where the first quarter hour begins.
	quarters   int
	byPage     bool
	byDetail   bool
	facets     []int // Positions in profileNames.
	goals      []Goal
	open       int // Position in goals, or -1.
	goalPaths  [][]bool
	goalEvents [][]bool

	// Which values pass the filters; nil if all do.
	paths, pages, origins, events, profiles []bool // Of a hit.
	visits                                  []bool // Origins a visit may begin with.
	entry                                   int32  // Path, or any if negative.
}

// tally is what one worker counted.
type tally struct {
	visitor   int32
	totals    [2]sums
	points    []sums
	converted []int32 // By point.
	hours     []int32 // Views by quarter hour.
	depth     [21]int

	page, ref, event, detail, entry, channel, source, campaign *group
	pair                                                       *group // Of fields.
	pageViews                                                  []int32
	pageLCP                                                    [][]int32
	title                                                      []int32 // By path, with its time.
	titleAt                                                    []int64
	// Nearly all visitors have one profile. They are counted by it, and only the
	// others in facets.
	profile *group
	facets  []*group

	pace   [2][len(speeds{})][]int32
	paced  [2]int
	goals  [][2]int
	passed []int32 // Hits of the current visitor that pass.
}

func (c *scan) newTally() *tally {
	x := c.x
	n := len(x.paths.text)
	t := &tally{points: make([]sums, len(c.starts)), converted: make([]int32, len(c.starts)), hours: make([]int32, c.quarters),
		page: newGroup(n, true), ref: newGroup(len(x.refs.text), false), event: newGroup(len(x.names.text), false),
		entry: newGroup(n, false), channel: newGroup(len(x.channels.text), true), source: newGroup(len(x.sources.text), true),
		campaign: newGroup(len(x.campaigns.text), true), pair: newGroup(len(x.pairs.text), true), profile: newGroup(len(x.profiles.list), false),
		pageViews: make([]int32, n), pageLCP: make([][]int32, n), title: make([]int32, n), titleAt: make([]int64, n), goals: make([][2]int, len(c.goals))}
	if c.byDetail {
		t.detail = newGroup(len(x.details.text), false)
	}
	for _, f := range c.facets {
		t.facets = append(t.facets, newGroup(len(x.facets[f].text), false))
	}
	for i := range t.titleAt {
		t.titleAt[i] = math.MinInt64
	}
	return t
}

func (t *tally) groups() []*group {
	list := append([]*group{t.page, t.ref, t.event, t.entry, t.channel, t.source, t.campaign, t.pair, t.profile}, t.facets...)
	if t.detail != nil {
		list = append(list, t.detail)
	}
	return list
}

func (t *tally) add(o *tally) {
	for p := range t.totals {
		t.totals[p].add(&o.totals[p])
		t.paced[p] += o.paced[p]
		for i := range t.pace[p] {
			t.pace[p][i] = append(t.pace[p][i], o.pace[p][i]...)
		}
	}
	for i := range t.points {
		t.points[i].add(&o.points[i])
	}
	addTo(t.converted, o.converted)
	addTo(t.hours, o.hours)
	addTo(t.pageViews, o.pageViews)
	for i := range t.depth {
		t.depth[i] += o.depth[i]
	}
	other := o.groups()
	for i, g := range t.groups() {
		g.add(other[i])
	}
	for i := range t.pageLCP {
		t.pageLCP[i] = append(t.pageLCP[i], o.pageLCP[i]...)
		if o.titleAt[i] > t.titleAt[i] {
			t.title[i], t.titleAt[i] = o.title[i], o.titleAt[i]
		}
	}
	for i := range t.goals {
		t.goals[i][cur] += o.goals[i][cur]
		t.goals[i][prev] += o.goals[i][prev]
	}
}

// visit counts the hits from i to j, all of one visitor in one period.
func (c *scan) visit(t *tally, g *segment, i, j int32, period int) {
	x := c.x
	entry := int32(0)
	found := false
	for k := i; k < j; k++ {
		if g.event[k] != 0 {
			continue
		}
		page := x.pages.list[g.page[k]]
		if !found && g.view[k] != 0 {
			entry, found = page.path, true
		}
		if page.title != 0 && g.ts[k] > t.titleAt[page.path] {
			t.title[page.path], t.titleAt[page.path] = page.title, g.ts[k]
		}
	}
	origin := g.origin[i]
	if c.visits != nil && !c.visits[origin] || c.entry >= 0 && entry != c.entry {
		return
	}
	t.passed = t.passed[:0]
	for k := i; k < j; k++ {
		if (c.paths == nil || c.paths[x.pages.list[g.page[k]].path]) && (c.pages == nil || c.pages[g.page[k]]) && (c.origins == nil || c.origins[g.origin[k]]) &&
			(c.events == nil || c.events[g.event[k]]) && (c.profiles == nil || c.profiles[g.profile[k]]) {
			t.passed = append(t.passed, k)
		}
	}
	if len(t.passed) == 0 {
		return
	}
	t.visitor++
	me := t.visitor

	hasWon := false
	for n := range c.goals {
		for k := i; k < j; k++ {
			if g.event[k] == 0 && c.goalPaths[n] != nil && c.goalPaths[n][x.pages.list[g.page[k]].path] ||
				g.event[k] != 0 && c.goalEvents[n] != nil && c.goalEvents[n][x.events.list[g.event[k]].name] {
				t.goals[n][period]++
				if n == c.open && period == cur {
					hasWon = true
					t.converted[c.pointOf(g.ts[k])]++
				}
				break
			}
		}
	}

	began := x.origins.list[origin]
	t.entry.count(entry, me, period, hasWon)
	t.channel.count(began.channel, me, period, hasWon)
	t.source.count(began.source, me, period, hasWon)
	t.campaign.count(began.campaign, me, period, hasWon)

	total := &t.totals[period]
	total.visitors++
	only := j-i == 1
	profile, mixed := g.profile[t.passed[0]], false
	point, pointCould, could := -1, false, false
	for _, k := range t.passed {
		mixed = mixed || g.profile[k] != profile
		origin, event := x.origins.list[g.origin[k]], g.event[k]
		isView := event == 0
		t.ref.count(origin.ref, me, period, hasWon)
		var at *sums
		if period == cur {
			if point < 0 || point+1 < len(c.starts) && g.ts[k] >= c.starts[point+1] {
				point, pointCould = c.pointOf(g.ts[k]), false
				t.points[point].visitors++
			}
			at = &t.points[point]
		}
		if g.view[k] != 0 {
			if !could {
				could = true
				total.could++
				if only {
					total.left++
				}
			}
			if at != nil && !pointCould {
				pointCould = true
				at.could++
				if only {
					at.left++
				}
			}
		}
		page := &x.pages.list[g.page[k]]
		if page.fields != 0 {
			for _, pair := range x.pairsOf[page.fields] {
				t.pair.count(pair, me, period, hasWon)
			}
		}
		if !isView {
			e := x.events.list[event]
			t.event.count(e.name, me, period, hasWon)
			if t.detail != nil {
				t.detail.count(e.detail, me, period, hasWon)
			}
			continue
		}
		path := page.path
		t.page.count(path, me, period, hasWon)
		total.views++
		seconds, scroll := g.seconds[k], g.scroll[k]
		finished := scroll >= 90 && seconds >= 10 // As finishedSQL.
		if seconds != absent {
			total.seconds = append(total.seconds, seconds)
			if finished {
				total.finished++
			}
		}
		speed := g.speed[k]
		if speed != absent {
			t.paced[period]++
			for i, v := range g.speeds[speed] {
				if v != absent {
					t.pace[period][i] = append(t.pace[period][i], v)
				}
			}
		}
		if at == nil {
			continue
		}
		at.views++
		t.pageViews[path]++
		if c.quarters > 0 {
			t.hours[(g.ts[k]-c.quarter)/quarterHour]++
		}
		if speed != absent {
			if lcp := g.speeds[speed][0]; lcp != absent {
				t.pageLCP[path] = append(t.pageLCP[path], lcp)
			}
		}
		if seconds != absent {
			at.seconds = append(at.seconds, seconds)
			if finished {
				at.finished++
			}
			t.page.read(path, seconds, finished)
			t.channel.read(began.channel, seconds, finished)
			t.source.read(began.source, seconds, finished)
			t.campaign.read(began.campaign, seconds, finished)
			for _, pair := range x.pairsOf[page.fields] {
				t.pair.read(pair, seconds, finished)
			}
			if c.byPage {
				t.depth[scroll/5]++
			}
		}
	}
	if !mixed {
		t.profile.count(profile, me, period, hasWon)
		return
	}
	for _, k := range t.passed {
		values := x.profiles.list[g.profile[k]]
		for i, f := range c.facets {
			t.facets[i].count(values[f], me, period, hasWon)
		}
	}
}

const quarterHour = 900_000_000

func (c *scan) pointOf(ts int64) int {
	return sort.Search(len(c.starts), func(i int) bool { return c.starts[i] > ts }) - 1
}

// prepare turns the filters into tables of which numbers pass. The caller holds
// x.mu until the end.
func (x *siteIndex) prepare(q Query, goals []Goal, open string) *scan {
	c := &scan{x: x, goals: goals, open: -1, entry: -1,
		from: [2]int64{q.Start.UnixMicro(), q.PrevStart.UnixMicro()}, to: [2]int64{q.End.UnixMicro(), q.PrevEnd.UnixMicro()}}
	_, starts := q.Buckets()
	for _, t := range starts {
		c.starts = append(c.starts, t.UnixMicro())
	}
	c.quarter = c.from[cur] / quarterHour * quarterHour
	if q.hasHours() {
		c.quarters = int((c.to[cur]-c.quarter)/quarterHour) + 1
	}
	_, c.byPage = q.Filters["page"]
	_, c.byDetail = q.Filters["event"]

	pass := func(table *[]bool, n int, ok func(i int) bool) {
		if *table == nil {
			*table = make([]bool, n)
			for i := range *table {
				(*table)[i] = true
			}
		}
		for i := range *table {
			(*table)[i] = (*table)[i] && ok(i)
		}
	}
	id := func(w *words, value string) int32 {
		if id, ok := w.id[value]; ok {
			return id
		}
		return math.MaxInt32 // No hit has it.
	}
	for name, value := range q.Filters {
		if pair, ok := filteredPair(name, value); ok {
			v := id(x.pairs, pair)
			pass(&c.pages, len(x.pages.list), func(i int) bool { return slices.Contains(x.pairsOf[x.pages.list[i].fields], v) })
			continue
		}
		switch name {
		case "page":
			v := id(x.paths, value)
			pass(&c.paths, len(x.paths.text), func(i int) bool { return int32(i) == v })
		case "ref":
			v := id(x.refs, value)
			pass(&c.origins, len(x.origins.list), func(i int) bool { return x.origins.list[i].ref == v })
		case "event":
			v := id(x.names, value)
			pass(&c.events, len(x.events.list), func(i int) bool { return x.events.list[i].name == v })
		case "detail":
			v := id(x.details, value)
			pass(&c.events, len(x.events.list), func(i int) bool { return x.events.list[i].detail == v })
		case "channel":
			v := id(x.channels, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].channel == v })
		case "source":
			v := id(x.sources, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].source == v })
		case "campaign":
			v := id(x.campaigns, value)
			pass(&c.visits, len(x.origins.list), func(i int) bool { return x.origins.list[i].campaign == v })
		case "entry":
			c.entry = id(x.paths, value)
		default:
			f := slices.Index(profileNames[:], name)
			v := id(x.facets[f], value)
			pass(&c.profiles, len(x.profiles.list), func(i int) bool { return x.profiles.list[i][f] == v })
		}
	}
	if q.Search != "" {
		c.searchPages(strings.ToLower(q.Search))
	}
	for f, name := range profileNames {
		if of, ok := details[name]; ok {
			if _, ok := q.Filters[of]; !ok {
				continue
			}
		}
		c.facets = append(c.facets, f)
	}
	for i, g := range goals {
		if g.ID == open {
			c.open = i
		}
		w, to, other := x.paths, &c.goalPaths, &c.goalEvents
		if g.Kind == goalEvent {
			w, to, other = x.names, &c.goalEvents, &c.goalPaths
		}
		ok := make([]bool, len(w.text))
		for i, text := range w.text {
			ok[i] = g.matches(text)
		}
		*to, *other = append(*to, ok), append(*other, nil)
	}
	return c
}

// searchPages lets pages pass whose address or any title has this text.
func (c *scan) searchPages(text string) {
	x := c.x
	match := make([]bool, len(x.pages.list))
	for i, p := range x.pages.list {
		match[i] = strings.Contains(strings.ToLower(x.paths.text[p.path]), text) || strings.Contains(strings.ToLower(x.titles.text[p.title]), text)
	}
	found := make([]bool, len(x.paths.text))
	for _, g := range append(slices.Clone(x.segments), x.liveSeg) {
		for i, p := range g.page {
			if match[p] && g.event[i] == 0 { // An event may have a title that no view had.
				found[x.pages.list[p].path] = true
			}
		}
	}
	if c.paths == nil {
		c.paths = found
		return
	}
	for i := range c.paths {
		c.paths[i] = c.paths[i] && found[i]
	}
}

// run counts all visitors, on several processors if there are many.
func (c *scan) run(ctx context.Context) (*tally, error) {
	type job struct {
		g *segment
		n int
	}
	var jobs []job
	for _, g := range append(slices.Clone(c.x.segments), c.x.liveSeg) {
		for n, b := range g.blocks {
			if b.last >= c.from[prev] && b.first < c.to[cur] {
				jobs = append(jobs, job{g, n})
			}
		}
	}
	tallies := make([]*tally, max(1, min(runtime.GOMAXPROCS(0), len(jobs)/4)))
	var next atomic.Int64
	var wg sync.WaitGroup
	for w := range tallies {
		wg.Go(func() {
			t := c.newTally()
			tallies[w] = t
			for {
				i := int(next.Add(1)) - 1
				if i >= len(jobs) || ctx.Err() != nil {
					return
				}
				g := jobs[i].g
				first := jobs[i].n * blockSize
				for v := first; v < min(first+blockSize, len(g.start)-1); v++ {
					c.visitor(t, g, g.start[v], g.start[v+1])
				}
			}
		})
	}
	wg.Wait()
	for _, t := range tallies[1:] {
		tallies[0].add(t)
	}
	return tallies[0], ctx.Err()
}

// visitor finds the hits of both periods, the earlier one first.
func (c *scan) visitor(t *tally, g *segment, i, end int32) {
	for _, period := range [2]int{prev, cur} {
		for i < end && g.ts[i] < c.from[period] {
			i++
		}
		j := i
		for j < end && g.ts[j] < c.to[period] {
			j++
		}
		if j > i {
			c.visit(t, g, i, j, period)
		}
		i = j
	}
}

// stats answers a query. Goals and notes are filled in already.
func (x *siteIndex) stats(ctx context.Context, q Query, st *Stats) error {
	x.mu.RLock()
	defer x.mu.RUnlock()
	c := x.prepare(q, st.Goals, st.Goal)
	t, err := c.run(ctx)
	if err != nil {
		return err
	}
	for p, n := range c.facets { // Visitors with one profile, counted by it.
		for i, values := range x.profiles.list {
			for k := range t.profile.visitors {
				t.facets[p].visitors[k][values[n]] += t.profile.visitors[k][i]
			}
		}
	}

	st.HasData = x.rows > 0
	st.Totals, st.Previous = t.totals[cur].totals(), t.totals[prev].totals()
	unit, starts := q.Buckets()
	st.Unit, st.Series = unit, make([]Point, len(starts))
	for i, at := range starts {
		st.Series[i] = Point{at.Format("2006-01-02T15:04:05"), t.points[i].totals(), int(t.converted[i])}
	}
	if c.quarters > 0 {
		st.Hours = hoursOf(q, func(yield func(int64, float64) bool) {
			for i, n := range t.hours {
				if n > 0 && !yield(c.quarter/quarterHour+int64(i), float64(n)) {
					return
				}
			}
		})
	}
	for p, to := range []*Pace{cur: &st.Pace, prev: &st.PrevPace} {
		of := &t.pace[p]
		*to = Pace{Views: t.paced[p], LCP: quantile(of[0], 0.75), INP: quantile(of[1], 0.75), CLS: quantile(of[2], 0.75), TTFB: quantile(of[3], 0.75), Load: quantile(of[4], 0.75)}
		if to.CLS != nil {
			*to.CLS /= 1000
		}
	}
	if c.byPage {
		st.Depth = depthOf(t.depth)
	}
	for i := range st.Goals {
		st.Goals[i].Visitors, st.Goals[i].Previous = t.goals[i][cur], t.goals[i][prev]
	}

	put := func(name string, g *group, w *words, withEmpty bool) {
		st.Breakdowns[name] = g.rows(w, withEmpty, rowLimit(name))
	}
	put("page", t.page, x.paths, true)
	for i := range st.Breakdowns["page"] {
		r := &st.Breakdowns["page"][i]
		id := x.paths.id[r.Value]
		r.Title, r.Views, r.LCP = x.titles.text[t.title[id]], int(t.pageViews[id]), quantile(t.pageLCP[id], 0.75)
	}
	put("ref", t.ref, x.refs, false)
	put("event", t.event, x.names, false)
	put("entry", t.entry, x.paths, false)
	put("channel", t.channel, x.channels, true)
	put("source", t.source, x.sources, true)
	put("campaign", t.campaign, x.campaigns, false)
	if c.byDetail {
		put("detail", t.detail, x.details, false)
	}
	for i, f := range c.facets {
		put(profileNames[f], t.facets[i], x.facets[f], true)
	}
	st.putFields(t.pair.rows(x.pairs, false, math.MaxInt))
	return nil
}

// rows returns the values with the most visitors.
func (g *group) rows(w *words, withEmpty bool, limit int) []Row {
	var ids []int32
	for id, n := range g.visitors[cur] {
		if n > 0 && (id > 0 || withEmpty) {
			ids = append(ids, int32(id))
		}
	}
	slices.SortFunc(ids, func(a, b int32) int {
		return cmp.Or(cmp.Compare(g.visitors[cur][b], g.visitors[cur][a]), strings.Compare(w.text[a], w.text[b]))
	})
	out := []Row{}
	for _, id := range ids[:min(limit, len(ids))] {
		r := Row{Value: w.text[id], Visitors: int(g.visitors[cur][id]), Previous: int(g.visitors[prev][id]), Converted: int(g.visitors[won][id])}
		if g.seconds != nil {
			r.Finished = ratio(int(g.finished[id]), len(g.seconds[id]))
			r.Seconds = quantile(g.seconds[id], 0.5)
		}
		out = append(out, r)
	}
	return out
}
