package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alex-cos/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixture builds this tree, with the sizes in bytes:
//
//	a.txt            5
//	B.txt            3
//	big.bin          3000
//	zero.txt         0
//	docs/readme.md   1
//	docs/deep/notes.txt 4
//	empty1/
//	src/main.go      9
//	src/main_test.go 9
//	src/empty2/
func fixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	content := map[string]int{
		"a.txt":               5,
		"B.txt":               3,
		"big.bin":             3000,
		"zero.txt":            0,
		"docs/readme.md":      1,
		"docs/deep/notes.txt": 4,
		"src/main.go":         9,
		"src/main_test.go":    9,
	}
	for name, size := range content {
		path := filepath.Join(root, filepath.FromSlash(name))
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
		require.NoError(t, os.WriteFile(path, bytes.Repeat([]byte("x"), size), 0o600))
	}
	require.NoError(t, os.MkdirAll(filepath.Join(root, "empty1"), 0o750))
	require.NoError(t, os.MkdirAll(filepath.Join(root, "src", "empty2"), 0o750))

	return root
}

func fileNames(list []*files.FileInfo, root string) []string {
	names := make([]string, 0, len(list))
	for _, f := range list {
		names = append(names, relPath(root, f.Path))
	}

	return names
}

func dirNames(list []*files.DirInfo, root string) []string {
	names := make([]string, 0, len(list))
	for _, d := range list {
		names = append(names, relPath(root, d.Path))
	}

	return names
}

func TestListFiles(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name string
		opts Options
		want []string
	}{
		{
			name: "default sorts by name without case, and is not recursive",
			opts: Options{},
			want: []string{"a.txt", "B.txt", "big.bin", "zero.txt"},
		},
		{
			name: "recursive sorts by path",
			opts: Options{Recursive: true},
			want: []string{
				"a.txt", "B.txt", "big.bin", "docs/deep/notes.txt", "docs/readme.md",
				"src/main.go", "src/main_test.go", "zero.txt",
			},
		},
		{
			name: "size then name",
			opts: Options{Recursive: true, Sort: "size,name", Head: 4},
			want: []string{"zero.txt", "docs/readme.md", "B.txt", "docs/deep/notes.txt"},
		},
		{
			name: "descending size with the abbreviations",
			opts: Options{Recursive: true, Sort: "-s,n", Head: 3},
			want: []string{"big.bin", "src/main.go", "src/main_test.go"},
		},
		{
			name: "category then name, c being category",
			opts: Options{Recursive: true, Sort: "c,n", Head: 3},
			want: []string{"src/main.go", "src/main_test.go", "a.txt"},
		},
		{
			name: "tail keeps the last ones in order",
			opts: Options{Recursive: true, Sort: "size", Tail: 2},
			want: []string{"src/main_test.go", "big.bin"},
		},
		{
			name: "head bigger than the list keeps everything",
			opts: Options{Sort: "name", Head: 100},
			want: []string{"a.txt", "B.txt", "big.bin", "zero.txt"},
		},
		{
			name: "empty files",
			opts: Options{Recursive: true, Empty: true},
			want: []string{"zero.txt"},
		},
		{
			name: "name regex",
			opts: Options{Recursive: true, Name: `_test\.go$`},
			want: []string{"src/main_test.go"},
		},
		{
			name: "name regex only looks at the name, not the directories",
			opts: Options{Recursive: true, Name: `^src`},
			want: nil,
		},
		{
			name: "condition on the name",
			opts: Options{Recursive: true, Filters: []string{"name~/.*test.*/"}},
			want: []string{"src/main_test.go"},
		},
		{
			name: "condition on the extension, whatever its case",
			opts: Options{Recursive: true, Filters: []string{"ext=TXT"}},
			want: []string{"a.txt", "B.txt", "docs/deep/notes.txt", "zero.txt"},
		},
		{
			name: "condition on the category",
			opts: Options{Recursive: true, Filters: []string{"category=code"}},
			want: []string{"src/main.go", "src/main_test.go"},
		},
		{
			name: "condition on the size",
			opts: Options{Recursive: true, Filters: []string{"size>=1k"}},
			want: []string{"big.bin"},
		},
		{
			name: "condition on the path",
			opts: Options{Recursive: true, Filters: []string{"path~/^docs\\//"}},
			want: []string{"docs/deep/notes.txt", "docs/readme.md"},
		},
		{
			name: "filters are combined with and",
			opts: Options{Recursive: true, Filters: []string{"ext=txt", "size<5", "size>0"}},
			want: []string{"B.txt", "docs/deep/notes.txt"},
		},
		{
			name: "or inside a condition",
			opts: Options{Recursive: true, Filters: []string{"size>1k || name=a.txt"}},
			want: []string{"a.txt", "big.bin"},
		},
		{
			name: "everything at once",
			opts: Options{
				Recursive: true, Empty: false, Name: `\.txt$`, Filters: []string{"size>0"},
				Sort: "size:desc", Head: 2,
			},
			want: []string{"a.txt", "docs/deep/notes.txt"},
		},
		{
			name: "no match",
			opts: Options{Recursive: true, Filters: []string{"size>1Tb"}},
			want: nil,
		},
		{
			name: "dates: everything was just created",
			opts: Options{Recursive: true, Filters: []string{"created>now-1h && modified<=now"}, Head: 1},
			want: []string{"a.txt"},
		},
		{
			name: "dates: nothing is older than a year",
			opts: Options{Recursive: true, Filters: []string{"modified<now-52w"}},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.opts.Root = root
			got, err := ListFiles(&tt.opts)
			require.NoError(t, err)
			assert.Equal(t, tt.want, nilIfEmpty(fileNames(got, root)))
		})
	}
}

func nilIfEmpty(s []string) []string {
	if len(s) == 0 {
		return nil
	}

	return s
}

func TestListFiles_Errors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name    string
		opts    Options
		message string
	}{
		{"bad sort column", Options{Sort: "foo"}, `unknown sort column "foo"`},
		{"empty sort", Options{Sort: " , "}, "empty sort"},
		{"bad sort direction", Options{Sort: "size:up"}, "invalid sort direction"},
		{"bad condition", Options{Filters: []string{"size<"}}, "expected a value"},
		{"unknown field", Options{Filters: []string{"files>1"}}, `unknown field "files"`},
		{"bad regex", Options{Name: "("}, "invalid name filter"},
		{"negative head", Options{Head: -1}, "must be positive"},
		{"head and tail", Options{Head: 1, Tail: 1}, "cannot be used together"},
		{"missing directory", Options{Root: filepath.Join(root, "nope")}, "directory not found"},
		{"a file, not a directory", Options{Root: filepath.Join(root, "a.txt")}, "path is a file"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if tt.opts.Root == "" {
				tt.opts.Root = root
			}
			_, err := ListFiles(&tt.opts)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.message)
		})
	}
}

func TestListFiles_DefaultRootIsCurrentDirectory(t *testing.T) {
	t.Parallel()

	got, err := ListFiles(&Options{Name: `^explorer_test\.go$`})
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "explorer_test.go", got[0].Name)
}

func TestListFiles_UsesNowForRelativeDates(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	future := time.Now().Add(240 * time.Hour)

	got, err := ListFiles(&Options{Root: root, Recursive: true, Now: future, Filters: []string{"modified<now-7d"}})
	require.NoError(t, err)
	assert.Len(t, got, 8)

	got, err = ListFiles(&Options{Root: root, Recursive: true, Now: future, Filters: []string{"modified>now-7d"}})
	require.NoError(t, err)
	assert.Empty(t, got)
}

func TestListDirs(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name string
		opts Options
		want []string
	}{
		{
			name: "direct subdirectories only",
			opts: Options{},
			want: []string{"docs", "empty1", "src"},
		},
		{
			name: "recursive, the root is not listed",
			opts: Options{Recursive: true},
			want: []string{"docs", "docs/deep", "empty1", "src", "src/empty2"},
		},
		{
			name: "empty directories",
			opts: Options{Recursive: true, Empty: true},
			want: []string{"empty1", "src/empty2"},
		},
		{
			name: "a directory holding only empty directories is not empty",
			opts: Options{Empty: true},
			want: []string{"empty1"},
		},
		{
			name: "size covers the whole content",
			opts: Options{Filters: []string{"size>=5"}},
			want: []string{"docs", "src"},
		},
		{
			name: "size of a direct subdirectory, deeper content included",
			opts: Options{Filters: []string{"size=5"}},
			want: []string{"docs"},
		},
		{
			name: "small directories",
			opts: Options{Recursive: true, Filters: []string{"size<2"}},
			want: []string{"empty1", "src/empty2"},
		},
		{
			name: "number of files",
			opts: Options{Recursive: true, Filters: []string{"files<2"}},
			want: []string{"docs", "docs/deep", "empty1", "src/empty2"},
		},
		{
			name: "number of directories, with the column name",
			opts: Options{Recursive: true, Filters: []string{"#dirs>=1"}},
			want: []string{"docs", "src"},
		},
		{
			name: "regex on the name",
			opts: Options{Recursive: true, Name: "^e"},
			want: []string{"empty1", "src/empty2"},
		},
		{
			name: "sort by size, biggest first",
			opts: Options{Recursive: true, Sort: "-size,name", Head: 2},
			want: []string{"src", "docs"},
		},
		{
			name: "sort by number of files then name",
			opts: Options{Recursive: true, Sort: "f,n", Tail: 2},
			want: []string{"docs/deep", "src"},
		},
		{
			name: "tail",
			opts: Options{Sort: "name", Tail: 1},
			want: []string{"src"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.opts.Root = root
			got, err := ListDirs(&tt.opts)
			require.NoError(t, err)
			assert.Equal(t, tt.want, nilIfEmpty(dirNames(got, root)))
		})
	}
}

func TestListDirs_Values(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	got, err := ListDirs(&Options{Root: root, Recursive: true})
	require.NoError(t, err)

	byName := map[string]*files.DirInfo{}
	for _, d := range got {
		byName[relPath(root, d.Path)] = d
	}

	// docs holds readme.md (1 byte) and docs/deep/notes.txt (4 bytes).
	assert.EqualValues(t, 5, byName["docs"].Size)
	assert.EqualValues(t, 1, byName["docs"].NbDirs)
	assert.EqualValues(t, 1, byName["docs"].Nbfiles)
	assert.EqualValues(t, 4, byName["docs/deep"].Size)
	assert.EqualValues(t, 18, byName["src"].Size)
	assert.EqualValues(t, 2, byName["src"].Nbfiles)
	assert.EqualValues(t, 0, byName["empty1"].Size)
}

func TestListDirs_Errors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	_, err := ListDirs(&Options{Root: root, Sort: "category"})
	require.ErrorContains(t, err, `unknown sort column "category"`)

	_, err = ListDirs(&Options{Root: root, Filters: []string{"ext=txt"}})
	require.ErrorContains(t, err, `unknown field "ext"`)

	_, err = ListDirs(&Options{Root: filepath.Join(root, "nope")})
	require.ErrorIs(t, err, files.ErrDirNotFound)

	_, err = ListDirs(&Options{Root: filepath.Join(root, "a.txt")})
	require.ErrorIs(t, err, files.ErrDirIsFile)

	_, err = ListDirs(&Options{Root: root, Head: 1, Tail: 1})
	require.Error(t, err)
}

func TestParseSort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		spec string
		want []SortKey
	}{
		{"name", []SortKey{{"name", false}}},
		{"s,n,c", []SortKey{{"size", false}, {"name", false}, {"category", false}}},
		{"cat,name", []SortKey{{"category", false}, {"name", false}}},
		{"cr", []SortKey{{"created", false}}},
		{"m", []SortKey{{"modified", false}}},
		{"SIZE", []SortKey{{"size", false}}},
		{" size , name ", []SortKey{{"size", false}, {"name", false}}},
		{"-size", []SortKey{{"size", true}}},
		{"+size", []SortKey{{"size", false}}},
		{"size:desc,name:asc", []SortKey{{"size", true}, {"name", false}}},
		{"-size:asc", []SortKey{{"size", false}}},
		{"size,,name", []SortKey{{"size", false}, {"name", false}}},
	}

	for _, tt := range tests {
		t.Run(tt.spec, func(t *testing.T) {
			t.Parallel()

			got, err := ParseSort(tt.spec, FileColumns)
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}

	got, err := ParseSort("#files,d", DirColumns)
	require.NoError(t, err)
	assert.Equal(t, []SortKey{{"files", false}, {"dirs", false}}, got)

	for _, bad := range []string{"", ",", "x", "-", "size:", "size:up", "createdd"} {
		_, err := ParseSort(bad, FileColumns)
		assert.Error(t, err, bad)
	}
}

func TestLimit(t *testing.T) {
	t.Parallel()

	items := []int{1, 2, 3, 4, 5}

	assert.Equal(t, items, limit(items, 0, 0))
	assert.Equal(t, []int{1, 2}, limit(items, 2, 0))
	assert.Equal(t, []int{4, 5}, limit(items, 0, 2))
	assert.Equal(t, items, limit(items, 10, 0))
	assert.Equal(t, items, limit(items, 0, 10))
	assert.Equal(t, items, limit(items, 5, 0))
	assert.Empty(t, limit([]int{}, 3, 0))
}

func TestRenderFiles(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	list, err := ListFiles(&Options{Root: root, Recursive: true, Sort: "name"})
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, RenderFiles(&out, list, RenderOptions{Root: root, Recursive: true, NameWidth: DefaultNameWidth}))

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	require.Len(t, lines, 2+len(list), out.String())

	assert.Equal(t, []string{"name", "category", "size", "created", "modified"}, strings.Fields(lines[0]))
	assert.Contains(t, out.String(), "docs/deep/notes.txt")
	assert.Contains(t, out.String(), "2.93 KiB")
	assert.Contains(t, out.String(), "Code")
	assert.Regexp(t, `\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}`, out.String())
}

func TestRenderFiles_NonRecursiveShowsNamesOnly(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	list, err := ListFiles(&Options{Root: root})
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, RenderFiles(&out, list, RenderOptions{Root: root, NameWidth: DefaultNameWidth}))

	assert.Contains(t, out.String(), "big.bin")
	assert.NotContains(t, out.String(), root)
}

func TestRenderDirs(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	list, err := ListDirs(&Options{Root: root, Recursive: true})
	require.NoError(t, err)

	var out bytes.Buffer
	require.NoError(t, RenderDirs(&out, list, RenderOptions{Root: root, Recursive: true, NameWidth: DefaultNameWidth}))

	lines := strings.Split(strings.TrimRight(out.String(), "\n"), "\n")
	require.Len(t, lines, 2+len(list), out.String())

	assert.Equal(t, []string{"name", "size", "#dirs", "#files"}, strings.Fields(lines[0]))
	assert.Equal(t, []string{"docs", "5", "B", "1", "1"}, strings.Fields(lines[2]))
	assert.Contains(t, out.String(), "src/empty2")
}

func TestDisplayName(t *testing.T) {
	t.Parallel()

	long := "a_very_long_file_name_that_goes_beyond_the_limit_of_thirty_two_chars.txt"

	shortened := RenderOptions{NameWidth: 32}.displayName(long)
	assert.Len(t, shortened, 32)
	assert.Contains(t, shortened, "...")
	assert.True(t, strings.HasPrefix(shortened, "a_very_long_"))
	assert.True(t, strings.HasSuffix(shortened, "_chars.txt"))

	assert.Equal(t, "short.txt", RenderOptions{NameWidth: 32}.displayName("short.txt"))
	assert.Equal(t, long, RenderOptions{NameWidth: 0}.displayName(long))
	assert.Equal(t, "a?b?c", RenderOptions{NameWidth: 32}.displayName("a\nb\x1bc"))
	assert.Equal(t, "héllo", RenderOptions{NameWidth: 5}.displayName("héllo"))
}
