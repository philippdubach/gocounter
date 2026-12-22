//go:build !linux && !darwin

package app

import (
	"io/fs"
	"math"
)

func freeSpace(string) (uint64, error) { return math.MaxUint64, nil }

func hideFiles(fs.FileMode) {}
