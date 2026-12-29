package app

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
)

// Anyone can send hits, so something must end before the disk does: a full one
// stops whatever else runs there too.

// keepFree is how much of the disk new hits leave alone. Room inside the file of
// the database, where hits were deleted, counts as free too. But DuckDB writes to
// a log beside the file first, so some of it has to be free on the disk itself.
const (
	keepFree  = 200 << 20
	leastFree = 50 << 20
)

// An import looks at the room left before its first hit, and whenever it has
// added this many hits or bytes.
var checkRoom, checkRoomBytes = 100_000, 50 << 20

// How long an answer about the room left holds, and for how many bytes of new
// hits: many hits at once can fill what keepFree leaves within roomTime.
const (
	roomTime  = 10 * time.Second
	roomBytes = 20 << 20
)

var errFull = errors.New("no room for more hits")

// space knows whether there is room for more hits.
type space struct {
	path string
	most int64                            // Bytes the database may hold, from -max-gb; 0 sets no limit.
	free func(dir string) (uint64, error) // Bytes left on the disk.

	mu    sync.Mutex
	state spaceState // As of asked.
	asked time.Time
	added int       // Bytes of new hits since asked.
	told  time.Time // When the log last said that it is full; zero once there is room again.
}

type spaceState string

const (
	spaceRoom    spaceState = "room"
	spaceFull    spaceState = "full"
	spaceUnknown spaceState = "unknown" // Asking failed. Counting goes on.
)

// checkGuard refuses to count where nothing would end before the disk does.
func (s *Store) checkGuard() error {
	if _, err := s.space.free(filepath.Dir(s.space.path)); errors.Is(err, errors.ErrUnsupported) && s.space.most <= 0 {
		return errors.New("on this system GoCounter cannot see how full the disk is, so serve needs -max-gb")
	}
	return nil
}

// refusal is what new hits are told.
func (st spaceState) refusal() error {
	if st == spaceFull {
		return errFull
	}
	return nil
}

// room returns errFull if new hits must be refused.
func (s *Store) room() error {
	p := &s.space
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.asked.IsZero() && time.Since(p.asked) < roomTime && p.added < roomBytes {
		return p.state.refusal()
	}
	return s.askRoom()
}

// took counts rows that were written.
func (s *Store) took(rows [][]driver.Value) {
	n := 0
	for _, row := range rows {
		n += rowSize(row)
	}
	s.space.mu.Lock()
	s.space.added += n
	s.space.mu.Unlock()
}

// roomNow is room without an earlier answer: an import can fill a disk within
// roomTime.
func (s *Store) roomNow() error {
	s.space.mu.Lock()
	defer s.space.mu.Unlock()
	return s.askRoom()
}

// importRoom is asked before each row of an import.
type importRoom struct {
	s           *Store
	hits, bytes int // Since the last look.
	looked      bool
}

func (i *importRoom) of(row []driver.Value) error {
	if i.looked && i.hits < checkRoom && i.bytes < checkRoomBytes {
		i.hits++
		i.bytes += rowSize(row)
		return nil
	}
	i.looked, i.hits, i.bytes = true, 1, rowSize(row)
	return i.s.roomNow()
}

// askRoom looks at the disk and the database. The caller holds space.mu.
func (s *Store) askRoom() error {
	p, now := &s.space, time.Now()
	p.asked, p.added = now, 0
	why, err := s.fullBecause()
	switch {
	case err != nil:
		p.state = spaceUnknown
		slog.Warn("could not tell how much room is left", "err", err)
	case why != "":
		p.state = spaceFull
		if now.Sub(p.told) > time.Hour {
			p.told = now
			slog.Error("new hits are not counted", "because", why)
		}
	default:
		p.state = spaceRoom
		if !p.told.IsZero() {
			p.told = time.Time{}
			slog.Info("there is room again: new hits are counted")
		}
	}
	return p.state.refusal()
}

// fullBecause is empty as long as there is room.
func (s *Store) fullBecause() (string, error) {
	u, err := s.roomLeft()
	if err != nil {
		return "", err
	}
	why := s.space.fullOf(u)
	if why == "" || u.log == 0 || u.disk < leastFree {
		return why, nil
	}
	// DuckDB gives the room of deleted hits back only with a checkpoint, which it
	// makes once its log has grown. While hits are refused, that takes forever.
	if _, err := s.db.Exec(`checkpoint`); err != nil {
		slog.Debug("no checkpoint now", "err", err) // Something is being written. Next time.
		return why, nil
	}
	if u, err = s.roomLeft(); err != nil {
		return "", err
	}
	return s.space.fullOf(u), nil
}

// roomUse is in bytes.
type roomUse struct {
	disk   int64 // Free on the disk.
	inside int64 // Free in the file of the database, which does not shrink.
	used   int64 // By what is in that file.
	log    int64 // The size of the log beside it.
}

func (s *Store) roomLeft() (u roomUse, err error) {
	disk, err := s.space.free(filepath.Dir(s.space.path))
	if errors.Is(err, errors.ErrUnsupported) && s.space.most > 0 {
		disk = math.MaxUint64 // -max-gb guards it; see checkGuard.
	} else if err != nil {
		return u, err
	}
	u.disk = int64(min(disk, math.MaxInt64/2))
	if u.disk >= keepFree && s.space.most <= 0 {
		return u, nil // The rest does not matter.
	}
	if err := s.db.QueryRow(`select used_blocks * block_size, free_blocks * block_size from pragma_database_size()`).Scan(&u.used, &u.inside); err != nil {
		return u, err
	}
	log, err := os.Stat(s.space.path + ".wal")
	switch {
	case err == nil:
		u.log = log.Size()
	case !errors.Is(err, fs.ErrNotExist):
		return u, err
	}
	return u, nil
}

func (p *space) fullOf(u roomUse) string {
	switch {
	case u.disk < leastFree || u.disk+u.inside < keepFree:
		return fmt.Sprintf("the disk has only %d MB left, and %d MB must stay free", u.disk>>20, keepFree>>20)
	case p.most > 0 && u.used+u.log >= p.most:
		return fmt.Sprintf("the database holds %d MB, and -max-gb allows %d MB", (u.used+u.log)>>20, p.most>>20)
	}
	return ""
}

// bytesOf reads the value of -max-gb.
func bytesOf(gigabytes float64) (int64, error) {
	if !(gigabytes >= 0 && gigabytes < math.MaxInt64>>30) {
		return 0, errors.New("-max-gb must be a number of gigabytes, or 0 for no limit")
	}
	return int64(gigabytes * (1 << 30)), nil
}

// closeLog lets nobody read the log of the database who may not read the database.
// Someone may have closed that alone, and the log holds the newest hits and secrets.
func closeLog(path string, allowed fs.FileMode) error {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) || err == nil && info.Mode().Perm()&^allowed == 0 {
		return nil
	}
	if err != nil {
		return err
	}
	return os.Chmod(path, info.Mode().Perm()&allowed)
}

// openPrivate opens the database so that only the user of this program can read
// a new one. The files DuckDB puts next to an older one are as open as that is.
func openPrivate(path string) (*Store, error) {
	allowed := fs.FileMode(0)
	if info, err := os.Stat(path); err == nil {
		allowed = info.Mode().Perm()
		if err := closeLog(path+".wal", allowed); err != nil {
			return nil, err
		}
		if allowed&0o044 != 0 && runtime.GOOS != "windows" {
			slog.Warn("other users of this machine can read the database; to keep them out, stop the server and run chmod 600 on it", "db", path)
		}
	}
	hideFiles(allowed)
	return OpenStore(path)
}
