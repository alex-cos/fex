package explorer

import (
	"fmt"
	"slices"
	"strings"
)

// Columns that can be sorted on, in the order used to resolve abbreviations.
var (
	// FileColumns are the sort columns of the files.
	FileColumns = []string{"name", "category", "size", "created", "modified"}
	// EntryColumns are the sort columns of the files and directories together.
	EntryColumns = []string{"name", "type", "category", "size", "created", "modified"}
	// DirColumns are the sort columns of the directories.
	DirColumns = []string{"name", "size", "dirs", "files", "created", "modified"}
)

// SortKey is one column of a sort and its direction.
type SortKey struct {
	Column string
	Desc   bool
}

// ParseSort reads a sort specification: column names separated by commas,
// among columns. A column can be abbreviated to a prefix, the first column
// that starts with it being taken: "s,n,c" is size, name and category.
// Each column is ascending unless it starts with '-' or ends with ":desc".
// ":asc" is also accepted.
func ParseSort(spec string, columns []string) ([]SortKey, error) {
	var keys []SortKey

	for part := range strings.SplitSeq(spec, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}

		desc := false
		if rest, found := strings.CutPrefix(part, "-"); found {
			part, desc = rest, true
		} else {
			part = strings.TrimPrefix(part, "+")
		}

		if name, dir, found := strings.Cut(part, ":"); found {
			part = name
			switch strings.ToLower(strings.TrimSpace(dir)) {
			case "asc":
				desc = false
			case "desc":
				desc = true
			default:
				return nil, fmt.Errorf("invalid sort direction %q (use asc or desc)", dir)
			}
		}

		column, err := resolveColumn(part, columns)
		if err != nil {
			return nil, err
		}
		keys = append(keys, SortKey{Column: column, Desc: desc})
	}

	if len(keys) == 0 {
		return nil, fmt.Errorf("empty sort (available columns: %s)", strings.Join(columns, ", "))
	}

	return keys, nil
}

func resolveColumn(name string, columns []string) (string, error) {
	name = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(name), "#"))

	if name != "" {
		if slices.Contains(columns, name) {
			return name, nil
		}
		for _, column := range columns {
			if strings.HasPrefix(column, name) {
				return column, nil
			}
		}
	}

	return "", fmt.Errorf("unknown sort column %q (available: %s)", name, strings.Join(columns, ", "))
}

// sortItems sorts items by keys, see comparer.
func sortItems[T any](items []T, keys []SortKey, cmps map[string]func(a, b T) int, tie func(a, b T) int) {
	slices.SortStableFunc(items, comparer(keys, cmps, tie))
}

// comparer compares items by keys. Items equal on every key are ordered by
// tie, so that the result does not depend on the order of the file system.
func comparer[T any](keys []SortKey, cmps map[string]func(a, b T) int, tie func(a, b T) int) func(a, b T) int {
	return func(a, b T) int {
		for _, key := range keys {
			c := cmps[key.Column](a, b)
			if key.Desc {
				c = -c
			}
			if c != 0 {
				return c
			}
		}

		return tie(a, b)
	}
}

// compareText compares two names without case, then with it.
func compareText(a, b string) int {
	if c := strings.Compare(strings.ToLower(a), strings.ToLower(b)); c != 0 {
		return c
	}

	return strings.Compare(a, b)
}
