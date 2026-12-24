//go:build !linux && !windows

package main

import (
	"io/fs"
	"os"
)

func cloudLink(fi fs.FileInfo) bool   { return fi == nil || fi.Mode()&os.ModeSymlink != 0 }
func cloudFreeSpace(dir string) int64 { return -1 }
