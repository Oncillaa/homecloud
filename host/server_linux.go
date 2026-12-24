//go:build linux

package main

import (
	"io/fs"
	"os"
	"syscall"
)

func cloudLink(fi fs.FileInfo) bool { return fi == nil || fi.Mode()&os.ModeSymlink != 0 }
func cloudFreeSpace(dir string) int64 {
	var st syscall.Statfs_t
	if syscall.Statfs(dir, &st) != nil {
		return -1
	}
	return int64(st.Bavail) * int64(st.Bsize)
}
