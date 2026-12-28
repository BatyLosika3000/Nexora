//go:build !windows

package main

import "io/fs"

func archiveReparsePoint(info fs.FileInfo) bool { return false }
