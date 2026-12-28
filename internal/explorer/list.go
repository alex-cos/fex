package explorer

import (
	"cmp"
	"errors"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/alex-cos/fex/internal/expr"
	"github.com/alex-cos/files"
)

// Category returns the category of a file, from its extension.
func Category(f *files.FileInfo) string {
	return files.GetFileDescCat(f.GetExt())
}

// relPath returns path relative to root, with forward slashes whatever the
// system, so that conditions on the path are portable.
func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return filepath.ToSlash(path)
	}

	return filepath.ToSlash(rel)
}

func lower(s string) string { return strings.ToLower(s) }

// fileFields are the fields a condition on a file can use.
func fileFields(root string) map[string]expr.Field[*files.FileInfo] {
	root = filepath.Clean(root)

	name := expr.Field[*files.FileInfo]{
		Kind: expr.KindString, Str: func(f *files.FileInfo) string { return f.Name },
	}
	modified := expr.Field[*files.FileInfo]{
		Kind: expr.KindTime, Time: func(f *files.FileInfo) time.Time { return f.Updated },
	}

	return map[string]expr.Field[*files.FileInfo]{
		"name":     name,
		"path":     {Kind: expr.KindString, Str: func(f *files.FileInfo) string { return relPath(root, f.Path) }},
		"ext":      {Kind: expr.KindString, Str: func(f *files.FileInfo) string { return f.GetExt() }, Norm: trimDot},
		"category": {Kind: expr.KindString, Str: Category, Norm: lower},
		"size":     {Kind: expr.KindSize, Num: func(f *files.FileInfo) int64 { return f.Size }},
		"created":  {Kind: expr.KindTime, Time: func(f *files.FileInfo) time.Time { return f.Created }},
		"modified": modified,
		"updated":  modified,
	}
}

// trimDot normalizes an extension, so that "TXT" and ".txt" are the same.
func trimDot(s string) string { return strings.ToLower(strings.TrimPrefix(s, ".")) }

// dirFields are the fields a condition on a directory can use.
func dirFields(root string, dates dirDates) map[string]expr.Field[*files.DirInfo] {
	root = filepath.Clean(root)

	nbDirs := expr.Field[*files.DirInfo]{Kind: expr.KindInt, Num: func(d *files.DirInfo) int64 { return d.NbDirs }}
	nbFiles := expr.Field[*files.DirInfo]{Kind: expr.KindInt, Num: func(d *files.DirInfo) int64 { return d.Nbfiles }}

	modified := expr.Field[*files.DirInfo]{
		Kind: expr.KindTime, Time: func(d *files.DirInfo) time.Time { return dates[d.Path].modified },
	}

	return map[string]expr.Field[*files.DirInfo]{
		"name":     {Kind: expr.KindString, Str: func(d *files.DirInfo) string { return d.Name }},
		"path":     {Kind: expr.KindString, Str: func(d *files.DirInfo) string { return relPath(root, d.Path) }},
		"size":     {Kind: expr.KindSize, Num: func(d *files.DirInfo) int64 { return d.Size }},
		"dirs":     nbDirs,
		"#dirs":    nbDirs,
		"files":    nbFiles,
		"#files":   nbFiles,
		"created":  {Kind: expr.KindTime, Time: func(d *files.DirInfo) time.Time { return dates[d.Path].created }},
		"modified": modified,
		"updated":  modified,
	}
}

var fileComparers = map[string]func(a, b *files.FileInfo) int{
	"name":     func(a, b *files.FileInfo) int { return compareText(a.Name, b.Name) },
	"category": func(a, b *files.FileInfo) int { return compareText(Category(a), Category(b)) },
	"size":     func(a, b *files.FileInfo) int { return cmp.Compare(a.Size, b.Size) },
	"created":  func(a, b *files.FileInfo) int { return a.Created.Compare(b.Created) },
	"modified": func(a, b *files.FileInfo) int { return a.Updated.Compare(b.Updated) },
}

// dirComparers are the ways to compare directories. The dates are read from
// dates, which is filled once the directories are known.
func dirComparers(dates dirDates) map[string]func(a, b *files.DirInfo) int {
	return map[string]func(a, b *files.DirInfo) int{
		"name":  func(a, b *files.DirInfo) int { return compareText(a.Name, b.Name) },
		"size":  func(a, b *files.DirInfo) int { return cmp.Compare(a.Size, b.Size) },
		"dirs":  func(a, b *files.DirInfo) int { return cmp.Compare(a.NbDirs, b.NbDirs) },
		"files": func(a, b *files.DirInfo) int { return cmp.Compare(a.Nbfiles, b.Nbfiles) },
		"created": func(a, b *files.DirInfo) int {
			return dates[a.Path].created.Compare(dates[b.Path].created)
		},
		"modified": func(a, b *files.DirInfo) int {
			return dates[a.Path].modified.Compare(dates[b.Path].modified)
		},
	}
}

// ListFiles lists the files of the options: the filtered ones, sorted, then
// limited by Head or Tail. What cannot be read is skipped, and an error
// wrapping files.ErrIncomplete comes along with the other files.
func ListFiles(opts *Options) ([]*files.FileInfo, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	keys, err := ParseSort(opts.sortSpec(), FileColumns)
	if err != nil {
		return nil, err
	}

	filter, err := opts.fileFilter()
	if err != nil {
		return nil, err
	}

	found, err := listFiles(opts, filter)
	if err != nil && !errors.Is(err, files.ErrIncomplete) {
		return nil, err
	}

	slices.SortStableFunc(found, fileOrder(opts.Recursive, keys))

	return limit(found, opts.Head, opts.Tail), err
}

// fileOrder compares files by the sort keys.
func fileOrder(recursive bool, keys []SortKey) func(a, b *files.FileInfo) int {
	cmps := fileComparers
	if recursive {
		// The name column then shows the path, so the order follows it.
		cmps = withName(cmps, func(a, b *files.FileInfo) int { return compareText(a.Path, b.Path) })
	}

	return comparer(keys, cmps, func(a, b *files.FileInfo) int {
		return cmp.Or(compareText(a.Name, b.Name), strings.Compare(a.Path, b.Path))
	})
}

// withName returns the comparers with another way to compare names.
func withName[T any](cmps map[string]func(a, b T) int, name func(a, b T) int) map[string]func(a, b T) int {
	out := maps.Clone(cmps)
	out["name"] = name

	return out
}

// ListDirs lists the directories below the root of the options: the filtered
// ones, sorted, then limited by Head or Tail. Only the direct subdirectories
// are listed, unless Recursive is set. The root itself is never listed.
//
// The excluded directories are not listed, nor counted in the size and numbers
// of the others. Empty still means empty on the disk: a directory which holds
// an excluded one is not.
//
// The size of a directory is the one of all the files it holds, at any depth,
// as du reports it, while its numbers of directories and files only count its
// direct content, as ls does.
//
// What cannot be read is skipped, and an error wrapping files.ErrIncomplete
// comes along with the other directories.
func ListDirs(opts *Options) ([]*files.DirInfo, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	keys, err := ParseSort(opts.sortSpec(), DirColumns)
	if err != nil {
		return nil, err
	}

	// The filters and the sort read the dates when they run, once loaded.
	dates := dirDates{}

	filter, err := opts.dirFilter(dates)
	if err != nil {
		return nil, err
	}

	// The filters must see the sizes of the whole content, so the module is
	// asked for every directory, and the filters are applied here.
	all, hiding, err := loadDirs(opts, dates)
	if err != nil && !errors.Is(err, files.ErrIncomplete) {
		return nil, err
	}

	found := make([]*files.DirInfo, 0, len(all))
	for _, dir := range opts.shownDirs(all) {
		if (!opts.Empty || !hiding[dir.Path]) && filter(dir) {
			found = append(found, dir)
		}
	}

	cmps := dirComparers(dates)
	if opts.Recursive {
		cmps = withName(cmps, func(a, b *files.DirInfo) int { return compareText(a.Path, b.Path) })
	}

	sortItems(found, keys, cmps, func(a, b *files.DirInfo) int {
		return cmp.Or(compareText(a.Name, b.Name), strings.Compare(a.Path, b.Path))
	})

	return limit(found, opts.Head, opts.Tail), err
}

// loadDirs reads every directory of the tree of the options, root included,
// with the size of all they hold, and their dates, which are put in dates. The
// paths of those which have an excluded directory come along.
func loadDirs(opts *Options, dates dirDates) ([]*files.DirInfo, map[string]bool, error) {
	all, hiding, err := allDirs(opts, filepath.Clean(opts.root()))
	if err != nil && !errors.Is(err, files.ErrIncomplete) {
		return nil, nil, err
	}

	addSubdirSizes(all)
	dates.load(all)

	return all, hiding, err
}

// shownDirs keeps, among the directories of a tree, the ones a listing can
// show: not the root, and not those which are too deep.
func (o *Options) shownDirs(all []*files.DirInfo) []*files.DirInfo {
	root := filepath.Clean(o.root())
	shown := make([]*files.DirInfo, 0, len(all))

	for _, dir := range all {
		if filepath.Clean(dir.Path) != root && !o.tooDeep(root, dir.Path) {
			shown = append(shown, dir)
		}
	}

	return shown
}

// allDirs returns every directory of the tree of root, root included, without
// the excluded ones, and the paths of those which have an excluded one.
func allDirs(opts *Options, root string) ([]*files.DirInfo, map[string]bool, error) {
	excluded := opts.excluder()
	if excluded == nil {
		all, err := files.ListDirs(root, nil)

		return all, nil, err
	}

	walk := dirWalk{excluded: excluded}
	err := walk.run(root)

	return walk.found, walk.hiding, err
}

// addSubdirSizes turns the size of each directory, which the module counts
// for its own files, into the one of its whole content. A subdirectory path
// is always longer than its parent's, so going from the longest to the
// shortest path adds the subdirectories before their parent is added in turn.
func addSubdirSizes(dirs []*files.DirInfo) {
	byPath := make(map[string]*files.DirInfo, len(dirs))
	for _, dir := range dirs {
		byPath[dir.Path] = dir
	}

	ordered := slices.Clone(dirs)
	slices.SortFunc(ordered, func(a, b *files.DirInfo) int { return cmp.Compare(len(b.Path), len(a.Path)) })

	for _, dir := range ordered {
		if parent, ok := byPath[filepath.Dir(dir.Path)]; ok && parent != dir {
			parent.Size += dir.Size
		}
	}
}
