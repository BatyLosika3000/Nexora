package main

import "golang.org/x/sys/windows"

func receiveSpaceOK(dir string, size int64) bool {
	p, e := windows.UTF16PtrFromString(dir)
	if e != nil {
		return false
	}
	var free uint64
	return size >= 0 && windows.GetDiskFreeSpaceEx(p, &free, nil, nil) == nil && uint64(size) <= free
}
