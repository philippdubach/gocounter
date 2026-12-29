//go:build !linux && !darwin && !windows

package app

import (
	"errors"
	"io/fs"
)

func freeSpace(string) (uint64, error) { return 0, errors.ErrUnsupported }

func hideFiles(fs.FileMode) {}
