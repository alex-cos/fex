//go:build windows

package explorer

import (
	"os"
	"syscall"
	"time"
)

// createdDate returns the creation date of a file or a directory.
func createdDate(info os.FileInfo) time.Time {
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return time.Unix(0, data.CreationTime.Nanoseconds())
	}

	return info.ModTime()
}
