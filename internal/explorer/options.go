// Package explorer lists files and directories, filters and sorts them, and
// renders them as tables.
package explorer

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/alex-cos/fex/internal/expr"
	"github.com/alex-cos/files"
)

// Options is what the user asks of a listing.
type Options struct {
	// Root is the directory to list. It defaults to the current directory.
	Root string
	// Recursive also looks into the subdirectories.
	Recursive bool
	// Depth limits how deep Recursive looks: 1 is the content of Root alone,
	// 2 adds the content of its subdirectories, and so on. 0 is no limit.
	Depth int
	// Exclude leaves out the directories whose name matches one of these glob
	// patterns, with all they hold. A pattern with a slash is matched against
	// the path from Root instead.
	Exclude []string
	// Empty keeps only the empty files, or the empty directories.
	Empty bool
	// Head keeps only the first Head items, once sorted. 0 keeps them all.
	Head int
	// Tail keeps only the last Tail items, once sorted. 0 keeps them all.
	Tail int
	// Name is a regular expression the name of an item must match.
	Name string
	// Filters are conditions, see package expr, which all must hold.
	Filters []string
	// Sort is a list of columns, separated by commas, see ParseSort. It
	// defaults to the name. When Recursive is set, the name is the path.
	Sort string
	// Now is the reference of the relative dates. It defaults to time.Now.
	Now time.Time
}

func (o *Options) root() string {
	if o.Root == "" {
		return "."
	}

	return o.Root
}

func (o *Options) now() time.Time {
	if o.Now.IsZero() {
		return time.Now()
	}

	return o.Now
}

func (o *Options) validate() error {
	switch {
	case o.Depth < 0:
		return errors.New("depth must be positive")
	case o.Head < 0 || o.Tail < 0:
		return errors.New("head and tail must be positive")
	case o.Head > 0 && o.Tail > 0:
		return errors.New("head and tail cannot be used together")
	}

	return o.checkExclude()
}

// nameRegex compiles Name. It returns nil when there is none.
func (o *Options) nameRegex() (*regexp.Regexp, error) {
	if o.Name == "" {
		return nil, nil //nolint:nilnil // No regular expression is a valid answer.
	}

	re, err := regexp.Compile(o.Name)
	if err != nil {
		return nil, fmt.Errorf("invalid name filter: %w", err)
	}

	return re, nil
}

// compileFilters compiles the conditions of Filters over the given fields.
func compileFilters[T any](o *Options, fields map[string]expr.Field[T]) ([]func(T) bool, error) {
	preds := make([]func(T) bool, 0, len(o.Filters))

	for _, src := range o.Filters {
		pred, err := expr.Compile(src, fields, o.now())
		if err != nil {
			return nil, err
		}
		preds = append(preds, pred)
	}

	return preds, nil
}

// fileFilter builds the filter of the files from the options.
func (o *Options) fileFilter() (files.FilterFile, error) {
	preds, err := compileFilters(o, fileFields(o.root()))
	if err != nil {
		return nil, err
	}

	all := make([]files.FilterFile, 0, len(preds)+2)
	if o.Empty {
		all = append(all, files.FilterFileBySizeLower(1))
	}

	re, err := o.nameRegex()
	if err != nil {
		return nil, err
	}
	if re != nil {
		all = append(all, files.FilterFileByRegEx(*re))
	}

	for _, pred := range preds {
		all = append(all, files.FilterFile(pred))
	}

	return files.FilterFileAnd(all...), nil
}

// dirFilter builds the filter of the directories from the options.
func (o *Options) dirFilter(dates dirDates) (files.FilterDir, error) {
	preds, err := compileFilters(o, dirFields(o.root(), dates))
	if err != nil {
		return nil, err
	}

	all := make([]files.FilterDir, 0, len(preds)+2)
	if o.Empty {
		all = append(all, func(d *files.DirInfo) bool { return d.NbDirs == 0 && d.Nbfiles == 0 })
	}

	re, err := o.nameRegex()
	if err != nil {
		return nil, err
	}
	if re != nil {
		all = append(all, files.FilterDirByRegEx(*re))
	}

	for _, pred := range preds {
		all = append(all, files.FilterDir(pred))
	}

	return files.FilterDirAnd(all...), nil
}

// limit keeps the first head items, or the last tail ones. 0 keeps them all.
func limit[T any](items []T, head, tail int) []T {
	switch {
	case head > 0 && head < len(items):
		return items[:head]
	case tail > 0 && tail < len(items):
		return items[len(items)-tail:]
	}

	return items
}

// sortSpec returns Sort, which defaults to the name.
func (o *Options) sortSpec() string {
	if o.Sort == "" {
		return "name"
	}

	return o.Sort
}
