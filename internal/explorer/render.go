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
	// NamesOnly writes the names alone, one per line and never shortened, as
	// ls -1 does, instead of a table.
	NamesOnly bool
	// Format writes the result for programs, as JSON or CSV, instead of a
	// table. NameWidth and NamesOnly are then ignored.
	Format Format
}

// RenderFiles writes the files as a table: name, category, size, created and
// modified.
func RenderFiles(w io.Writer, list []*files.FileInfo, opts RenderOptions) error {
	if opts.Format.ForPrograms() {
		return opts.writeFiles(w, list)
	}
	if opts.NamesOnly {
		for _, f := range list {
			if err := opts.writeName(w, f.Name, f.Path); err != nil {
				return err
			}
		}

		return nil
	}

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
	return []*simpletable.Cell{
		{Text: o.displayName(o.listedName(f.Name, f.Path))},
		{Text: sanitize(Category(f))},
		{Text: files.FormatSize(f.Size), Align: simpletable.AlignRight},
		{Text: formatDate(f.Created)},
		{Text: formatDate(f.Updated)},
	}
}

// listedName is the name of an item of a listing: its name, or its path below
// Root when Recursive is set.
func (o RenderOptions) listedName(name, path string) string {
	if o.Recursive {
		return relPath(filepath.Clean(o.Root), path)
	}

	return name
}

// writeName writes the whole name of an item on its own line.
func (o RenderOptions) writeName(w io.Writer, name, path string) error {
	_, err := fmt.Fprintln(w, sanitize(o.listedName(name, path)))

	return err
}

// RenderEntries writes the files and the directories as a table: name,
// category, size, created and modified, like RenderFiles. The category of a
// directory is DirectoryCategory.
func RenderEntries(w io.Writer, list []*Entry, opts RenderOptions) error {
	if opts.Format.ForPrograms() {
		return opts.writeEntries(w, list)
	}
	if opts.NamesOnly {
		for _, e := range list {
			if err := opts.writeName(w, e.Name, e.Path); err != nil {
				return err
			}
		}

		return nil
	}

	table := newTable("name", "category", "size", "created", "modified")

	for _, e := range list {
		table.Body.Cells = append(table.Body.Cells, []*simpletable.Cell{
			{Text: opts.displayName(opts.listedName(e.Name, e.Path))},
			{Text: sanitize(e.Category)},
			{Text: files.FormatSize(e.Size), Align: simpletable.AlignRight},
			{Text: formatDate(e.Created)},
			{Text: formatDate(e.Modified)},
		})
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

// RenderDuplicates writes the groups of duplicates as one table: the number of
// the group, then the columns of RenderFiles. With NamesOnly, an empty line
// separates the groups.
func RenderDuplicates(w io.Writer, groups [][]*files.FileInfo, opts RenderOptions) error {
	if opts.Format.ForPrograms() {
		return opts.writeDuplicates(w, groups)
	}
	if opts.NamesOnly {
		for i, group := range groups {
			if i > 0 {
				if _, err := fmt.Fprintln(w); err != nil {
					return err
				}
			}
			if err := RenderFiles(w, group, opts); err != nil {
				return err
			}
		}

		return nil
	}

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
	if opts.Format.ForPrograms() {
		return opts.writeDirs(w, list)
	}
	if opts.NamesOnly {
		for _, d := range list {
			if err := opts.writeName(w, d.Name, d.Path); err != nil {
				return err
			}
		}

		return nil
	}

	table := newTable("name", "size", "#dirs", "#files")

	for _, d := range list {
		table.Body.Cells = append(table.Body.Cells, []*simpletable.Cell{
			{Text: opts.displayName(opts.listedName(d.Name, d.Path))},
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
	if opts.Format.ForPrograms() {
		return opts.writeRenames(w, list)
	}

	table := newTable("from", "to", "result")
	root := filepath.Clean(opts.Root)

	for _, r := range list {
		from := filepath.Base(r.From)
		if opts.Recursive {
			from = relPath(root, r.From)
		}

		table.Body.Cells = append(table.Body.Cells, []*simpletable.Cell{
			{Text: opts.displayName(from)},
			{Text: sanitize(filepath.Base(r.To))},
			{Text: r.result()},
		})
	}

	_, err := fmt.Fprintln(w, table.String())

	return err
}

// result says what became of a rename.
func (r Rename) result() string {
	switch {
	case r.Err != nil:
		return "failed"
	case r.Done:
		return "renamed"
	}

	return "planned"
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
