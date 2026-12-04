//go:build unix

package grokdesk

import (
	"os"
	"syscall"
)

// lockBanFile takes an exclusive advisory lock next to the shared ban file and returns its release.
func lockBanFile() func() {
	f, err := os.OpenFile(banFilePath()+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return func() {}
	}
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		f.Close()
		return func() {}
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }
}
