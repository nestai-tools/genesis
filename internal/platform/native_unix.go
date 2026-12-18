//go:build !windows

package platform

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

const NoFollow = syscall.O_NOFOLLOW
const Busy = syscall.EWOULDBLOCK

func Lock(f *os.File, exclusive, try bool) error {
	mode := syscall.LOCK_SH
	if exclusive {
		mode = syscall.LOCK_EX
	}
	if try {
		mode |= syscall.LOCK_NB
	}
	return syscall.Flock(int(f.Fd()), mode)
}
func DirectoryKey(root string) string {
	if info, err := os.Stat(root); err == nil {
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			return fmt.Sprintf("%d:%d", st.Dev, st.Ino)
		}
	}
	return ""
}
func Detach(cmd *exec.Cmd)        { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func SyncFolder(f *os.File) error { return f.Sync() }
