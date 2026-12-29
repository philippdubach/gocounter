package app

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

const goatHeader = "2Path,Title,Event,UserAgent,Browser,System,Session,Bot,Referrer,Referrer scheme,Screen size,Location,FirstVisit,Date\n"

// Lines as GoatCounter writes them, for a day that the dates are filled in with.
var goatFiles = map[string]string{
	"info.json":      `{"export_version": "1.0", "created_for": "stats.example.com"}`,
	"paths.jsonl":    `{"id":1,"path":"/a","title":"A"}` + "\n" + `{"id":2,"path":"/b","title":""}` + "\n" + `{"id":3,"path":"sign up","title":"","event":true}`,
	"refs.jsonl":     `{"id":1,"ref":"","ref_scheme":"o"}` + "\n" + `{"id":2,"ref":"news.ycombinator.com/item","ref_scheme":"h"}` + "\n" + `{"id":3,"ref":"newsletter","ref_scheme":"c"}`,
	"browsers.jsonl": `{"id":1,"name":"Firefox","version":"140"}` + "\n" + `{"id":2,"name":"","version":""}`,
	"systems.jsonl":  `{"id":1,"name":"macOS","version":"10.15"}` + "\n" + `{"id":2,"name":"Linux","version":"Ubuntu"}`,
	"locations.jsonl": `{"country":"CH","region":"ZH","country_name":"Switzerland","region_name":"Zurich"}` + "\n" +
		`{"country":"DE","region":"","country_name":"Germany","region_name":""}`,
	"languages.jsonl":      `{"iso_639_3":"deu","name":"German"}`,
	"browser_stats.jsonl":  `{"day":"DAY","path_id":1,"browser_id":1,"count":4}` + "\n" + `{"day":"DAY","path_id":1,"browser_id":2,"count":1}`,
	"system_stats.jsonl":   `{"day":"DAY","path_id":1,"system_id":1,"count":2}` + "\n" + `{"day":"DAY","path_id":1,"system_id":2,"count":3}`,
	"location_stats.jsonl": `{"day":"DAY","path_id":1,"location":"CH-ZH","count":3}` + "\n" + `{"day":"DAY","path_id":1,"location":"DE","count":2}`,
	"language_stats.jsonl": `{"day":"DAY","path_id":1,"language":"deu","count":5}`,
	"size_stats.jsonl":     `{"day":"DAY","path_id":1,"width":390,"count":1}` + "\n" + `{"day":"DAY","path_id":1,"width":1920,"count":4}`,
	"hit_stats.jsonl": `{"hour":"DAYT08:00:00Z","path_id":1,"ref_id":2,"count":3}` + "\n" + `{"hour":"DAYT08:00:00Z","path_id":2,"ref_id":1,"count":1}` + "\n" +
		`{"hour":"DAYT09:00:00Z","path_id":1,"ref_id":3,"count":2}` + "\n" + `{"hour":"DAYT09:00:00Z","path_id":3,"ref_id":1,"count":1}`,
}

func goatZip(t *testing.T, day string, change map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for name, text := range goatFiles {
		if c, ok := change[name]; ok {
			text = c
		}
		w, err := z.Create("goatcounter-export-x/" + name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(strings.ReplaceAll(text, "DAY", day)))
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func visitors(rows []Row) map[string]int {
	m := map[string]int{}
	for _, r := range rows {
		m[r.Value] = r.Visitors
	}
	return m
}

func TestImportGoatTotals(t *testing.T) {
	s, _ := testServer(t)
	in := &Ingest{store: s}
	day := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly)
	file := goatZip(t, day, nil)
	for range 2 { // The second import replaces the first.
		r, err := importFile(in, "example.com", bytes.NewReader(file), importOptions{})
		if err != nil || r.(goatResult).hits != 7 {
			t.Fatal(r, err)
		}
	}

	// As a Mac unpacks it.
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range goatFiles {
		if err := os.WriteFile(filepath.Join(dir, "x", name), []byte(strings.ReplaceAll(text, "DAY", day)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if r, err := importPath(in, "example.com", dir, importOptions{}); err != nil || r.(goatResult).hits != 7 {
		t.Fatal(r, err)
	}

	q := statsQuery(day, nil)
	st, err := s.Stats(t.Context(), q)
	if err != nil {
		t.Fatal(err)
	}
	if st.Totals.Visitors != 7 || st.Totals.Views != 6 || st.Totals.Bounce != nil {
		t.Errorf("totals: %+v", st.Totals)
	}
	for name, want := range map[string]map[string]int{
		"page":    {"/a": 5, "/b": 1},
		"event":   {"sign up": 1},
		"source":  {"Hacker News": 3, "newsletter": 2, "": 2},
		"browser": {"Firefox": 4, "": 3},
		"os":      {"macOS": 2, "Linux": 3, "": 2},
		"country": {"CH": 3, "DE": 2, "": 2},
		"lang":    {"de": 5, "": 2},
		"device":  {"Phone": 1, "Desktop": 4, "": 2},
		"entry":   {}, // Not known.
	} {
		have := visitors(st.Breakdowns[name])
		if len(have) != len(want) {
			t.Errorf("%s: %v, want %v", name, have, want)
		}
		for k, n := range want {
			if have[k] != n {
				t.Errorf("%s %q: %d, want %d", name, k, have[k], n)
			}
		}
	}
	if st, err = s.Stats(t.Context(), statsQuery(day, map[string]string{"country": "CH"})); err != nil {
		t.Fatal(err)
	}
	if r := st.Breakdowns["region"]; len(r) != 1 || r[0].Title != "Zurich" {
		t.Errorf("regions: %+v", r)
	}

	for name, change := range map[string]map[string]string{
		"a newer version": {"info.json": `{"export_version": "2.0"}`},
		"an unknown page": {"paths.jsonl": `{"id":9,"path":"/a"}`},
		"broken lines":    {"hit_stats.jsonl": `{"hour":"DAYT08:00:00Z","path_id":1,`},
		"not sorted":      {"hit_stats.jsonl": `{"hour":"DAYT08:00:00Z","path_id":1,"count":1}{"hour":"2001-01-01T08:00:00Z","path_id":1,"count":1}`},
		"no visits":       {"hit_stats.jsonl": ""},
		// A file of a few hundred bytes must not ask for all the memory there is.
		"a huge count":  {"hit_stats.jsonl": `{"hour":"DAYT08:00:00Z","path_id":1,"count":100000000}`},
		"a huge sum":    {"hit_stats.jsonl": strings.Repeat(`{"hour":"DAYT08:00:00Z","path_id":1,"count":900000}`, 200)},
		"a huge text":   {"paths.jsonl": `{"id":1,"path":"/` + strings.Repeat("a", 2*maxRecord) + `"}`},
		"a huge number": {"refs.jsonl": strings.Repeat("1", 2*maxRecord)},
	} {
		if _, err := importFile(in, "example.com", bytes.NewReader(goatZip(t, day, change)), importOptions{}); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
	if n := count(t, s); n != 7 {
		t.Errorf("a failed import changed the data: %d hits", n)
	}
}

func TestImportGoatParts(t *testing.T) {
	s, _ := testServer(t)
	in := &Ingest{store: s}
	hit := func(path, at string) string { return path + ",,0,, , ,1f,0,,o,,,1," + at + "\n" }
	load := func(file string, o importOptions) goatResult {
		t.Helper()
		r, err := importFile(in, "example.com", strings.NewReader(file), o)
		if err != nil {
			t.Fatal(err)
		}
		return r.(goatResult)
	}
	expect := func(want int) {
		t.Helper()
		if n := count(t, s); n != want {
			t.Errorf("%d hits, want %d", n, want)
		}
	}

	// Two parts of a history; either may come again.
	old := goatHeader + hit("/a", "2024-01-01T10:00:00Z") + hit("/b", "2024-01-01T10:00:00Z")
	load(old, importOptions{})
	load(goatHeader+hit("/a", "2025-01-01T10:20:00Z")+hit("/b", "2025-01-01T10:30:00Z"), importOptions{})
	load(old, importOptions{})
	expect(4)

	// Single visits take the place of totals from the same time, and back.
	totals := goatZip(t, "2025-01-01", map[string]string{"hit_stats.jsonl": `{"hour":"DAYT09:00:00Z","path_id":1,"ref_id":1,"count":3}
		{"hour":"DAYT10:00:00Z","path_id":1,"ref_id":1,"count":5}`})
	if _, err := importFile(in, "example.com", bytes.NewReader(totals), importOptions{}); err != nil {
		t.Fatal(err)
	}
	expect(2 + 8)
	load(goatHeader+hit("/a", "2025-01-01T10:20:00Z")+hit("/b", "2025-01-01T10:30:00Z"), importOptions{})
	expect(2 + 3 + 2)

	// What GoCounter counted itself does not count twice, not even within the
	// same second: the export has no fractions of one.
	own := Event{TS: time.Date(2025, 6, 1, 12, 0, 0, 466_000_000, time.UTC), Site: "example.com", ViewID: "own", Path: "/"}
	if err := s.Save("events", own.row()); err != nil {
		t.Fatal(err)
	}
	both := goatHeader + hit("/a", "2025-06-01T11:59:59Z") + hit("/a", "2025-06-01T12:00:00Z") + hit("/a", "2025-06-02T12:00:00Z")
	if r := load(both, importOptions{}); r.hits != 1 || r.skipped != 2 || !strings.Contains(r.String(), "Left out 2 hits") {
		t.Errorf("%+v", r)
	}
	expect(7 + 1 + 1)
	load(both, importOptions{overlap: true})
	expect(7 + 1 + 3)

	if _, err := importFile(in, "example.com", strings.NewReader(goatHeader), importOptions{}); err == nil || !strings.Contains(err.Error(), "JSON export") {
		t.Error("an empty export should point to the JSON export:", err)
	}
}

// Referrers as they are in real exports.
func TestGoatRef(t *testing.T) {
	for _, c := range []struct{ ref, scheme, page, source string }{
		{"", "o", "", ""},
		{"Hacker News", "g", "", "Hacker News"},
		{"Email", "g", "", "Email"},
		{"newsletter", "c", "", "newsletter"},
		{"com.linkedin.android", "o", "", "LinkedIn"},
		{"perplexity", "c", "", "Perplexity"},
		{"blog.example.org/p", "h", "blog.example.org/p", "blog.example.org"},
		{"https://news.ycombinator.com/item?id=1", "o", "news.ycombinator.com/item", "Hacker News"},
		{"https://t.co/abc", "c", "t.co/abc", "X"},
		{"https://example.com/b", "o", "", ""},
	} {
		e := Event{Site: "example.com"}
		if e.goatRef(c.ref, c.scheme); e.Ref != c.page || e.Source != c.source {
			t.Errorf("%q: page %q, source %q", c.ref, e.Ref, e.Source)
		}
	}
}

func count(t *testing.T, s *Store) (n int) {
	t.Helper()
	if err := s.db.QueryRow(`select count(*) from events`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func statsQuery(day string, filters map[string]string) Query {
	from, _ := time.Parse(time.DateOnly, day)
	to := from.AddDate(0, 0, 1)
	return Query{Site: "example.com", Loc: time.UTC, Start: from, End: to, FullEnd: to,
		PrevStart: from.AddDate(0, 0, -1), PrevEnd: from, Filters: filters}
}

// A small file can unpack to very much: texts are cut as they are read, and all
// of them together have a limit.
func TestGoatTextsAreShort(t *testing.T) {
	defer func(was int) { maxGoatTexts = was }(maxGoatTexts)
	long := strings.Repeat("x", 450_000)
	day := time.Now().UTC().AddDate(0, 0, -2).Format(time.DateOnly)
	read := func(change map[string]string) (list []Event, err error) {
		b := goatZip(t, day, change)
		z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			t.Fatal(err)
		}
		err = goatJSON("example.com", z).read(func(e Event) error {
			list = append(list, e)
			return nil
		})
		return list, err
	}
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	list, err := read(map[string]string{
		"paths.jsonl":     `{"id":1,"path":"/` + long + `","title":"` + long + `"}`,
		"refs.jsonl":      `{"id":2,"ref":"example.org/` + long + `","ref_scheme":"h"}`,
		"browsers.jsonl":  `{"id":1,"name":"` + long + `","version":"1"}`,
		"hit_stats.jsonl": `{"hour":"DAYT08:00:00Z","path_id":1,"ref_id":2,"count":2000}`,
	})
	runtime.ReadMemStats(&after)
	if err != nil || len(list) != 2000 {
		t.Fatalf("%d hits, %v", len(list), err)
	}
	for _, e := range list[:1] {
		if len(e.Path) != maxPath || len(e.Title) != 500 || len(e.Ref) != 1000 || len(e.Browser) > 100 || e.Source != "example.org" {
			t.Errorf("path %d, title %d, referrer %d, browser %d, source %q", len(e.Path), len(e.Title), len(e.Ref), len(e.Browser), e.Source)
		}
	}
	if took := (after.TotalAlloc - before.TotalAlloc) >> 20; took > 100 {
		t.Errorf("reading took %d MB", took)
	}
	if _, err := read(map[string]string{"location_stats.jsonl": `{"day":"DAY","path_id":1,"location":"` + long + `","count":1}`}); err == nil {
		t.Error("a place of 450 KB was read")
	}
	maxGoatTexts = 20
	if _, err := read(nil); err == nil || !strings.Contains(err.Error(), "the names are longer") {
		t.Errorf("no limit on all names: %v", err)
	}
}
