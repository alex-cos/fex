//go:build !windows

package explorer

import (
	"os"
	"time"
)

// createdDate returns the creation date of a file or a directory. Most
// systems do not tell it through os.FileInfo, as for the files, the date of
// the last modification stands for it.
func createdDate(info os.FileInfo) time.Time {
	return info.ModTime()
}
