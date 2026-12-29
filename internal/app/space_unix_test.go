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

// Closing the database alone leaves its log open, which holds the newest hits.
func TestLogIsAsPrivateAsTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "old.duckdb.wal")
	if err := closeLog(path, 0o600); err != nil {
		t.Error("without a log:", err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range [][3]fs.FileMode{{0o644, 0o600, 0o600}, {0o644, 0o640, 0o640}, {0o600, 0o644, 0o600}} {
		if err := os.Chmod(path, c[0]); err != nil {
			t.Fatal(err)
		}
		if err := closeLog(path, c[1]); err != nil {
			t.Fatal(err)
		}
		if info, err := os.Stat(path); err != nil || info.Mode().Perm() != c[2] {
			t.Errorf("a log of %v beside a database of %v: %v, %v", c[0], c[1], info.Mode().Perm(), err)
		}
	}
}
