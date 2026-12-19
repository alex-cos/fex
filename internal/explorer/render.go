package explorer

import (
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/alex-cos/files"
	"github.com/alexeyco/simpletable"
	"github.com/jftuga/ellipsis"
)

// DefaultNameWidth is the width at which a name is shortened by default.
const DefaultNameWidth = 32

// dateFormat is how the dates of the files are written, in the local zone.
const dateFormat = "2006-01-02 15:04:05"

// RenderOptions tells how to write a table.
type RenderOptions struct {
	// Root is the directory that was listed. Names are shown relative to it
	// when Recursive is set.
	Root string
	// Recursive shows the path of an item below Root, and not only its name,
	// as the same name can then be found in several directories.
	Recursive bool
	// NameWidth is the width a name is shortened to, with an ellipsis in the
	// middle. 0 or less shows the names whole.
	NameWidth int
}

// RenderFiles writes the files as a table: name, category, size, created and
// modified.
func RenderFiles(w io.Writer, list []*files.FileInfo, opts RenderOptions) error {
	table := newTable("name", "category", "size", "created", "modified")

	for _, f := range list {
		table.Body.Cells = append(table.Body.Cells, opts.fileCells(f))
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

// fileCells makes the cells of a file, in the order of the columns of
// RenderFiles.
func (o RenderOptions) fileCells(f *files.FileInfo) []*simpletable.Cell {
	name := f.Name
	if o.Recursive {
		name = relPath(filepath.Clean(o.Root), f.Path)
	}

	return []*simpletable.Cell{
		{Text: o.displayName(name)},
		{Text: sanitize(Category(f))},
		{Text: files.FormatSize(f.Size), Align: simpletable.AlignRight},
		{Text: formatDate(f.Created)},
		{Text: formatDate(f.Updated)},
	}
}

// RenderDuplicates writes the groups of duplicates as one table: the number of
// the group, then the columns of RenderFiles.
func RenderDuplicates(w io.Writer, groups [][]*files.FileInfo, opts RenderOptions) error {
	table := newTable("group", "name", "category", "size", "created", "modified")

	for i, group := range groups {
		number := strconv.Itoa(i + 1)
		for _, f := range group {
			cells := append(make([]*simpletable.Cell, 0, len(table.Header.Cells)),
				&simpletable.Cell{Text: number, Align: simpletable.AlignRight})
			table.Body.Cells = append(table.Body.Cells, append(cells, opts.fileCells(f)...))
		}
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

// RenderDirs writes the directories as a table: name, size, #dirs and #files.
func RenderDirs(w io.Writer, list []*files.DirInfo, opts RenderOptions) error {
	table := newTable("name", "size", "#dirs", "#files")

	for _, d := range list {
		name := d.Name
		if opts.Recursive {
			name = relPath(filepath.Clean(opts.Root), d.Path)
		}

		table.Body.Cells = append(table.Body.Cells, []*simpletable.Cell{
			{Text: opts.displayName(name)},
			{Text: files.FormatSize(d.Size), Align: simpletable.AlignRight},
			{Text: strconv.FormatInt(d.NbDirs, 10), Align: simpletable.AlignRight},
			{Text: strconv.FormatInt(d.Nbfiles, 10), Align: simpletable.AlignRight},
		})
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

// RenderRenames writes the renames as a table: from, to and result. It is the
// only trace of the old names, so the new ones are never shortened: only the
// old ones are, as the other tables do.
func RenderRenames(w io.Writer, list []Rename, opts RenderOptions) error {
	table := newTable("from", "to", "result")
	root := filepath.Clean(opts.Root)

	for _, r := range list {
		from := filepath.Base(r.From)
		if opts.Recursive {
			from = relPath(root, r.From)
		}

		result := "planned"
		switch {
		case r.Err != nil:
			result = "failed"
		case r.Done:
			result = "renamed"
		}

		table.Body.Cells = append(table.Body.Cells, []*simpletable.Cell{
			{Text: opts.displayName(from)},
			{Text: sanitize(filepath.Base(r.To))},
			{Text: result},
		})
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

func newTable(columns ...string) *simpletable.Table {
	table := simpletable.New()
	table.SetStyle(simpletable.StyleCompactLite)

	for _, column := range columns {
		table.Header.Cells = append(table.Header.Cells, &simpletable.Cell{Text: column})
	}

	return table
}

// displayName makes a name fit the width, once it is safe to print.
func (o RenderOptions) displayName(name string) string {
	name = sanitize(name)
	if o.NameWidth > 0 {
		name = ellipsis.Shorten(name, o.NameWidth)
	}

	return name
}

// sanitize replaces the control characters, which a file name can hold, with
// '?': they would otherwise break the table or drive the terminal.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return '?'
		}

		return r
	}, s)
}

func formatDate(t time.Time) string {
	if t.IsZero() {
		return "-"
	}

	return t.Local().Format(dateFormat)
}
