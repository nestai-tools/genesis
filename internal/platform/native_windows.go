package platform

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

const NoFollow = 0 // os.Root confines opened paths. Check the final entry separately.
const Busy = windows.ERROR_LOCK_VIOLATION

// Lock the same first byte on each handle, including empty lock files.
// Closing the file releases the lock, also after abnormal process exit.
func Lock(f *os.File, exclusive, try bool) error {
	var flags uint32
	if exclusive {
		flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
	}
	if try {
		flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
	}
	return windows.LockFileEx(windows.Handle(f.Fd()), flags, 0, 1, 0, &windows.Overlapped{})
}
func DirectoryKey(root string) string {
	f, err := os.Open(root)
	if err != nil {
		return ""
	}
	defer f.Close()
	var info windows.ByHandleFileInformation
	if windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &info) != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", info.VolumeSerialNumber, uint64(info.FileIndexHigh)<<32|uint64(info.FileIndexLow))
}
func Detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW}
}

// FlushFileBuffers does not accept a directory handle opened for reading.
// Individual data files are flushed before the rename on all platforms.
func SyncFolder(f *os.File) error { return nil }
