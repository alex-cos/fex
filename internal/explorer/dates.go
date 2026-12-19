package explorer

import (
	"os"
	"time"

	"github.com/alex-cos/files"
)

// dirDates holds the dates of directories, by path: files.DirInfo has none.
type dirDates map[string]struct{ created, modified time.Time }

// load reads the dates of the directories. A directory that cannot be read
// keeps zero dates.
func (d dirDates) load(dirs []*files.DirInfo) {
	for _, dir := range dirs {
		info, err := os.Lstat(dir.Path)
		if err != nil {
			continue
		}

		d[dir.Path] = struct{ created, modified time.Time }{createdDate(info), info.ModTime()}
	}
}
