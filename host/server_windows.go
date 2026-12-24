//go:build windows

package main

import (
	"io/fs"
	"os"
	"syscall"
	"unsafe"
)

func cloudLink(fi fs.FileInfo) bool {
	if fi == nil || fi.Mode()&os.ModeSymlink != 0 {
		return true
	}
	v, ok := fi.Sys().(*syscall.Win32FileAttributeData)
	return !ok || v.FileAttributes&0x400 != 0
}

var cloudDiskFree = syscall.NewLazyDLL("kernel32.dll").NewProc("GetDiskFreeSpaceExW")

func cloudFreeSpace(dir string) int64 {
	path, e := syscall.UTF16PtrFromString(dir)
	if e != nil {
		return -1
	}
	var avail uint64
	r, _, _ := cloudDiskFree.Call(uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&avail)), 0, 0)
	if r == 0 || avail > 1<<63-1 {
		return -1
	}
	return int64(avail)
}
