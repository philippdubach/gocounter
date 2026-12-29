package app

import (
	"archive/zip"
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/duckdb/duckdb-go/v2"
	"golang.org/x/text/language"
)

// GoatCounter has two exports. The CSV has every hit, but only from the time
// "Individual pageviews" was on, which it is not by default. The JSON, a zip
// file, always has the whole history, but only as totals.

// goatExport is either of them. It can be read more than once.
type goatExport struct {
	step    time.Duration // How exact its times are.
	read    func(fn func(Event) error) error
	regions map[string]string // Names by code, known after read.
	empty   string            // What to tell if nothing is in it.
}

type goatResult struct {
	site        string
	hits        int
	first, last time.Time
	skipped     int       // Hits from after since, left out.
	since       time.Time // First hit that GoCounter counted itself.
	totals      bool
}

func (r goatResult) String() string {
	s := fmt.Sprintf("Imported %d hits from GoatCounter into %s, from %s to %s.",
		r.hits, r.site, r.first.Format(time.DateOnly), r.last.Format(time.DateOnly))
	if r.hits == 0 {
		s = fmt.Sprintf("Imported nothing into %s.", r.site)
	}
	if r.totals {
		s += "\nThis export has totals, not single visits: every page someone read counts as one visitor, as it does in GoatCounter."
	}
	if r.skipped > 0 {
		s += fmt.Sprintf("\nLeft out %d hits from after %s UTC, when GoCounter itself began to count. Add -overlap to import them too.",
			r.skipped, r.since.Format("2006-01-02 15:04"))
	}
	return s
}

// ImportGoatCounter adds the hits of an export. It replaces those of an earlier
// import from the same time, so importing twice is safe, and the parts of a
// history can come from several files. Unless overlap is set, it stops where
// GoCounter's own hits begin, so that no visit counts twice.
func (s *Store) ImportGoatCounter(site string, x *goatExport, overlap bool) (goatResult, error) {
	res := goatResult{site: site, totals: x.step == time.Hour}

	// Read all of it once before changing anything, to check it and to learn
	// which time it covers.
	var first, last time.Time
	n := 0
	err := x.read(func(e Event) error {
		if n == 0 || e.TS.Before(first) {
			first = e.TS
		}
		if n == 0 || e.TS.After(last) {
			last = e.TS
		}
		n++
		return nil
	})
	if err != nil {
		return res, err
	}
	if n == 0 {
		return res, errors.New(x.empty)
	}

	return res, s.change(context.Background(), func(tx *sql.Tx, conn *sql.Conn) error {
		var since sql.NullTime
		if !overlap {
			err := tx.QueryRow(`select min(ts) from events where site = ? and not imported`, site).Scan(&since)
			if err != nil {
				return err
			}
			if x.step == time.Second {
				// The export has whole seconds: a hit that both counted lies before ours.
				since.Time = since.Time.Truncate(time.Second)
			}
		}
		// Totals (those without a view_id) lie at the start of their hour.
		_, err := tx.Exec(`delete from events where site = ? and imported and ts < ?
			and (ts >= ? or view_id = '' and ts >= ?)`,
			site, last.Truncate(x.step).Add(x.step), first.Truncate(x.step), first.Truncate(time.Hour))
		if err != nil {
			return err
		}
		for code, name := range x.regions {
			if _, err := tx.Exec(`insert into regions values (?, ?) on conflict do nothing`, code, name); err != nil {
				return err
			}
		}
		return appendTo(conn, []string{"events"}, func(to ...*duckdb.Appender) error {
			room := importRoom{s: s}
			return x.read(func(e Event) error {
				if since.Valid && !e.TS.Before(since.Time) {
					res.skipped++
					res.since = since.Time
					return nil
				}
				if res.hits == 0 || e.TS.Before(res.first) {
					res.first = e.TS
				}
				if res.hits == 0 || e.TS.After(res.last) {
					res.last = e.TS
				}
				res.hits++
				row := e.row()
				if err := room.of(row); err != nil {
					return err
				}
				return to[0].AppendRow(row...)
			})
		})
	})
}

const goatColumns = 14

func goatCSV(site string, r io.ReadSeeker) *goatExport {
	return &goatExport{
		step: time.Second,
		empty: `there are no hits in this file. GoatCounter only puts them in a CSV from the time "Individual pageviews" ` +
			`was switched on in its settings; use its JSON export instead, which has the whole history`,
		read: func(fn func(Event) error) error {
			if _, err := r.Seek(0, io.SeekStart); err != nil {
				return err
			}
			c, err := openCSV(r)
			if err != nil {
				return err
			}
			c.ReuseRecord = true
			c.FieldsPerRecord = goatColumns
			if _, err := c.Read(); err != nil {
				return err
			}
			for n := 0; ; n++ {
				line, err := c.Read()
				if err == io.EOF {
					return nil
				}
				if err != nil {
					return err
				}
				if line[7] != "0" && line[7] != "" {
					continue // Bot
				}
				e, err := goatHit(site, line, n)
				if err == nil {
					err = fn(e)
				}
				if err != nil {
					l, _ := c.FieldPos(0)
					return fmt.Errorf("line %d: %w", l, err)
				}
			}
		},
	}
}

var versionSuffix = regexp.MustCompile(` [\d._]+$`)

func splitVersion(s string, parts int) (name, v string) {
	s = strings.TrimSpace(s)
	for _, os := range []string{"Linux", "Windows"} {
		if rest, ok := strings.CutPrefix(s, os+" "); ok {
			return os, version(rest, parts) // Not all are numbers: Linux Ubuntu, Windows XP.
		}
	}
	v = versionSuffix.FindString(s)
	return strings.TrimSuffix(s, v), version(strings.TrimSpace(v), parts)
}

func goatTime(s string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, time.DateTime} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", s)
}

// shortText is clip for a text of a file. It lets go of the line that the text is
// part of.
func shortText(s string, n int) string { return strings.Clone(clip(s, n)) }

func goatHit(site string, f []string, n int) (Event, error) {
	path, title, event, browser, system := f[0], f[1], f[2], f[4], f[5]
	session, ref, scheme, size, location, date := f[6], f[8], f[9], f[10], f[11], f[13]

	ts, err := goatTime(date)
	if err != nil {
		return Event{}, err
	}
	// GoatCounter stores whole seconds. Microseconds keep the order of the file,
	// which decides a visit's entry page and source.
	ts = ts.Add(time.Duration(n%1_000_000) * time.Microsecond)

	if strings.Trim(session, "0-") == "" {
		session = fmt.Sprint("none ", date, n) // Sessions were off: every hit is its own visitor.
	}
	widthStr, _, _ := strings.Cut(size, ",")
	width, _ := strconv.ParseFloat(widthStr, 64)

	e := Event{TS: ts, Site: site, Visitor: hashID("goatcounter", site, session), ViewID: fmt.Sprintf("goatcounter-%d", n),
		Title: shortText(title, 500), Device: device(int(width)), Imported: true}
	e.Browser, e.BrowserVersion = splitVersion(shortText(browser, 100), 1)
	e.OS, e.OSVersion = splitVersion(shortText(system, 100), 2)
	e.goatPath(path, event == "1" || event == "true")
	e.goatRef(ref, scheme)
	e.goatLocation(shortText(location, 20))
	return e, nil
}

func (e *Event) goatPath(path string, isEvent bool) {
	if isEvent {
		e.Name = shortText(path, 200)
	} else {
		e.Path = pagePath(shortText("/"+strings.TrimPrefix(path, "/"), maxPath))
	}
}

func (e *Event) goatLocation(code string) {
	var hasRegion bool
	if e.Country, _, hasRegion = strings.Cut(code, "-"); hasRegion {
		e.Region = code
	}
}

// goatRef reads a referrer. GoatCounter shortens most, but keeps the whole
// address of those that came through its API or with a campaign name. What it
// calls a campaign is the source of the visit; the names in utm_campaign are in
// neither export.
func (e *Event) goatRef(ref, scheme string) {
	defer func() { e.Ref, e.Source = shortText(e.Ref, 1000), shortText(e.Source, 200) }()
	switch {
	case strings.Contains(ref, "://"):
		e.Ref, e.Source = parseRef(ref, e.Site)
	case scheme == "h" && ref != "":
		e.Ref, e.Source = parseRef("https://"+ref, e.Site)
	default:
		e.Source = sourceName(ref)
		if e.Source == strings.ToLower(ref) {
			e.Source = ref // Keep GoatCounter's spelling of names it made itself.
		}
	}
}

func openZip(f io.ReadSeeker) (fs.FS, error) {
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return nil, err
	}
	return zip.NewReader(f.(io.ReaderAt), size)
}

// goatStat is a line of any file with totals. Each has a count, a page and a
// day or hour, and one more field.
type goatStat struct {
	Day, Hour string
	PathID    int `json:"path_id"`
	Count     int

	RefID     int `json:"ref_id"`
	BrowserID int `json:"browser_id"`
	SystemID  int `json:"system_id"`
	Location  string
	Language  string
	Width     int
}

// More than this means that the file is broken. All of it is in memory at once.
const (
	maxGoatVisits = 1_000_000 // Of one page on one day.
	maxGoatLines  = 2_000_000 // Of one day in a file.
	maxGoatNames  = 5_000_000 // In a file that says what the ids mean.
	maxGoatWord   = 64        // Bytes of a time, a place or a language.
)

// Bytes of all texts in the files that say what the ids mean.
var maxGoatTexts = 256 << 20

// goatTotals reads a file of totals day by day. They are sorted by time.
type goatTotals struct {
	name  string
	lines jsonFile
	next  *goatStat // Read, but not taken yet.
	day   string
}

func openTotals(fsys fs.FS, name string) (*goatTotals, io.Closer, error) {
	f, err := fsys.Open(name)
	if err != nil {
		return nil, nil, err
	}
	t := &goatTotals{name: name, lines: openJSON(f)}
	return t, f, t.advance()
}

func (t *goatTotals) advance() error {
	s := &goatStat{}
	if err := t.lines.read(s); err == io.EOF {
		t.next = nil
		return nil
	} else if err != nil {
		return fmt.Errorf("%s: %w", t.name, err)
	}
	if max(len(s.Day), len(s.Hour), len(s.Location), len(s.Language)) > maxGoatWord {
		return fmt.Errorf("%s: a time, a place or a language is longer than %d letters", t.name, maxGoatWord)
	}
	if s.Day == "" && len(s.Hour) > len(time.DateOnly) {
		s.Day = s.Hour[:len(time.DateOnly)]
	}
	if s.Day == "" || s.Day < t.day {
		return fmt.Errorf("%s: the lines are not sorted by time", t.name)
	}
	if s.Count < 0 || s.Count > maxGoatVisits {
		return fmt.Errorf("%s: invalid count %d", t.name, s.Count)
	}
	t.next, t.day = s, s.Day
	return nil
}

// take returns the lines of a day by page, and passes over those before it.
func (t *goatTotals) take(day string) (map[int][]*goatStat, error) {
	byPath, n := map[int][]*goatStat{}, 0
	for t.next != nil && t.next.Day <= day {
		if t.next.Day == day {
			if n++; n > maxGoatLines {
				return nil, fmt.Errorf("%s: more than %d lines for %s", t.name, maxGoatLines, day)
			}
			byPath[t.next.PathID] = append(byPath[t.next.PathID], t.next)
		}
		if err := t.advance(); err != nil {
			return nil, err
		}
	}
	return byPath, nil
}

// goatNames are the files that say what the ids in the others mean.
type goatNames struct {
	paths             map[int]goatPage
	refs              map[int]goatRef
	browsers, systems map[int]goatSystem
}

type (
	goatPage struct {
		ID          int
		Path, Title string
		Event       bool
	}
	goatRef struct {
		ID     int
		Ref    string
		Scheme string `json:"ref_scheme"`
	}
	goatSystem struct {
		ID            int
		Name, Version string
	}
	goatPlace struct {
		Country, Region string
		RegionName      string `json:"region_name"`
	}
)

func eachLine[T any](fsys fs.FS, name string, fn func(T) error) error {
	f, err := fsys.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	lines := openJSON(f)
	for range maxGoatNames {
		var v T
		if err := lines.read(&v); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := fn(v); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return fmt.Errorf("%s: more than %d lines", name, maxGoatNames)
}

// goatJSON makes one hit of every visit that the totals count. What belongs
// together is known for page, hour and referrer. Browser, system, country,
// language and screen are totals per page and day, so each of them adds up, but
// which browser came from which country is chance. The hits have no view_id:
// Stats leaves them out where it needs whole visits.
func goatJSON(site string, fsys fs.FS) *goatExport {
	x := &goatExport{step: time.Hour, regions: map[string]string{}, empty: "there are no visits in this export"}
	x.read = func(fn func(Event) error) error {
		// The files are in a folder named after the export.
		info, err := findFile(fsys, "info.json")
		if err != nil {
			return err
		}
		dir, err := fs.Sub(fsys, path.Dir(info))
		if err != nil {
			return err
		}
		return readGoatJSON(site, dir, x.regions, fn)
	}
	return x
}

func findFile(fsys fs.FS, name string) (found string, err error) {
	err = fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err == nil && path.Base(p) == name {
			found = p
			return fs.SkipAll
		}
		return err
	})
	if err == nil && found == "" {
		err = fmt.Errorf("not a GoatCounter JSON export: there is no %s in it", name)
	}
	return found, err
}

func readGoatJSON(site string, dir fs.FS, regions map[string]string, fn func(Event) error) error {
	var version string
	err := eachLine(dir, "info.json", func(i struct {
		Version string `json:"export_version"`
	}) error {
		version = i.Version
		return nil
	})
	if err != nil {
		return err
	}
	if !strings.HasPrefix(version, "1.") {
		return fmt.Errorf("this GoatCounter export has version %q, but GoCounter reads only version 1", version)
	}

	names := goatNames{map[int]goatPage{}, map[int]goatRef{}, map[int]goatSystem{}, map[int]goatSystem{}}
	size := 0
	add := func(texts ...*string) error {
		for _, s := range texts {
			*s = shortText(*s, 2*maxPath) // Cut to what is stored when a hit is made of it.
			size += len(*s)
		}
		if size > maxGoatTexts {
			return fmt.Errorf("the names are longer than %d MB", maxGoatTexts>>20)
		}
		return nil
	}
	systems := func(of map[int]goatSystem) func(goatSystem) error {
		return func(s goatSystem) error {
			s.Name, s.Version = shortText(s.Name, 100), shortText(s.Version, 100)
			of[s.ID] = s
			return add(&s.Name, &s.Version)
		}
	}
	err = errors.Join(
		eachLine(dir, "paths.jsonl", func(p goatPage) error {
			err := add(&p.Path, &p.Title)
			names.paths[p.ID] = p
			return err
		}),
		eachLine(dir, "refs.jsonl", func(r goatRef) error {
			err := add(&r.Ref, &r.Scheme)
			names.refs[r.ID] = r
			return err
		}),
		eachLine(dir, "browsers.jsonl", systems(names.browsers)),
		eachLine(dir, "systems.jsonl", systems(names.systems)),
		eachLine(dir, "locations.jsonl", func(l goatPlace) error {
			err := add(&l.Country, &l.Region, &l.RegionName)
			if l.Region != "" && l.RegionName != "" {
				regions[l.Country+"-"+l.Region] = l.RegionName
			}
			return err
		}),
	)
	if err != nil {
		return err
	}

	// What each of these files adds to a hit.
	parts := []struct {
		name  string
		apply func(e *Event, s *goatStat)
	}{
		{"browser_stats.jsonl", func(e *Event, s *goatStat) {
			b := names.browsers[s.BrowserID]
			e.Browser, e.BrowserVersion = splitVersion(b.Name+" "+b.Version, 1)
		}},
		{"system_stats.jsonl", func(e *Event, s *goatStat) {
			o := names.systems[s.SystemID]
			e.OS, e.OSVersion = splitVersion(o.Name+" "+o.Version, 2)
		}},
		{"location_stats.jsonl", func(e *Event, s *goatStat) { e.goatLocation(s.Location) }},
		{"language_stats.jsonl", func(e *Event, s *goatStat) { e.Lang = shortLanguage(s.Language) }},
		{"size_stats.jsonl", func(e *Event, s *goatStat) { e.Device = device(s.Width) }},
	}
	totals := make([]*goatTotals, len(parts))
	for i, p := range parts {
		t, f, err := openTotals(dir, p.name)
		if f != nil {
			defer f.Close()
		}
		if err != nil {
			return err
		}
		totals[i] = t
	}
	hits, f, err := openTotals(dir, "hit_stats.jsonl")
	if f != nil {
		defer f.Close()
	}
	if err != nil {
		return err
	}

	for hits.next != nil {
		day := hits.next.Day
		visits, err := hits.take(day)
		if err != nil {
			return err
		}
		ofDay := make([]map[int][]*goatStat, len(parts))
		for i, t := range totals {
			if ofDay[i], err = t.take(day); err != nil {
				return err
			}
		}
		for id, stats := range visits {
			page, ok := names.paths[id]
			if !ok {
				return fmt.Errorf("%s: page %d is not in paths.jsonl", hits.name, id)
			}
			events, err := goatVisits(site, page, stats, names.refs)
			if err != nil {
				return fmt.Errorf("%s: %w", hits.name, err)
			}
			// The same seed gives the same hits every time the file is read.
			chance := rand.New(rand.NewPCG(uint64(hashID(site, day)), uint64(id)))
			for i, p := range parts {
				for n, s := range shuffled(ofDay[i][id], len(events), chance) {
					if s != nil {
						p.apply(&events[n], s)
					}
				}
			}
			for _, e := range events {
				if err := fn(e); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// goatVisits returns the hits of one page on one day.
func goatVisits(site string, page goatPage, stats []*goatStat, refs map[int]goatRef) ([]Event, error) {
	all := 0
	for _, s := range stats { // Before making any of them.
		if all += s.Count; all > maxGoatVisits {
			return nil, fmt.Errorf("more than %d hits of %q on %s", maxGoatVisits, page.Path, s.Day)
		}
	}
	of := Event{Site: site, Title: shortText(page.Title, 500), Imported: true}
	of.goatPath(page.Path, page.Event)
	events := make([]Event, 0, all)
	for _, s := range stats {
		hour, err := goatTime(s.Hour)
		if err != nil {
			return nil, err
		}
		of.goatRef(refs[s.RefID].Ref, refs[s.RefID].Scheme) // Once, as all hits share the texts.
		for range s.Count {
			n := len(events)
			e := of
			e.TS = hour.Add(time.Duration(n) * time.Microsecond)
			e.Visitor = hashID("goatcounter total", site, s.Hour, strconv.Itoa(page.ID), strconv.Itoa(n))
			events = append(events, e)
		}
	}
	return events, nil
}

// shuffled spreads totals over n hits. If they add up to less, for example as
// GoatCounter was told not to collect browsers, the rest are nil.
func shuffled(stats []*goatStat, n int, chance *rand.Rand) []*goatStat {
	all := make([]*goatStat, 0, n)
	for _, s := range stats {
		for range min(s.Count, n-len(all)) {
			all = append(all, s)
		}
	}
	for len(all) < n {
		all = append(all, nil)
	}
	chance.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	return all
}

// shortLanguage turns the three letters GoatCounter has (deu) into the code
// that browsers send (de).
func shortLanguage(iso string) string {
	base, err := language.ParseBase(iso)
	if err != nil {
		return iso
	}
	return cmp.Or(base.String(), iso)
}
