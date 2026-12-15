package main

import (
	"bufio"
	"compress/gzip"
	"database/sql/driver"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var versionSuffix = regexp.MustCompile(` [\d._]+$`)

// ImportGoatCounter reads a GoatCounter CSV export, plain or gzipped. It
// replaces rows from an earlier import, so running it twice is safe.
func (s *Store) ImportGoatCounter(site string, r io.Reader) (n int, err error) {
	br := bufio.NewReader(r)
	var in io.Reader = br
	if magic, _ := br.Peek(2); string(magic) == "\x1f\x8b" {
		gz, err := gzip.NewReader(br)
		if err != nil {
			return 0, err
		}
		in = gz
	}
	c := csv.NewReader(in)
	header, err := c.Read()
	if err != nil {
		return 0, fmt.Errorf("read header: %w", err)
	}
	if len(header) != 14 || header[0] != "2Path" {
		return 0, errors.New("not a GoatCounter CSV export, version 2")
	}

	// Read everything before changing the database, so a bad file changes nothing.
	var rows [][]driver.Value
	for {
		line, err := c.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return 0, err
		}
		if line[7] != "0" && line[7] != "" {
			continue // Bot
		}
		e, err := goatEvent(site, line, len(rows))
		if err != nil {
			l, _ := c.FieldPos(0)
			return 0, fmt.Errorf("line %d: %w", l, err)
		}
		rows = append(rows, e.row())
	}
	return len(rows), s.replace("events", rows, `delete from events where site = ? and imported`, site)
}

func goatEvent(site string, f []string, n int) (Event, error) {
	path, title, event, browser, system := f[0], f[1], f[2], f[4], f[5]
	session, ref, scheme, size, location, date := f[6], f[8], f[9], f[10], f[11], f[13]

	ts, err := time.Parse(time.RFC3339, date)
	if err != nil {
		if ts, err = time.Parse(time.DateTime, date); err != nil {
			return Event{}, fmt.Errorf("invalid date %q", date)
		}
	}
	// GoatCounter stores whole seconds. Microseconds keep the order of the file,
	// which decides a visit's entry page and source.
	ts = ts.UTC().Add(time.Duration(n%1_000_000) * time.Microsecond)

	id := strconv.Itoa(n)
	if strings.Trim(session, "0-") == "" {
		session = "none " + id // Sessions were off: every hit is its own visitor.
	}
	widthStr, _, _ := strings.Cut(size, ",")
	width, _ := strconv.ParseFloat(widthStr, 64)
	country, _, _ := strings.Cut(location, "-")

	e := Event{TS: ts, Site: site, Visitor: hashID("goatcounter", site, session), ViewID: "goatcounter-" + id,
		Path: path, Title: title, Browser: versionSuffix.ReplaceAllString(browser, ""),
		OS: versionSuffix.ReplaceAllString(system, ""), Device: device(int(width)), Country: country, Imported: true}
	if isEvent, _ := strconv.ParseBool(event); isEvent {
		e.Name, e.Path = path, ""
	} else if !strings.HasPrefix(path, "/") {
		e.Path = "/" + path
	}
	switch scheme {
	case "h":
		e.Ref, e.Source = parseRef("https://"+strings.TrimPrefix(strings.TrimPrefix(ref, "https://"), "http://"), site)
	case "c":
		e.Source, e.Campaign = sourceName(ref), ref
	default:
		e.Source = sourceName(ref)
		if e.Source == strings.ToLower(ref) {
			e.Source = ref // Keep GoatCounter's spelling of names it made itself.
		}
	}
	return e, nil
}
