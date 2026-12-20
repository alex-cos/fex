package explorer

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alex-cos/files"
)

// exclusion is a pattern of Options.Exclude.
type exclusion struct {
	// pattern is a glob, as path.Match reads it.
	pattern string
	// fromRoot tells that the pattern is matched against the path of a
	// directory from the root, rather than against its name.
	fromRoot bool
}

// parseExclusion reads a pattern of Options.Exclude. One with a slash, such as
// ./build or src/gen, is a path from the root, any other one a name. A final
// slash is ignored.
func parseExclusion(src string) (exclusion, error) {
	trimmed := strings.TrimRight(filepath.ToSlash(src), "/")
	out := exclusion{
		pattern:  strings.TrimPrefix(path.Clean(trimmed), "/"),
		fromRoot: strings.Contains(trimmed, "/"),
	}

	_, err := path.Match(out.pattern, "")
	switch {
	case filepath.IsAbs(src):
		return exclusion{}, fmt.Errorf("invalid exclusion %q: a path is relative to the listed directory", src)
	case err != nil, out.pattern == ".":
		return exclusion{}, fmt.Errorf("invalid exclusion %q", src)
	}

	return out, nil
}

// checkExclude tells whether all the patterns of Exclude can be read.
func (o *Options) checkExclude() error {
	for _, src := range o.Exclude {
		if _, err := parseExclusion(src); err != nil {
			return err
		}
	}

	return nil
}

// excluder returns what tells whether a directory below the root is left out by
// Exclude, or nil when there is nothing to leave out. The patterns must have
// been checked by validate.
func (o *Options) excluder() func(dir string) bool {
	if len(o.Exclude) == 0 {
		return nil
	}

	list := make([]exclusion, 0, len(o.Exclude))
	for _, src := range o.Exclude {
		if e, err := parseExclusion(src); err == nil {
			list = append(list, e)
		}
	}
	root := filepath.Clean(o.root())

	return func(dir string) bool {
		rel, name := relPath(root, dir), filepath.Base(dir)

		return slices.ContainsFunc(list, func(e exclusion) bool {
			subject := name
			if e.fromRoot {
				subject = rel
			}
			matched, err := path.Match(e.pattern, subject)

			return err == nil && matched
		})
	}
}

// dirWalk lists the directories of a tree as files.ListDirs does, except that
// the excluded ones are not read, and do not count in the numbers and sizes of
// the others. The module cannot leave a directory out.
type dirWalk struct {
	excluded func(dir string) bool
	found    []*files.DirInfo
	// hiding holds the paths of the directories which have an excluded one.
	hiding  map[string]bool
	skipped []error
}

// run walks the tree of root, root included. As with the module, what cannot be
// read below root is skipped, and an error wrapping files.ErrIncomplete comes
// along with the other directories.
func (w *dirWalk) run(root string) error {
	entries, err := os.ReadDir(root)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("%w: %s", files.ErrDirNotFound, root)
	case err != nil:
		return err
	}

	w.hiding = map[string]bool{}
	w.walk(root, entries)

	if len(w.skipped) > 0 {
		return fmt.Errorf("%w: %w", files.ErrIncomplete, errors.Join(w.skipped...))
	}

	return nil
}

func (w *dirWalk) walk(dir string, entries []os.DirEntry) {
	info := &files.DirInfo{Path: dir, Name: filepath.Base(dir)}

	for _, entry := range entries {
		if !entry.IsDir() {
			info.Nbfiles++
			if file, err := entry.Info(); err == nil {
				info.Size += file.Size()
			}

			continue
		}

		sub := filepath.Join(dir, entry.Name())
		if w.excluded(sub) {
			w.hiding[dir] = true

			continue
		}
		info.NbDirs++

		below, err := os.ReadDir(sub)
		if err != nil {
			w.skipped = append(w.skipped, err)

			continue
		}
		w.walk(sub, below)
	}

	w.found = append(w.found, info)
}
