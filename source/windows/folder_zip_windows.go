package main

import (
	"golang.org/x/sys/windows"
	"io/fs"
	"syscall"
)

func archiveReparsePoint(info fs.FileInfo) bool {
	if info == nil {
		return true
	}
	data, ok := info.Sys().(*syscall.Win32FileAttributeData)
	if !ok {
		return true
	}
	// Do not traverse reparse-point directories or force a cloud/offline file
	// to download. RECALL_ON_DATA_ACCESS indicates nonlocal file content.
	return data.FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_OFFLINE|windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS|windows.FILE_ATTRIBUTE_RECALL_ON_OPEN) != 0
}
