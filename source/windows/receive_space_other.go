//go:build !windows

package main

// Windows is the supported receive platform; other hosts run logical tests.
func receiveSpaceOK(dir string, size int64) bool { return size >= 0 }
