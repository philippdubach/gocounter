package app

import (
	"io/fs"

	"golang.org/x/sys/windows"
)

func freeSpace(dir string) (free uint64, err error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	// What this user may still write, which a quota can make less than what is free.
	err = windows.GetDiskFreeSpaceEx(name, &free, nil, nil)
	return free, err
}

// hideFiles does nothing: on Windows, a file has the permissions of its folder.
func hideFiles(fs.FileMode) {}
