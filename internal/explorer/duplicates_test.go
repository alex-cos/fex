package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alex-cos/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// duplicatesFixture has, at its root, two equal files of 5 bytes and two empty
// ones, and below it two equal files of 9 bytes and one more copy of each.
func duplicatesFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	write(t, root, map[string]string{
		"b.txt":       "hello",
		"a.txt":       "hello",
		"other.txt":   "HELLO", // same size, other content
		"alone.txt":   "a content of its own",
		"empty1":      "",
		"empty2":      "",
		"sub/c.txt":   "hello",
		"sub/big.log": "big file!",
		"sub/x/y.bin": "big file!",
		"sub/empty3":  "",
	})

	return root
}

// paths returns the files of each group, relative to root.
func paths(root string, groups [][]*files.FileInfo) [][]string {
	out := [][]string{}
	for _, group := range groups {
		names := []string{}
		for _, f := range group {
			names = append(names, relPath(root, f.Path))
		}
		out = append(out, names)
	}

	return out
}

func TestFindDuplicates(t *testing.T) {
	t.Parallel()

	root := duplicatesFixture(t)
	big := []string{"sub/big.log", "sub/x/y.bin"}
	hello := []string{"a.txt", "b.txt", "sub/c.txt"}

	tests := []struct {
		name string
		opts Options
		want [][]string
	}{
		{"one directory", Options{}, [][]string{{"a.txt", "b.txt"}}},
		{"recursive, the biggest first", Options{Recursive: true}, [][]string{big, hello}},
		{"smallest first", Options{Recursive: true, Sort: "size"}, [][]string{hello, big}},
		{
			"by name, descending",
			Options{Recursive: true, Sort: "-name"},
			[][]string{{"sub/x/y.bin", "sub/big.log"}, {"sub/c.txt", "b.txt", "a.txt"}},
		},
		{"head keeps whole groups", Options{Recursive: true, Head: 1}, [][]string{big}},
		{"tail keeps whole groups", Options{Recursive: true, Tail: 1}, [][]string{hello}},
		{"name regex", Options{Recursive: true, Name: `\.txt$`}, [][]string{hello}},
		{"filters", Options{Recursive: true, Filters: []string{"size>5"}}, [][]string{big}},
		{"empty files only", Options{Empty: true}, [][]string{{"empty1", "empty2"}}},
		{
			"empty files only, recursive",
			Options{Empty: true, Recursive: true},
			[][]string{{"empty1", "empty2", "sub/empty3"}},
		},
		{"none", Options{Recursive: true, Name: "alone"}, [][]string{}},
		{"one of a pair is filtered out", Options{Name: "^a"}, [][]string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := tt.opts
			opts.Root = root
			groups, err := FindDuplicates(&opts)
			require.NoError(t, err)
			assert.Equal(t, tt.want, paths(root, groups))
		})
	}
}

func TestFindDuplicates_Errors(t *testing.T) {
	t.Parallel()

	root := duplicatesFixture(t)
	for _, recursive := range []bool{false, true} {
		for _, opts := range []Options{
			{Root: filepath.Join(root, "missing")},
			{Root: filepath.Join(root, "a.txt")},
			{Root: root, Sort: "dirs"},
			{Root: root, Name: "("},
			{Root: root, Filters: []string{"size<"}},
			{Root: root, Head: 1, Tail: 1},
		} {
			opts.Recursive = recursive
			groups, err := FindDuplicates(&opts)
			require.Error(t, err, "%+v", opts)
			assert.Empty(t, groups)
		}
	}
}

func TestGroupByContent_SkipsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a": "same", "b": "same", "dir/f": ""})
	info := func(name string) *files.FileInfo {
		return &files.FileInfo{Name: name, Path: filepath.Join(root, name), Size: 4}
	}

	// gone does not exist, dir is not a regular file.
	groups, err := groupByContent([]*files.FileInfo{info("a"), info("gone"), info("dir"), info("b")})
	require.ErrorIs(t, err, files.ErrIncomplete)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, [][]string{{"a", "b"}}, paths(root, groups))
}

func TestFindDuplicates_IgnoresLinks(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	write(t, root, map[string]string{"a.txt": "content"})
	if err := os.Symlink(filepath.Join(root, "a.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skip("symbolic links cannot be made here:", err)
	}

	for _, recursive := range []bool{false, true} {
		groups, err := FindDuplicates(&Options{Root: root, Recursive: recursive})
		require.NoError(t, err)
		assert.Empty(t, groups)
	}
}

func TestRenderDuplicates(t *testing.T) {
	t.Parallel()

	root := duplicatesFixture(t)
	groups, err := FindDuplicates(&Options{Root: root, Recursive: true})
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, RenderDuplicates(&out, groups, RenderOptions{Root: root, Recursive: true}))

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	require.Len(t, lines, 2+5)
	assert.Equal(t, []string{"group", "name", "category", "size", "created", "modified"}, strings.Fields(lines[0]))

	var got []string
	for _, line := range lines[2:] {
		fields := strings.Fields(line)
		got = append(got, fields[0]+" "+fields[1])
	}
	assert.Equal(t, []string{"1 sub/big.log", "1 sub/x/y.bin", "2 a.txt", "2 b.txt", "2 sub/c.txt"}, got)
}
