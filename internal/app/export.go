package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/duckdb/duckdb-go/v2"
)

// An export has one line per hit, oldest first: the columns of events, and for
// views the reading time, scroll depth and speed, empty if unknown.
var exportColumns = []string{"ts", "site", "name", "visitor", "view_id", "path", "title", "ref", "source", "campaign",
	"browser", "os", "device", "country", "lang", "imported", "seconds", "scroll",
	"region", "browser_version", "os_version",
	"detail", "lcp", "inp", "cls", "ttfb",
	"load", "fields"}

// Exports from before columns were added end earlier.
var exportWidths = []int{18, 21, 26, len(exportColumns)}

// exportWidth is the number of columns, or 0 if the header is not of an export.
func exportWidth(header []string) int {
	n := len(header)
	if slices.Contains(exportWidths, n) && slices.Equal(header, exportColumns[:n]) {
		return n
	}
	return 0
}

// csvCell keeps a spreadsheet from taking visitor text for a formula. It also
// escapes a leading quote, so restore can undo the change without loss.
func csvCell(s string) string {
	if s != "" && (strings.IndexByte("=+-@\t\r'", s[0]) >= 0 || hiddenFormula.MatchString(s)) {
		s = "'" + s
	}
	return splitFormula.ReplaceAllString(s, "$1'$2")
}

// appendCell adds a cell to a line of an export, after csvCell and in quotes. A
// text that begins with one of plainStart and has no byte of plainNever needs
// neither. Nearly all are like that, and looking at each byte once is much quicker.
func appendCell(line []byte, s string) []byte {
	if s == "" {
		return line
	}
	if plainStart[s[0]] {
		i := 0
		for i < len(s) && !plainNever[s[i]] {
			i++
		}
		if i == len(s) {
			return append(line, s...)
		}
	}
	line = append(line, '"')
	line = append(line, strings.ReplaceAll(csvCell(s), `"`, `""`)...)
	return append(line, '"')
}

var plainStart, plainNever = func() (start, never [256]bool) {
	for _, c := range []byte("/0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz") {
		start[c] = true
	}
	for _, c := range []byte(",;\"\r\n") {
		never[c] = true
	}
	return start, never
}()

func csvValue(s string) string {
	s = strings.TrimPrefix(s, "'")
	if !strings.ContainsAny(s, ";\r\n") {
		return s
	}
	return escapedFormula.ReplaceAllString(s, "$1$2")
}

// In many countries spreadsheets split lines at semicolons, whatever is inside,
// so a formula can begin after one too, also behind spaces and quotes, which many
// leave out. An added quote is told from one that was there by adding one there
// as well.
var (
	hiddenFormula  = regexp.MustCompile(`^[\s\v\p{Z}"]+[=+\-@]`)
	splitFormula   = regexp.MustCompile(`([;\r\n][\s\v\p{Z}"']*)([=+\-@\t])`)
	escapedFormula = regexp.MustCompile(`([;\r\n][\s\v\p{Z}"']*)'([=+\-@\t])`)
)

// Export reads a part of the hits at a time, because DuckDB makes the whole
// answer before the first row, and does not count it to its own limit.
func (s *Store) Export(ctx context.Context, site string, w io.Writer) error {
	begins, err := s.exportParts(ctx, site)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(w, strings.Join(exportColumns, ",")+"\n"); err != nil {
		return err
	}
	conn, err := s.db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	for i, from := range begins {
		to := "infinity" // For the last part: hits go on arriving.
		if i+1 < len(begins) {
			to = begins[i+1].Format(duckTime)
		}
		if err := exportPart(ctx, conn, site, from.Format(duckTime), to, w); err != nil {
			return err
		}
	}
	return nil
}

const duckTime = "2006-01-02 15:04:05.999999"

// exportSize is about how many bytes the answer for one part of an export takes.
var exportSize = 256 << 20

// exportParts returns the times at which the parts of an export begin.
func (s *Store) exportParts(ctx context.Context, site string) (begins []time.Time, err error) {
	rows, err := s.db.QueryContext(ctx, `
		select min(ts) from (
			select ts, sum(500 + strlen(path) + strlen(title) + strlen(ref) + strlen(source) + strlen(campaign) + strlen(detail) + strlen(fields))
				over (order by ts rows unbounded preceding) // ? as part
			from events where site = ?
		) group by part order by 1`, exportSize, site)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		if len(begins) == 0 || t.After(begins[len(begins)-1]) { // All hits of one moment are in one part.
			begins = append(begins, t)
		}
	}
	return begins, rows.Err()
}

// exportPart writes the hits from from to to, which are times as DuckDB reads them.
func exportPart(ctx context.Context, conn *sql.Conn, site, from, to string, w io.Writer) error {
	var lines []byte
	return eachChunk(ctx, conn, exportQuery, func(c chunk) error {
		lines = appendLines(lines[:0], c)
		_, err := w.Write(lines)
		return err
	}, site, from, to)
}

// appendLines adds a line for each row of an answer to exportQuery.
func appendLines(lines []byte, c chunk) []byte {
	ts, visitor, imported := column[int64](c, 0), column[int64](c, 1), column[int32](c, 2)
	var numbers [len(exportNumbers)][]int32
	for i := range numbers {
		numbers[i] = column[int32](c, 3+i)
	}
	var texts [len(exportTexts)][]text
	for i := range texts {
		texts[i] = column[text](c, 3+len(numbers)+i)
	}
	cells := make([]string, len(exportColumns))
	for r := range c.rows {
		cells[0], cells[3], cells[15] = time.UnixMicro(ts[r]).UTC().Format(time.RFC3339Nano), strconv.FormatInt(visitor[r], 10), strconv.FormatBool(imported[r] != 0)
		for i, at := range exportNumbers {
			if cells[at] = ""; numbers[i][r] != noNumber {
				cells[at] = strconv.Itoa(int(numbers[i][r]))
			}
		}
		for i, at := range exportTexts {
			cells[at] = texts[i][r].view()
		}
		for i, cell := range cells {
			if i > 0 {
				lines = append(lines, ',')
			}
			lines = appendCell(lines, cell)
		}
		lines = append(lines, '\n')
	}
	return lines
}

// Where the measured numbers and the texts are in exportColumns.
var (
	exportNumbers = [...]int{16, 17, 22, 23, 24, 25, 26}
	exportTexts   = [...]int{1, 2, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 18, 19, 20, 21, 27}
)

// noNumber stands for a number that was not measured.
const noNumber = math.MinInt32

// exportQuery asks for the time, the visitor and whether the hit was imported,
// then for exportNumbers and exportTexts. eachChunk wants no nulls.
var exportQuery = func() string {
	const part = `site = $1 and ts >= $2::timestamp and ts < $3::timestamp`
	q := `with e as (select * from events where ` + part + `), g as (
			select view_id, max(seconds) as seconds, max(scroll) as scroll
			from engagement where site = $1 and view_id in (select view_id from e) group by view_id
		), p as (
			select view_id, max(lcp) as lcp, max(inp) as inp, max(cls) as cls, max(ttfb) as ttfb, max(load) as load
			from speed where site = $1 and view_id in (select view_id from e) group by view_id
		)
		select epoch_us(ts)::bigint, visitor::bigint, imported::integer`
	for _, at := range exportNumbers {
		q += `, coalesce(` + exportColumns[at] + `, ` + strconv.Itoa(noNumber) + `)::integer`
	}
	for _, at := range exportTexts {
		q += `, coalesce(e.` + exportColumns[at] + `, '')`
	}
	return q + ` from e left join g on g.view_id = e.view_id and e.name = '' left join p on p.view_id = e.view_id and e.name = '' order by ts`
}()

func (a *App) handleExport(w http.ResponseWriter, r *http.Request) {
	site := r.URL.Query().Get("site")
	if !slices.Contains(a.sites, site) {
		http.Error(w, "unknown site", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", site+".csv"))
	if err := a.store.Export(r.Context(), site, &patientWriter{ResponseWriter: w}); err != nil {
		slog.Error("export", "err", err)
		panic(http.ErrAbortHandler) // Show the download as failed, not as complete.
	}
}

// readExport calls fn for each line of an export.
func readExport(site string, r io.Reader, fn func(e Event, g *Engagement, p *Speed) error) error {
	c, err := openCSV(r)
	if err != nil {
		return err
	}
	c.ReuseRecord = true
	if header, err := c.Read(); err != nil || exportWidth(header) == 0 {
		return errors.Join(errors.New("not a GoCounter export"), err)
	}
	for {
		f, err := c.Read()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		e, g, p, err := exportedHit(site, f)
		if err == nil {
			err = fn(e, g, p)
		}
		if err != nil {
			line, _ := c.FieldPos(0)
			return fmt.Errorf("line %d: %w", line, err)
		}
	}
}

// exportedHit reads one line. Of a view, what was measured is nil if nothing was.
func exportedHit(site string, f []string) (e Event, g *Engagement, p *Speed, err error) {
	for i := range f {
		f[i] = csvValue(f[i])
	}
	if f[1] != site {
		return e, nil, nil, fmt.Errorf("the export is for %s, not %s", f[1], site)
	}
	ts, err1 := time.Parse(time.RFC3339Nano, f[0])
	visitor, err2 := strconv.ParseInt(f[3], 10, 64)
	imported, err3 := strconv.ParseBool(f[15])
	err = errors.Join(err1, err2, err3)
	e = Event{TS: ts.UTC(), Site: site, Name: f[2], Visitor: visitor, ViewID: f[4], Path: f[5], Title: f[6], Ref: f[7], Source: f[8],
		Campaign: f[9], Browser: f[10], OS: f[11], Device: f[12], Country: f[13], Lang: f[14], Imported: imported}
	if e.Name == "" && !strings.HasPrefix(e.Path, "/") {
		e.Path = "/" + e.Path // The dashboard puts the site in front of it, for links.
	}
	num := func(s string) int32 {
		if s == "" {
			return -1
		}
		n, e := strconv.ParseInt(s, 10, 32)
		err = errors.Join(err, e)
		return int32(n)
	}
	bounded := func(s string, lo, hi int32, what string) int32 {
		if s == "" {
			return -1
		}
		n, e := strconv.ParseInt(s, 10, 32)
		if e == nil && (int32(n) < lo || int32(n) > hi) {
			e = fmt.Errorf("%s is out of range", what)
		}
		err = errors.Join(err, e)
		return int32(n)
	}
	if (f[16] == "") != (f[17] == "") {
		err = errors.Join(err, errors.New("seconds and scroll must both be present or empty"))
	}
	seconds, scroll := bounded(f[16], 0, 4*3600, "seconds"), bounded(f[17], 0, 100, "scroll")
	if f[16] != "" {
		g = &Engagement{e.TS, site, e.ViewID, seconds, scroll}
	}
	if len(f) > 18 {
		e.Region, e.BrowserVersion, e.OSVersion = f[18], f[19], f[20]
	}
	if len(f) > 21 {
		e.Detail = f[21]
		load := ""
		if len(f) > 26 {
			load = f[26]
			var bad error
			e.Fields, bad = exportedFields(f[27])
			err = errors.Join(err, bad)
		}
		if strings.Join(f[22:26], "")+load != "" {
			p = &Speed{e.TS, site, e.ViewID, num(f[22]), num(f[23]), num(f[24]), num(f[25]), num(load)}
		}
	}
	return e, g, p, err
}

// Restore puts the hits of an export back. Hits from before or after the time
// the export covers stay. If there are hits within it, they are replaced when
// force is set; otherwise nothing changes and Restore returns an error.
func (s *Store) Restore(site string, r io.ReadSeeker, force bool) (n int, err error) {
	// Read all of it once before changing anything, to check it and to learn
	// which time it covers.
	var first, last time.Time
	err = readExport(site, r, func(e Event, _ *Engagement, _ *Speed) error {
		if n == 0 || e.TS.Before(first) {
			first = e.TS
		}
		if n == 0 || e.TS.After(last) {
			last = e.TS
		}
		n++
		return nil
	})
	if err != nil || n == 0 {
		return 0, err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}

	return n, s.change(context.Background(), func(tx *sql.Tx, conn *sql.Conn) error {
		const covered = `from events where site = ? and ts between ? and ?`
		var there int
		if err := tx.QueryRow(`select count(*) `+covered, site, first, last).Scan(&there); err != nil {
			return err
		}
		if there > 0 && !force {
			return fmt.Errorf("%s already has %d hits between %s and %s; add -replace to replace them with the %d in the file",
				site, there, first.Format(time.DateTime), last.Format(time.DateTime), n)
		}
		for _, table := range measurements {
			if _, err := tx.Exec(`delete from `+table+` where site = ? and view_id in (select view_id `+covered+`)`,
				site, site, first, last); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`delete `+covered, site, first, last); err != nil {
			return err
		}
		err := appendTo(conn, []string{"events", "engagement", "speed"}, func(to ...*duckdb.Appender) error {
			room := importRoom{s: s}
			return readExport(site, r, func(e Event, g *Engagement, p *Speed) error {
				row := e.row()
				if err := room.of(row); err != nil {
					return err
				}
				err := to[0].AppendRow(row...)
				if err == nil && g != nil {
					err = to[1].AppendRow(g.row()...)
				}
				if err == nil && p != nil {
					err = to[2].AppendRow(p.row()...)
				}
				return err
			})
		})
		if err != nil {
			return err
		}
		return tidyEvents(tx, `site = ? and ts between ? and ?`, site, first, last) // The export may be older.
	})
}
