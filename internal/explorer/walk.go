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
// root, or of its tree when Recursive is set, down to Depth and without the
// excluded directories. What cannot be read below the root is skipped, and an error wrapping files.ErrIncomplete
// comes along with the other files.
func listFiles(opts *Options, filter files.FilterFile) ([]*files.FileInfo, error) {
	excluded := opts.excluder()

	switch {
	case !opts.Recursive:
		return files.ListFiles(opts.root(), filter)
	case opts.Depth == 0 && excluded == nil:
		return files.WalkFiles(opts.root(), filter)
	}

	return walkLevels(opts.root(), opts.Depth, excluded, filter)
}

// walkLevels lists the files of the tree of root down to depth, 1 being the
// files of root alone and 0 no limit, without the directories for which
// excluded, if any, is true. The module can only walk a whole tree, which would
// read what is deeper or excluded for nothing, so the directories are listed
// one at a time, level by level. Symbolic links are not followed, as the module
// does not.
func walkLevels(root string, depth int, excluded func(string) bool, filter files.FilterFile,
) ([]*files.FileInfo, error) {
	var (
		found   []*files.FileInfo
		skipped []error
	)

	dirs := []string{filepath.Clean(root)}
	for level := 1; (depth == 0 || level <= depth) && len(dirs) > 0; level++ {
		var below []string
		for _, dir := range dirs {
			list, err := files.ListFiles(dir, filter)
			if err == nil && level != depth {
				below, err = appendSubdirs(below, dir, excluded)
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

// appendSubdirs appends to list the directories which are directly in dir,
// without the excluded ones.
func appendSubdirs(list []string, dir string, excluded func(string) bool) ([]string, error) {
	entries, err := os.ReadDir(dir)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if sub := filepath.Join(dir, entry.Name()); excluded == nil || !excluded(sub) {
			list = append(list, sub)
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
