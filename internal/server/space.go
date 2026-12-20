package server

import "fmt"

// Leave room for the boot files, the jobs and the rest of the system.
const spaceReserve = 256 << 20

// requireSpace refuses a transfer that would fill the disk. An unknown size
// (zero or negative) or an unknown free space never blocks the transfer.
func requireSpace(dir string, size int64) error {
	free, ok := freeSpace(dir)
	if ok && size > 0 && (free < spaceReserve || uint64(size) > free-spaceReserve) {
		return fmt.Errorf("espace disque insuffisant")
	}
	return nil
}
