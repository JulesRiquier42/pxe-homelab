package server

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// The lock lasts as long as the returned file stays open, and the kernel
// releases it if the process dies.
func lockDataDir(dir string) (*os.File, error) {
	f, e := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		if e == syscall.EWOULDBLOCK {
			return nil, fmt.Errorf("dossier de données déjà utilisé par une autre instance")
		}
		return nil, e
	}
	return f, nil
}
