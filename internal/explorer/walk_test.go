package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"path/filepath"
	"testing"

	"github.com/alex-cos/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// deepFixture has one file at each of four levels, and a second branch.
func deepFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	write(t, root, map[string]string{
		"1.txt":       "same",
		"a/2.txt":     "same",
		"a/b/3.txt":   "same",
		"a/b/c/4.txt": "same",
		"z/y.txt":     "same",
	})

	return root
}

func TestDepth_Files(t *testing.T) {
	t.Parallel()

	root := deepFixture(t)
	two := []string{"1.txt", "a/2.txt", "z/y.txt"}

	tests := []struct {
		name string
		opts Options
		want []string
	}{
		{"1 is the directory alone", Options{Recursive: true, Depth: 1}, []string{"1.txt"}},
		{"2 adds the subdirectories", Options{Recursive: true, Depth: 2}, two},
		{"3", Options{Recursive: true, Depth: 3}, []string{"1.txt", "a/2.txt", "a/b/3.txt", "z/y.txt"}},
		{
			"deeper than the tree",
			Options{Recursive: true, Depth: 100},
			[]string{"1.txt", "a/2.txt", "a/b/3.txt", "a/b/c/4.txt", "z/y.txt"},
		},
		{"with a filter", Options{Recursive: true, Depth: 2, Name: "^[0-9]"}, []string{"1.txt", "a/2.txt"}},
		{"without Recursive", Options{Depth: 3}, []string{"1.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			opts := tt.opts
			opts.Root = root
			list, err := ListFiles(&opts)
			require.NoError(t, err)
			assert.Equal(t, tt.want, paths(root, [][]*files.FileInfo{list})[0])
		})
	}
}

func TestDepth_Dirs(t *testing.T) {
	t.Parallel()

	root := deepFixture(t)

	for depth, want := range map[int][]string{
		1: {"a", "z"},
		2: {"a", "a/b", "z"},
		0: {"a", "a/b", "a/b/c", "z"},
	} {
		list, err := ListDirs(&Options{Root: root, Recursive: true, Depth: depth})
		require.NoError(t, err)

		names := []string{}
		for _, d := range list {
			names = append(names, relPath(root, d.Path))
		}
		assert.Equal(t, want, names, "depth %d", depth)

		// The size still covers the whole content.
		assert.EqualValues(t, 12, list[0].Size, "depth %d", depth)
	}
}

func TestDepth_Duplicates(t *testing.T) {
	t.Parallel()

	root := deepFixture(t)

	groups, err := FindDuplicates(&Options{Root: root, Recursive: true, Depth: 2})
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"1.txt", "a/2.txt", "z/y.txt"}}, paths(root, groups))

	groups, err = FindDuplicates(&Options{Root: root, Recursive: true, Depth: 1})
	require.NoError(t, err)
	assert.Empty(t, groups)
}

func TestDepth_Rename(t *testing.T) {
	t.Parallel()

	root := deepFixture(t)

	renames, err := RenameFiles(&Options{Root: root, Recursive: true, Depth: 2}, SequenceNaming(1, 3), false)
	require.NoError(t, err)
	assert.Len(t, renames, 3)
	assert.Equal(t, "same", read(t, filepath.Join(root, "a", "b", "3.txt")), "too deep to be renamed")
}

func TestDepth_Errors(t *testing.T) {
	t.Parallel()

	root := deepFixture(t)

	_, err := ListFiles(&Options{Root: root, Recursive: true, Depth: -1})
	require.ErrorContains(t, err, "depth must be positive")

	for _, path := range []string{filepath.Join(root, "missing"), filepath.Join(root, "1.txt")} {
		list, err := ListFiles(&Options{Root: path, Recursive: true, Depth: 2})
		require.Error(t, err)
		assert.Empty(t, list)
	}
}
