//go:build linux || darwin

package app

import (
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// Only the user of the program can read a new database. One that others were
// allowed to read stays so, with the files next to it.
func TestDatabaseIsPrivate(t *testing.T) {
	before := syscall.Umask(0o022)
	defer syscall.Umask(before)
	dir := t.TempDir()
	for name, want := range map[string]fs.FileMode{"new": 0o600, "group": 0o640, "all": 0o644} {
		syscall.Umask(0o022)
		path := filepath.Join(dir, name+".duckdb")
		if name != "new" {
			s, err := OpenStore(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(path, want); err != nil {
				t.Fatal(err)
			}
		}
		s, err := openPrivate(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Save("events", Event{TS: time.Now().UTC(), Site: "example.com", Path: "/"}.row()); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{path, path + ".wal"} {
			if info, err := os.Stat(file); err != nil || info.Mode().Perm() != want {
				t.Errorf("%s: %v %v, want %v", filepath.Base(file), info.Mode().Perm(), err, want)
			}
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
	}
}
