package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"testing"

	"github.com/alex-cos/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// excludeFixture has a directory named dep at two levels.
func excludeFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	write(t, root, map[string]string{
		"1.txt":           "same",
		"dep/2.txt":       "same",
		"dep/in/3.txt":    "same",
		"src/4.txt":       "same",
		"src/dep/5.txt":   "same",
		"only/dep/6.txt":  "same",
		"build-x/7.txt":   "same",
		"src/build/8.txt": "same",
	})

	return root
}

func TestExclude_Files(t *testing.T) {
	t.Parallel()

	root := excludeFixture(t)

	tests := []struct {
		name string
		opts Options
		want []string
	}{
		{
			"a name, at any level",
			Options{Recursive: true, Exclude: []string{"dep"}},
			[]string{"1.txt", "build-x/7.txt", "src/4.txt", "src/build/8.txt"},
		},
		{
			"globs, several, with a final slash",
			Options{Recursive: true, Exclude: []string{"de?/", "build*"}},
			[]string{"1.txt", "src/4.txt"},
		},
		{
			"a path from the root",
			Options{Recursive: true, Exclude: []string{"./dep", "src/*", "build-x", "only"}},
			[]string{"1.txt", "src/4.txt"},
		},
		{
			"with a depth",
			Options{Recursive: true, Depth: 2, Exclude: []string{"dep"}},
			[]string{"1.txt", "build-x/7.txt", "src/4.txt"},
		},
		{"the files are not excluded", Options{Exclude: []string{"*"}}, []string{"1.txt"}},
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

func TestExclude_Dirs(t *testing.T) {
	t.Parallel()

	root := excludeFixture(t)

	list, err := ListDirs(&Options{Root: root, Recursive: true, Exclude: []string{"dep", "build*"}})
	require.NoError(t, err)

	got := map[string][3]int64{}
	for _, d := range list {
		got[relPath(root, d.Path)] = [3]int64{d.Size, d.NbDirs, d.Nbfiles}
	}
	// Size, directories and files ignore what is excluded.
	assert.Equal(t, map[string][3]int64{"only": {0, 0, 0}, "src": {4, 0, 1}}, got)

	// "only" holds an excluded directory, so it is not empty.
	empty, err := ListDirs(&Options{Root: root, Recursive: true, Empty: true, Exclude: []string{"dep"}})
	require.NoError(t, err)
	assert.Empty(t, empty)
}

// An exclusion which matches nothing must give what the module gives.
func TestExclude_NothingMatches(t *testing.T) {
	t.Parallel()

	root := excludeFixture(t)

	want, err := ListDirs(&Options{Root: root, Recursive: true})
	require.NoError(t, err)
	got, err := ListDirs(&Options{Root: root, Recursive: true, Exclude: []string{"nothing"}})
	require.NoError(t, err)
	assert.Equal(t, want, got)
}

func TestExclude_Duplicates(t *testing.T) {
	t.Parallel()

	root := excludeFixture(t)

	groups, err := FindDuplicates(&Options{Root: root, Recursive: true, Exclude: []string{"dep"}, Sort: "name"})
	require.NoError(t, err)
	assert.Equal(t, [][]string{{"1.txt", "build-x/7.txt", "src/4.txt", "src/build/8.txt"}}, paths(root, groups))
}

func TestExclude_Errors(t *testing.T) {
	t.Parallel()

	root := excludeFixture(t)

	for _, pattern := range []string{"", ".", "/", "[", root} {
		_, err := ListFiles(&Options{Root: root, Exclude: []string{pattern}})
		require.ErrorContains(t, err, "invalid exclusion", "%q", pattern)
	}

	_, err := ListDirs(&Options{Root: root + "/missing", Exclude: []string{"dep"}})
	require.ErrorIs(t, err, files.ErrDirNotFound)
}
