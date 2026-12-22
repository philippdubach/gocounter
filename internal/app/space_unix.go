//go:build linux || darwin

package app

import (
	"io/fs"
	"syscall"
)

func freeSpace(dir string) (uint64, error) {
	var disk syscall.Statfs_t
	if err := syscall.Statfs(dir, &disk); err != nil {
		return 0, err
	}
	return disk.Bavail * uint64(disk.Bsize), nil
}

// hideFiles makes the files this program creates from now on unreadable for
// others, except for those whom allowed lets read.
func hideFiles(allowed fs.FileMode) {
	hidden := 0o077
	if allowed&0o040 != 0 {
		hidden &^= 0o050
	}
	if allowed&0o004 != 0 {
		hidden &^= 0o005
	}
	syscall.Umask(syscall.Umask(0o077) | hidden)
}
