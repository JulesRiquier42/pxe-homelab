//go:build !linux

package server

// The service only runs on Linux. Other systems just build and test it.
func freeSpace(string) (uint64, bool) { return 0, false }
