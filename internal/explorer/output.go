package explorer

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"time"

	"github.com/alex-cos/files"
)

// Format is how a result is written.
type Format string

// The formats a result can be written in. The zero Format is a table.
const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
	FormatCSV   Format = "csv"
)

// ParseFormat reads the name of a format.
func ParseFormat(name string) (Format, error) {
	switch format := Format(name); format {
	case FormatTable, FormatJSON, FormatCSV:
		return format, nil
	}

	return "", fmt.Errorf("unknown output format %q (available: table, json, csv)", name)
}

// ForPrograms tells whether the format is meant to be read by a program. It is
// then written even when there is nothing: an empty list, or the header alone.
func (f Format) ForPrograms() bool {
	return f == FormatJSON || f == FormatCSV
}

// The records are what is written for programs: names are whole and untouched,
// sizes are in bytes, dates are RFC 3339, and paths are relative to the
// directory, with forward slashes.

type fileRecord struct {
	// Group is the number of the group of a duplicate, 0 in a listing.
	Group    int    `json:"group,omitempty"`
	Name     string `json:"name"`
	Path     string `json:"path"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
	Created  string `json:"created"`
	Modified string `json:"modified"`
}

type entryRecord struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	Type     string `json:"type"`
	Category string `json:"category"`
	Size     int64  `json:"size"`
	Created  string `json:"created"`
	Modified string `json:"modified"`
}

type dirRecord struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Size  int64  `json:"size"`
	Dirs  int64  `json:"dirs"`
	Files int64  `json:"files"`
}

type renameRecord struct {
	From   string `json:"from"`
	To     string `json:"to"`
	Result string `json:"result"`
	Error  string `json:"error"`
}

func (o RenderOptions) fileRecord(f *files.FileInfo) fileRecord {
	return fileRecord{
		Name:     f.Name,
		Path:     relPath(filepath.Clean(o.Root), f.Path),
		Category: Category(f),
		Size:     f.Size,
		Created:  recordDate(f.Created),
		Modified: recordDate(f.Updated),
	}
}

func (o RenderOptions) writeFiles(w io.Writer, list []*files.FileInfo) error {
	records := make([]fileRecord, 0, len(list))
	for _, f := range list {
		records = append(records, o.fileRecord(f))
	}

	return writeRecords(w, o.Format,
		[]string{"name", "path", "category", "size", "created", "modified"}, records,
		func(r fileRecord) []string {
			return []string{r.Name, r.Path, r.Category, strconv.FormatInt(r.Size, 10), r.Created, r.Modified}
		})
}

func (o RenderOptions) writeDuplicates(w io.Writer, groups [][]*files.FileInfo) error {
	records := []fileRecord{}
	for i, group := range groups {
		for _, f := range group {
			record := o.fileRecord(f)
			record.Group = i + 1
			records = append(records, record)
		}
	}

	return writeRecords(w, o.Format,
		[]string{"group", "name", "path", "category", "size", "created", "modified"}, records,
		func(r fileRecord) []string {
			return []string{
				strconv.Itoa(r.Group), r.Name, r.Path, r.Category, strconv.FormatInt(r.Size, 10), r.Created, r.Modified,
			}
		})
}

func (o RenderOptions) writeEntries(w io.Writer, list []*Entry) error {
	records := make([]entryRecord, 0, len(list))
	for _, e := range list {
		records = append(records, entryRecord{
			Name:     e.Name,
			Path:     relPath(filepath.Clean(o.Root), e.Path),
			Type:     e.Type(),
			Category: e.Category,
			Size:     e.Size,
			Created:  recordDate(e.Created),
			Modified: recordDate(e.Modified),
		})
	}

	return writeRecords(w, o.Format,
		[]string{"name", "path", "type", "category", "size", "created", "modified"}, records,
		func(r entryRecord) []string {
			return []string{r.Name, r.Path, r.Type, r.Category, strconv.FormatInt(r.Size, 10), r.Created, r.Modified}
		})
}

func (o RenderOptions) writeDirs(w io.Writer, list []*files.DirInfo) error {
	records := make([]dirRecord, 0, len(list))
	for _, d := range list {
		records = append(records, dirRecord{
			Name:  d.Name,
			Path:  relPath(filepath.Clean(o.Root), d.Path),
			Size:  d.Size,
			Dirs:  d.NbDirs,
			Files: d.Nbfiles,
		})
	}

	return writeRecords(w, o.Format, []string{"name", "path", "size", "dirs", "files"}, records,
		func(r dirRecord) []string {
			return []string{
				r.Name, r.Path,
				strconv.FormatInt(r.Size, 10), strconv.FormatInt(r.Dirs, 10), strconv.FormatInt(r.Files, 10),
			}
		})
}

func (o RenderOptions) writeRenames(w io.Writer, list []Rename) error {
	records := make([]renameRecord, 0, len(list))
	for _, r := range list {
		record := renameRecord{
			From:   relPath(filepath.Clean(o.Root), r.From),
			To:     filepath.Base(r.To),
			Result: r.result(),
		}
		if r.Err != nil {
			record.Error = r.Err.Error()
		}
		records = append(records, record)
	}

	return writeRecords(w, o.Format, []string{"from", "to", "result", "error"}, records,
		func(r renameRecord) []string { return []string{r.From, r.To, r.Result, r.Error} })
}

// writeRecords writes the records as a JSON array, or as CSV with a header.
func writeRecords[T any](w io.Writer, format Format, header []string, records []T, row func(T) []string) error {
	if format == FormatJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)

		return enc.Encode(records)
	}

	out := csv.NewWriter(w)
	if err := out.Write(header); err != nil {
		return err
	}
	for _, record := range records {
		if err := out.Write(row(record)); err != nil {
			return err
		}
	}
	out.Flush()

	return out.Error()
}

// recordDate writes a date in RFC 3339, in the local zone. It is empty when
// there is no date.
func recordDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}

	return t.Local().Format(time.RFC3339)
}
