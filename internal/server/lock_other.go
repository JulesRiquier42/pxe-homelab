//go:build !linux

package server

import (
	"os"
	"path/filepath"
)

// The service only runs on Linux. Other systems just build and test it.
func lockDataDir(dir string) (*os.File, error) {
	return os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
}
