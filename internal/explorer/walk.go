package explorer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/alex-cos/files"
)

// listFiles lists the files of the options which pass filter: those of the
// root, or of its tree when Recursive is set, down to Depth. What cannot be
// read below the root is skipped, and an error wrapping files.ErrIncomplete
// comes along with the other files.
func listFiles(opts *Options, filter files.FilterFile) ([]*files.FileInfo, error) {
	switch {
	case !opts.Recursive:
		return files.ListFiles(opts.root(), filter)
	case opts.Depth == 0:
		return files.WalkFiles(opts.root(), filter)
	}

	return walkToDepth(opts.root(), opts.Depth, filter)
}

// walkToDepth lists the files of the tree of root down to depth, 1 being the
// files of root alone. The module can only walk a whole tree, which would read
// what is deeper for nothing, so the directories are listed one at a time,
// level by level. Symbolic links are not followed, as the module does not.
func walkToDepth(root string, depth int, filter files.FilterFile) ([]*files.FileInfo, error) {
	var (
		found   []*files.FileInfo
		skipped []error
	)

	dirs := []string{filepath.Clean(root)}
	for level := 1; level <= depth && len(dirs) > 0; level++ {
		var below []string
		for _, dir := range dirs {
			list, err := files.ListFiles(dir, filter)
			if err == nil && level < depth {
				below, err = appendSubdirs(below, dir)
			}
			switch {
			case err != nil && level == 1:
				return nil, err
			case err != nil:
				skipped = append(skipped, err)
			}
			found = append(found, list...)
		}
		dirs = below
	}

	if len(skipped) > 0 {
		return found, fmt.Errorf("%w: %w", files.ErrIncomplete, errors.Join(skipped...))
	}

	return found, nil
}

// appendSubdirs appends to list the directories which are directly in dir.
func appendSubdirs(list []string, dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	for _, entry := range entries {
		if entry.IsDir() {
			list = append(list, filepath.Join(dir, entry.Name()))
		}
	}

	return list, err
}

// tooDeep tells whether path is below the depth of the options.
func (o *Options) tooDeep(root, path string) bool {
	if !o.Recursive {
		return filepath.Dir(path) != root
	}

	return o.Depth > 0 && strings.Count(relPath(root, path), "/") >= o.Depth
}
