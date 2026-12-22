package app

import (
	"bufio"
	"compress/gzip"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// importPath reads one file, or the folder that a GoatCounter JSON export
// becomes once unpacked. Browsers on a Mac may unpack it by themselves.
func importPath(in *Ingest, site, path string, o importOptions) (fmt.Stringer, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return in.store.ImportGoatCounter(site, goatJSON(site, os.DirFS(path)), o.overlap)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return importFile(in, site, f, o)
}

type importOptions struct {
	replace bool     // Of Restore.
	overlap bool     // Of ImportGoatCounter.
	params  []string // Of ImportLog.
}

type importable interface {
	io.ReadSeeker
	io.ReaderAt
}

// importFile tells from the start what kind of file it is.
func importFile(in *Ingest, site string, f importable, o importOptions) (fmt.Stringer, error) {
	r, err := unzip(f)
	if err != nil {
		return nil, err
	}
	start, _ := r.Peek(64 << 10)
	if strings.HasPrefix(string(start), "PK\x03\x04") {
		archive, err := openZip(f)
		if err != nil {
			return nil, err
		}
		return in.store.ImportGoatCounter(site, goatJSON(site, archive), o.overlap)
	}
	first, _, _ := strings.Cut(strings.TrimSpace(string(start)), "\n")
	if _, isLog := parseLogLine(first); isLog || strings.HasPrefix(first, "{") {
		return in.ImportLog(site, r, o.params)
	}

	header, err := csv.NewReader(strings.NewReader(first)).Read()
	if err != nil {
		return nil, fmt.Errorf("read header: %w", err)
	}
	switch {
	case exportWidth(header) > 0:
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return nil, err
		}
		n, err := in.store.Restore(site, f, o.replace)
		return restored{n, site}, err
	case len(header) == goatColumns && header[0] == "2Path":
		return in.store.ImportGoatCounter(site, goatCSV(site, f), o.overlap)
	case strings.HasSuffix(header[0], "Path"):
		return nil, fmt.Errorf("this GoatCounter export has version %q, but GoCounter reads only version 2; export it again with a newer GoatCounter",
			strings.TrimSuffix(header[0], "Path"))
	}
	return nil, errors.New("not an export of GoCounter or GoatCounter, and not a log file")
}

type restored struct {
	hits int
	site string
}

func (r restored) String() string { return fmt.Sprintf("Imported %d hits into %s.", r.hits, r.site) }

// unzip reads plain and gzipped files.
func unzip(r io.Reader) (*bufio.Reader, error) {
	br := bufio.NewReaderSize(r, 64<<10)
	if magic, _ := br.Peek(2); string(magic) != "\x1f\x8b" {
		return br, nil
	}
	gz, err := gzip.NewReader(br)
	return bufio.NewReaderSize(gz, 64<<10), err
}

// ration is a reader that gives only so much for one record, so that a broken
// or a malicious file does not have to fit in memory.
type ration struct {
	r    io.Reader
	left int
}

// Of one line of a file. A hit with all its fields has less than 20 KB.
const maxRecord = 1 << 20

var errLongRecord = errors.New("a line is longer than 1 MB")

func (r *ration) Read(p []byte) (int, error) {
	if r.left <= 0 {
		return 0, errLongRecord
	}
	n, err := r.r.Read(p[:min(len(p), r.left)])
	r.left -= n
	return n, err
}

type csvFile struct {
	*csv.Reader
	in *ration
}

func (c csvFile) Read() ([]string, error) {
	c.in.left = maxRecord
	return c.Reader.Read()
}

func openCSV(r io.Reader) (csvFile, error) {
	in, err := unzip(r)
	limited := &ration{r: in}
	return csvFile{csv.NewReader(limited), limited}, err
}

// jsonFile has one value after the other.
type jsonFile struct {
	values *json.Decoder
	in     *ration
}

func openJSON(r io.Reader) jsonFile {
	limited := &ration{r: r}
	return jsonFile{json.NewDecoder(limited), limited}
}

func (j jsonFile) read(v any) error {
	j.in.left = maxRecord
	return j.values.Decode(v)
}
