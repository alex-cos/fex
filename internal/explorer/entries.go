package explorer

import (
	"cmp"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/alex-cos/fex/internal/expr"
	"github.com/alex-cos/files"
)

// DirectoryCategory is the category of a directory, among those of the files.
const DirectoryCategory = "Directory"

// Entry is a file or a directory, as ListEntries lists them.
type Entry struct {
	// Path is the path of the entry, Name its last element.
	Path string
	Name string
	// Dir is true for a directory.
	Dir bool
	// Ext is the extension of a file, with its dot. A directory has none.
	Ext string
	// Category is the one of a file, DirectoryCategory for a directory.
	Category string
	// Size is the one of a file. For a directory, it covers all it holds.
	Size     int64
	Created  time.Time
	Modified time.Time

	// empty is true for an empty file, and for a directory which holds nothing.
	empty bool
}

// Type is "dir" for a directory, "file" for a file.
func (e *Entry) Type() string {
	if e.Dir {
		return "dir"
	}

	return "file"
}

func fileEntry(f *files.FileInfo) *Entry {
	return &Entry{
		Path: f.Path, Name: f.Name, Ext: f.GetExt(), Category: Category(f),
		Size: f.Size, Created: f.Created, Modified: f.Updated, empty: f.Size == 0,
	}
}

func dirEntry(d *files.DirInfo, dates dirDates, hiding map[string]bool) *Entry {
	return &Entry{
		Path: d.Path, Name: d.Name, Dir: true, Category: DirectoryCategory,
		Size: d.Size, Created: dates[d.Path].created, Modified: dates[d.Path].modified,
		empty: d.NbDirs == 0 && d.Nbfiles == 0 && !hiding[d.Path],
	}
}

// DefaultEntrySort is how entries are sorted by default: the directories, then
// the files. With Recursive, they are sorted by path instead, so that a
// directory comes just before what it holds.
const DefaultEntrySort = "type,name"

// entryFields are the fields a condition on an entry can use.
func entryFields(root string) map[string]expr.Field[*Entry] {
	modified := expr.Field[*Entry]{Kind: expr.KindTime, Time: func(e *Entry) time.Time { return e.Modified }}

	return map[string]expr.Field[*Entry]{
		"name":     {Kind: expr.KindString, Str: func(e *Entry) string { return e.Name }},
		"path":     {Kind: expr.KindString, Str: func(e *Entry) string { return relPath(root, e.Path) }},
		"ext":      {Kind: expr.KindString, Str: func(e *Entry) string { return e.Ext }, Norm: trimDot},
		"category": {Kind: expr.KindString, Str: func(e *Entry) string { return e.Category }, Norm: lower},
		"type":     {Kind: expr.KindString, Str: (*Entry).Type, Norm: normType},
		"size":     {Kind: expr.KindSize, Num: func(e *Entry) int64 { return e.Size }},
		"created":  {Kind: expr.KindTime, Time: func(e *Entry) time.Time { return e.Created }},
		"modified": modified,
		"updated":  modified,
	}
}

// normType makes "dir" and "directory" the same type.
func normType(s string) string {
	if s = lower(s); s == "directory" {
		return "dir"
	}

	return s
}

// entryFilter builds the filter of the entries from the options.
func (o *Options) entryFilter() (func(*Entry) bool, error) {
	preds, err := compileFilters(o, entryFields(o.root()))
	if err != nil {
		return nil, err
	}

	re, err := o.nameRegex()
	if err != nil {
		return nil, err
	}

	return func(e *Entry) bool {
		if (o.Empty && !e.empty) || (re != nil && !re.MatchString(e.Name)) {
			return false
		}

		return slices.IndexFunc(preds, func(pred func(*Entry) bool) bool { return !pred(e) }) < 0
	}, nil
}

// entryComparers are the ways to compare entries.
func entryComparers(recursive bool) map[string]func(a, b *Entry) int {
	name := func(a, b *Entry) int { return compareText(a.Name, b.Name) }
	if recursive {
		// The name column then shows the path, so the order follows it.
		name = func(a, b *Entry) int { return compareText(a.Path, b.Path) }
	}

	return map[string]func(a, b *Entry) int{
		"name":     name,
		"type":     func(a, b *Entry) int { return strings.Compare(a.Type(), b.Type()) },
		"category": func(a, b *Entry) int { return compareText(a.Category, b.Category) },
		"size":     func(a, b *Entry) int { return cmp.Compare(a.Size, b.Size) },
		"created":  func(a, b *Entry) int { return a.Created.Compare(b.Created) },
		"modified": func(a, b *Entry) int { return a.Modified.Compare(b.Modified) },
	}
}

// ListEntries lists the files and the directories below the root of the
// options: the filtered ones, sorted, then limited by Head or Tail. As with
// ListFiles and ListDirs, only what is directly in the root is listed, unless
// Recursive is set, and the root itself is never listed.
//
// The size of a directory covers all it holds, see ListDirs, so the whole tree
// is read. Sort defaults to DefaultEntrySort, or to the name with Recursive.
//
// What cannot be read is skipped, and an error wrapping files.ErrIncomplete
// comes along with the other entries.
func ListEntries(opts *Options) ([]*Entry, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	spec := opts.Sort
	switch {
	case spec != "":
	case opts.Recursive:
		spec = "name"
	default:
		spec = DefaultEntrySort
	}

	keys, err := ParseSort(spec, EntryColumns)
	if err != nil {
		return nil, err
	}

	filter, err := opts.entryFilter()
	if err != nil {
		return nil, err
	}

	fileList, fileErr := listFiles(opts, nil)
	if fileErr != nil && !errors.Is(fileErr, files.ErrIncomplete) {
		return nil, fileErr
	}

	dates := dirDates{}

	all, hiding, dirErr := loadDirs(opts, dates)
	if dirErr != nil && !errors.Is(dirErr, files.ErrIncomplete) {
		return nil, dirErr
	}

	dirs := opts.shownDirs(all)
	found := make([]*Entry, 0, len(fileList)+len(dirs))

	for _, f := range fileList {
		if entry := fileEntry(f); filter(entry) {
			found = append(found, entry)
		}
	}
	for _, d := range dirs {
		if entry := dirEntry(d, dates, hiding); filter(entry) {
			found = append(found, entry)
		}
	}

	sortItems(found, keys, entryComparers(opts.Recursive), func(a, b *Entry) int {
		return cmp.Or(compareText(a.Name, b.Name), strings.Compare(a.Path, b.Path))
	})

	// Every directory of the tree is read to give the sizes, so what could not
	// be read is known by the directories alone, apart from a single file.
	err = dirErr
	if err == nil {
		err = fileErr
	}

	return limit(found, opts.Head, opts.Tail), err
}
