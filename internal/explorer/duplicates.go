package explorer

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/alex-cos/files"
)

// DefaultDuplicateSort is how duplicates are sorted by default: the biggest
// files first, as they take the most space.
const DefaultDuplicateSort = "-size,name"

// FindDuplicates returns the groups of at least two files which have the same
// content, among the files selected by the options. Without Recursive, only
// the files of the root are compared.
//
// Empty files are all identical, so they are left out, unless Empty is set,
// which compares them only. Symbolic links and special files are ignored.
//
// The files of each group are sorted as told by Sort, DefaultDuplicateSort by
// default, and the groups are ordered by their first file. Head and Tail keep
// whole groups.
//
// What cannot be read is skipped, and an error wrapping files.ErrIncomplete
// comes along with the other groups.
func FindDuplicates(opts *Options) ([][]*files.FileInfo, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	spec := opts.Sort
	if spec == "" {
		spec = DefaultDuplicateSort
	}
	keys, err := ParseSort(spec, FileColumns)
	if err != nil {
		return nil, err
	}

	filter, err := opts.fileFilter()
	if err != nil {
		return nil, err
	}
	if !opts.Empty {
		filter = files.FilterFileAnd(filter, files.FilterFileBySizeGreater(0))
	}

	groups, err := findDuplicates(opts, filter)
	if err != nil && !errors.Is(err, files.ErrIncomplete) {
		return nil, err
	}

	order := fileOrder(opts.Recursive, keys)
	for _, group := range groups {
		slices.SortStableFunc(group, order)
	}
	slices.SortStableFunc(groups, func(a, b []*files.FileInfo) int { return order(a[0], b[0]) })

	return limit(groups, opts.Head, opts.Tail), err
}

// findDuplicates asks the module for the duplicates of a whole tree. The
// module has nothing for a single directory, or for a tree down to a depth or
// with exclusions, which would be wasteful to get from the whole tree: their
// files are listed and compared here.
func findDuplicates(opts *Options, filter files.FilterFile) ([][]*files.FileInfo, error) {
	if opts.Recursive && opts.Depth == 0 && len(opts.Exclude) == 0 {
		return files.FindDuplicates(opts.root(), filter)
	}

	list, listErr := listFiles(opts, filter)
	if listErr != nil && !errors.Is(listErr, files.ErrIncomplete) {
		return nil, listErr
	}

	groups, err := groupByContent(list)

	return groups, errors.Join(listErr, err)
}

// groupByContent groups the files which have the same content, as
// files.FindDuplicates does: by size, then by SHA-256 hash, so that only the
// files sharing their size are read. The groups are in no particular order.
func groupByContent(list []*files.FileInfo) ([][]*files.FileInfo, error) {
	bySize := map[int64][]*files.FileInfo{}
	for _, f := range list {
		bySize[f.Size] = append(bySize[f.Size], f)
	}

	var (
		groups  [][]*files.FileInfo
		skipped []error
	)
	for _, sameSize := range bySize {
		if len(sameSize) < 2 {
			continue
		}

		byHash := map[string][]*files.FileInfo{}
		for _, f := range sameSize {
			hash, regular, err := contentHash(f.Path)
			switch {
			case err != nil:
				skipped = append(skipped, err)
			case regular:
				byHash[hash] = append(byHash[hash], f)
			}
		}

		for _, group := range byHash {
			if len(group) > 1 {
				groups = append(groups, group)
			}
		}
	}

	if len(skipped) > 0 {
		return groups, fmt.Errorf("%w: %w", files.ErrIncomplete, errors.Join(skipped...))
	}

	return groups, nil
}

// contentHash returns the hash of a regular file. The boolean is false for a link
// or a special file, which is not read: reading a link would read its target,
// and reading a pipe may block.
func contentHash(path string) (string, bool, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", false, err
	}
	if !info.Mode().IsRegular() {
		return "", false, nil
	}

	hash, err := files.FileHash(path, files.SHA256)

	return hash, true, err
}
