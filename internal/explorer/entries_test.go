package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func entryNames(root string, list []*Entry) []string {
	names := make([]string, 0, len(list))
	for _, e := range list {
		names = append(names, relPath(root, e.Path))
	}

	return names
}

func TestListEntries_Order(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	// The directories first, then the files, each by name without case.
	list, err := ListEntries(&Options{Root: root})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs", "empty1", "src", "a.txt", "B.txt", "big.bin", "zero.txt"}, entryNames(root, list))

	// With Recursive, by path: a directory is followed by what it holds.
	list, err = ListEntries(&Options{Root: root, Recursive: true, Filters: []string{"path~/^docs/"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"docs", "docs/deep", "docs/deep/notes.txt", "docs/readme.md"}, entryNames(root, list))

	list, err = ListEntries(&Options{Root: root, Sort: "-type,-size", Head: 3})
	require.NoError(t, err)
	assert.Equal(t, []string{"big.bin", "a.txt", "B.txt"}, entryNames(root, list))
}

func TestListEntries_Fields(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	list, err := ListEntries(&Options{Root: root, Filters: []string{"type=dir && size>10"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"src"}, entryNames(root, list))
	assert.True(t, list[0].Dir)
	assert.Equal(t, DirectoryCategory, list[0].Category)
	assert.Equal(t, int64(18), list[0].Size)
	assert.False(t, list[0].Created.IsZero())

	list, err = ListEntries(&Options{Root: root, Filters: []string{"type=FILE && ext=TXT && category=document"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "B.txt", "zero.txt"}, entryNames(root, list))

	_, err = ListEntries(&Options{Root: root, Filters: []string{"type=dir && files>1"}})
	require.ErrorContains(t, err, `unknown field "files"`)
}

func TestListEntries_Empty(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	list, err := ListEntries(&Options{Root: root, Recursive: true, Empty: true})
	require.NoError(t, err)
	assert.Equal(t, []string{"empty1", "src/empty2", "zero.txt"}, entryNames(root, list))

	// A directory which only holds an excluded one is not empty.
	other := t.TempDir()
	write(t, other, map[string]string{"p/inner/f.txt": "x"})
	require.NoError(t, os.MkdirAll(filepath.Join(other, "e"), 0o750))

	list, err = ListEntries(&Options{Root: other, Recursive: true, Empty: true, Exclude: []string{"inner"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"e"}, entryNames(other, list))
}

func TestListEntries_Limits(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	list, err := ListEntries(&Options{Root: root, Recursive: true, Depth: 2, Exclude: []string{"docs", "empty*"}})
	require.NoError(t, err)
	assert.Equal(t, []string{
		"a.txt", "B.txt", "big.bin", "src", "src/main.go", "src/main_test.go", "zero.txt",
	}, entryNames(root, list))

	_, err = ListEntries(&Options{Root: root, Depth: -1})
	require.Error(t, err)
}
