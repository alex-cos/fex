package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alex-cos/fex/internal/explorer"
	"github.com/alex-cos/files"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// run executes fex with the arguments and returns what it wrote on its
// standard output and standard error.
func run(t *testing.T, args ...string) (string, string, error) {
	t.Helper()

	var stdout, stderr bytes.Buffer
	cmd := newRootCmd()
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)

	err := cmd.Execute()

	return stdout.String(), stderr.String(), err
}

// rows returns the first field of each line of a table, header and rule
// excluded.
func rows(table string) []string {
	var names []string

	for i, line := range strings.Split(strings.TrimRight(table, "\n"), "\n") {
		if i < 2 {
			continue
		}
		names = append(names, strings.Fields(line)[0])
	}

	return names
}

func fixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	content := map[string]int{
		"a.txt":               5,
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

	return root
}

func TestLf_Examples(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"by name by default", []string{"lf", root}, []string{"a.txt", "big.bin", "zero.txt"}},
		{"by size, name and category", []string{"lf", "-s", "s,n,c", root}, []string{"zero.txt", "a.txt", "big.bin"}},
		{
			"recursive by category and name",
			[]string{"lf", "-r", "-s", "cat,name", root},
			[]string{"src/main.go", "src/main_test.go", "a.txt", "docs/deep/notes.txt", "docs/readme.md", "zero.txt", "big.bin"},
		},
		{
			"the first by size, options after the directory",
			[]string{"lf", "-r", "--sort", "size", root, "-h", "2"},
			[]string{"zero.txt", "docs/readme.md"},
		},
		{
			"the last by size",
			[]string{"lf", "-r", "--sort", "size", root, "--tail", "2"},
			[]string{"src/main_test.go", "big.bin"},
		},
		{
			"the name contains test",
			[]string{"lf", "-r", "-F", "name~/.*test.*/", root},
			[]string{"src/main_test.go"},
		},
		{
			"the extension is txt",
			[]string{"lf", "-r", "-F", "ext=txt", root},
			[]string{"a.txt", "docs/deep/notes.txt", "zero.txt"},
		},
		{
			"several conditions",
			[]string{"lf", "-r", "-F", "ext=txt", "-F", "size>0", "-f", "^a", root},
			[]string{"a.txt"},
		},
		{"empty files", []string{"lf", "-r", "--empty", root}, []string{"zero.txt"}},
		{"trailing separator", []string{"lf", root + string(filepath.Separator)}, []string{"a.txt", "big.bin", "zero.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := run(t, tt.args...)
			require.NoError(t, err)

			assert.Equal(t, tt.want, rows(stdout))
			assert.Empty(t, stderr)
		})
	}
}

func TestLd_Examples(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"direct subdirectories", []string{"ld", root}, []string{"docs", "empty1", "src"}},
		{"recursive", []string{"ld", "-r", root}, []string{"docs", "docs/deep", "empty1", "src"}},
		{"empty", []string{"ld", "-r", "--empty", root}, []string{"empty1"}},
		{"smaller than 1Mb", []string{"ld", "-r", "-F", "size<1Mb", root}, []string{"docs", "docs/deep", "empty1", "src"}},
		{"smaller than 10 bytes", []string{"ld", "-r", "-F", "size<10", root}, []string{"docs", "docs/deep", "empty1"}},
		{"fewer than 2 files", []string{"ld", "-r", "-F", "files<2", root}, []string{"docs", "docs/deep", "empty1"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := run(t, tt.args...)
			require.NoError(t, err)
			assert.Equal(t, tt.want, rows(stdout))
			assert.Empty(t, stderr)
		})
	}
}

func TestLf_Columns(t *testing.T) {
	t.Parallel()

	stdout, _, err := run(t, "lf", fixture(t))
	require.NoError(t, err)
	assert.Equal(t, []string{"name", "category", "size", "created", "modified"},
		strings.Fields(strings.Split(stdout, "\n")[0]))
}

func TestLd_Columns(t *testing.T) {
	t.Parallel()

	stdout, _, err := run(t, "ld", fixture(t))
	require.NoError(t, err)
	assert.Equal(t, []string{"name", "size", "#dirs", "#files"}, strings.Fields(strings.Split(stdout, "\n")[0]))
}

func TestLf_NameWidth(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	long := strings.Repeat("abcdefghij", 6) + ".txt"
	require.NoError(t, os.WriteFile(filepath.Join(root, long), []byte("x"), 0o600))

	stdout, _, err := run(t, "lf", root)
	require.NoError(t, err)
	name := rows(stdout)[0]
	assert.Len(t, name, 32)
	assert.Contains(t, name, "...")

	stdout, _, err = run(t, "lf", "-w", "10", root)
	require.NoError(t, err)
	assert.Len(t, rows(stdout)[0], 10)

	stdout, _, err = run(t, "lf", "--width", "0", root)
	require.NoError(t, err)
	assert.Equal(t, long, rows(stdout)[0])
}

func TestDefaultDirectoryIsCurrent(t *testing.T) {
	t.Parallel()

	stdout, _, err := run(t, "lf", "-f", `^cli_test\.go$`)
	require.NoError(t, err)
	assert.Equal(t, []string{"cli_test.go"}, rows(stdout))

	stdout, _, err = run(t, "ld", "-r", "-f", "^explorer$")
	require.NoError(t, err)
	assert.Equal(t, []string{"internal/explorer"}, rows(stdout))
}

func TestNothingFoundGoesToStderr(t *testing.T) {
	t.Parallel()

	stdout, stderr, err := run(t, "lf", "-F", "size>1Tb", fixture(t))
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no files found\n", stderr)

	stdout, stderr, err = run(t, "ld", "-F", "size>1Tb", fixture(t))
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no directories found\n", stderr)
}

func TestErrors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name    string
		args    []string
		message string
	}{
		{"unknown sort column", []string{"lf", "-s", "foo", root}, `unknown sort column "foo"`},
		{"unknown filter field", []string{"lf", "-F", "color=red", root}, `unknown field "color"`},
		{"ext is for files", []string{"ld", "-F", "ext=txt", root}, `unknown field "ext"`},
		{"broken condition", []string{"lf", "-F", "size<", root}, "expected a value"},
		{"broken regex", []string{"lf", "-f", "(", root}, "invalid name filter"},
		{"head and tail", []string{"lf", "-h", "1", "-t", "1", root}, "none of the others can be"},
		{"head is not zero", []string{"lf", "-h", "0", root}, "--head must be at least 1"},
		{"tail is not negative", []string{"lf", "--tail", "-1", root}, "--tail must be at least 1"},
		{"width is not negative", []string{"lf", "-w", "-1", root}, "--width cannot be negative"},
		{"missing directory", []string{"lf", filepath.Join(root, "nope")}, "directory not found"},
		{"a file is not a directory", []string{"ld", filepath.Join(root, "a.txt")}, "path is a file"},
		{"one directory at most", []string{"lf", root, root}, "accepts at most 1 arg"},
		{"no such command", []string{"ls"}, `unknown command "ls"`},
		{"-l is not an option", []string{"lf", "-l", "100", root}, "unknown shorthand flag: 'l'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, _, err := run(t, tt.args...)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.message)
			assert.Empty(t, stdout)
		})
	}
}

func TestHelp(t *testing.T) {
	t.Parallel()

	// -h is --head in lf and ld, so only --help asks for the help there.
	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}, {"lf", "--help"}, {"ld", "--help"}, {"help", "lf"}} {
		stdout, _, err := run(t, args...)
		require.NoError(t, err, args)
		assert.Contains(t, stdout, "Usage:", args)
	}

	stdout, _, err := run(t, "lf", "--help")
	require.NoError(t, err)

	for _, flag := range []string{
		"-s, --sort", "-r, --recursive", "-e, --empty", "-h, --head", "-t, --tail", "-f, --filter", "-F, --filters",
	} {
		assert.Contains(t, stdout, flag)
	}
	assert.NotContains(t, stdout, "-h, --help")
}

func TestVersion(t *testing.T) {
	t.Parallel()

	stdout, _, err := run(t, "--version")
	require.NoError(t, err)
	assert.Equal(t, fmt.Sprintf("fex version %s (built %s)\n", version, buildDate), stdout)
}

func TestShow_WarnsAboutWhatCouldNotBeRead(t *testing.T) {
	t.Parallel()

	cmd := newRootCmd()

	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)

	incomplete := fmt.Errorf("%w: %w", files.ErrIncomplete, errors.New("open secret: permission denied"))
	err := show(cmd, 1, "files", incomplete, explorer.FormatTable, func(w io.Writer) error {
		_, werr := w.Write([]byte("table\n"))

		return werr
	})
	require.NoError(t, err)
	assert.Equal(t, "table\n", stdout.String())
	assert.Contains(t, stderr.String(), "warning: incomplete results")
	assert.Contains(t, stderr.String(), "permission denied")
}

// isUUID tells whether s is a UUID followed by ext.
func isUUID(s, ext string) bool {
	id, found := strings.CutSuffix(s, ext)
	if !found {
		return false
	}
	_, err := uuid.Parse(id)

	return err == nil && len(id) == 36
}

// walk returns the relative paths, with '/', of everything below root.
func walk(t *testing.T, root string) []string {
	t.Helper()

	var paths []string
	require.NoError(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
		if err == nil && path != root {
			rel, relErr := filepath.Rel(root, path)
			require.NoError(t, relErr)
			paths = append(paths, filepath.ToSlash(rel))
		}

		return err
	}))
	slices.Sort(paths)

	return paths
}

func TestRf_Examples(t *testing.T) {
	t.Parallel()

	// fex rf --uuid --sort "created" -F 'ext=txt' /mydir
	root := fixture(t)
	stdout, stderr, err := run(t, "rf", "--uuid", "--sort", "created", "-F", "ext=txt", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"from", "to", "result"}, strings.Fields(strings.Split(stdout, "\n")[0]))

	var renamed []string
	for _, line := range strings.Split(strings.TrimRight(stdout, "\n"), "\n")[2:] {
		fields := strings.Fields(line)
		require.Len(t, fields, 3)
		assert.True(t, isUUID(fields[1], ".txt"), fields[1])
		assert.Equal(t, "renamed", fields[2])
		renamed = append(renamed, fields[0])
	}
	assert.ElementsMatch(t, []string{"a.txt", "zero.txt"}, renamed)

	after := walk(t, root)
	assert.NotContains(t, after, "a.txt")
	assert.Contains(t, after, "big.bin")
	assert.Contains(t, after, "docs/deep/notes.txt", "not recursive")

	// fex rf --uuid --sort "created" -F 'ext=txt' -r /mydir
	root = fixture(t)
	stdout, _, err = run(t, "rf", "--uuid", "--sort", "created", "-F", "ext=txt", "-r", root)
	require.NoError(t, err)
	assert.Len(t, rows(stdout), 3)
	assert.Contains(t, stdout, "docs/deep/notes.txt", "the path is shown with -r")

	after = walk(t, root)
	assert.NotContains(t, after, "docs/deep/notes.txt")
	assert.Contains(t, after, "docs/readme.md")
	assert.Contains(t, after, "docs/deep")
}

func TestRd_Examples(t *testing.T) {
	t.Parallel()

	// fex rd --uuid --sort "created" -r /mydir
	root := fixture(t)
	stdout, stderr, err := run(t, "rd", "--uuid", "--sort", "created", "-r", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Len(t, rows(stdout), 4, "docs, docs/deep, src and empty1")

	for _, line := range strings.Split(strings.TrimRight(stdout, "\n"), "\n")[2:] {
		fields := strings.Fields(line)
		assert.True(t, isUUID(fields[1], ""), fields[1])
	}

	got := walk(t, root)
	for _, name := range []string{"docs", "docs/deep", "src", "empty1"} {
		assert.NotContains(t, got, name)
	}
	assert.Contains(t, got, "a.txt")

	listing, _, err := run(t, "lf", "-r", root)
	require.NoError(t, err)
	assert.Len(t, rows(listing), 7, "all the files are still there")
}

func TestRename_DryRun(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := walk(t, root)

	for _, args := range [][]string{
		{"rf", "--uuid", "-r", "--dry-run", root},
		{"rf", "--uuid", "-r", "-n", root},
		{"rd", "--uuid", "-r", "-n", root},
	} {
		stdout, stderr, err := run(t, args...)
		require.NoError(t, err, args)
		assert.Contains(t, stdout, "planned")
		assert.NotContains(t, stdout, "renamed")
		assert.Equal(t, "dry run: nothing was renamed\n", stderr)
		assert.Equal(t, before, walk(t, root), "nothing changes")
	}
}

func TestRename_NeedsAWayToName(t *testing.T) {
	t.Parallel()

	root := fixture(t)
	before := walk(t, root)

	for _, command := range []string{"rf", "rd"} {
		stdout, _, err := run(t, command, "-r", root)
		require.ErrorContains(t, err, "[uuid seq] is required")
		assert.Empty(t, stdout)
	}
	assert.Equal(t, before, walk(t, root))
}

func TestRename_SelectionFlags(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, _, err := run(t, "rf", "--uuid", "-r", "-s", "-size", "-h", "1", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"big.bin"}, rows(stdout))

	stdout, _, err = run(t, "rf", "--uuid", "-r", "--empty", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"zero.txt"}, rows(stdout))

	stdout, _, err = run(t, "rd", "--uuid", "-f", "^src$", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"src"}, rows(stdout))
}

func TestRename_NothingToRename(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, stderr, err := run(t, "rf", "--uuid", "-F", "size>1Tb", root)
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no files found\n", stderr)

	stdout, stderr, err = run(t, "rd", "--uuid", "-F", "size>1Tb", root)
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no directories found\n", stderr)
}

func TestRename_OldNamesAreNotShortened(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	long := strings.Repeat("abcdefghij", 6) + ".txt"
	require.NoError(t, os.WriteFile(filepath.Join(root, long), []byte("x"), 0o600))

	stdout, _, err := run(t, "rf", "--uuid", "-n", root)
	require.NoError(t, err)
	assert.Equal(t, long, rows(stdout)[0], "the table is the trace of the old names")

	stdout, _, err = run(t, "rf", "--uuid", "-n", "-w", "20", root)
	require.NoError(t, err)
	assert.Len(t, rows(stdout)[0], 20)
}

func TestRename_Errors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name    string
		args    []string
		message string
	}{
		{"bad condition", []string{"rf", "--uuid", "-F", "size<", root}, "expected a value"},
		{"dirs have no ext", []string{"rd", "--uuid", "-F", "ext=txt", root}, `unknown field "ext"`},
		{"files have no dirs", []string{"rf", "--uuid", "-F", "files>1", root}, `unknown field "files"`},
		{"unknown sort column", []string{"rf", "--uuid", "-s", "foo", root}, "unknown sort column"},
		{"missing directory", []string{"rd", "--uuid", filepath.Join(root, "nope")}, "directory not found"},
		{"head and tail", []string{"rf", "--uuid", "-h", "1", "-t", "1", root}, "none of the others can be"},
		{"one directory at most", []string{"rf", "--uuid", root, root}, "accepts at most 1 arg"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before := walk(t, root)
			stdout, _, err := run(t, tt.args...)
			require.ErrorContains(t, err, tt.message)
			assert.Empty(t, stdout)
			assert.Equal(t, before, walk(t, root), "nothing is renamed after an error")
		})
	}
}

func TestRename_Help(t *testing.T) {
	t.Parallel()

	for _, command := range []string{"rf", "rd"} {
		stdout, _, err := run(t, command, "--help")
		require.NoError(t, err)

		for _, flag := range []string{"--uuid", "-n, --dry-run", "-s, --sort", "-r, --recursive", "-h, --head", "-F, --filters"} {
			assert.Contains(t, stdout, flag, command)
		}
		assert.Contains(t, stdout, "cannot be undone", command)
	}

	stdout, _, err := run(t, "--help")
	require.NoError(t, err)
	assert.Contains(t, stdout, "rf ")
	assert.Contains(t, stdout, "rd ")
}

func TestRf_Sequence(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, stderr, err := run(t, "rf", "--seq", "--sort", "name", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"from", "to", "result"}, strings.Fields(strings.Split(stdout, "\n")[0]))

	var pairs []string
	for _, line := range strings.Split(strings.TrimRight(stdout, "\n"), "\n")[2:] {
		fields := strings.Fields(line)
		pairs = append(pairs, fields[0]+">"+fields[1]+":"+fields[2])
	}
	assert.Equal(t, []string{
		"a.txt>001.txt:renamed", "big.bin>002.bin:renamed", "zero.txt>003.txt:renamed",
	}, pairs)

	after := walk(t, root)
	assert.Contains(t, after, "001.txt")
	assert.Contains(t, after, "002.bin")
	assert.Contains(t, after, "docs/readme.md", "not recursive")
}

func TestRf_SequenceRecursiveWithOptions(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	// The txt files by size, the biggest first, numbered from 10 on 4 digits.
	stdout, _, err := run(t, "rf", "--seq", "--seq-start", "10", "--seq-digits", "4",
		"-r", "-F", "ext=txt", "-s", "-size", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"a.txt", "docs/deep/notes.txt", "zero.txt"}, rows(stdout))

	after := walk(t, root)
	assert.Contains(t, after, "0010.txt")
	assert.Contains(t, after, "docs/deep/0011.txt")
	assert.Contains(t, after, "0012.txt")
}

func TestRd_Sequence(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, _, err := run(t, "rd", "--seq", "-r", "--sort", "name", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"docs", "docs/deep", "empty1", "src"}, rows(stdout))

	// By their paths: docs 001, docs/deep 002, empty1 003, src 004.
	after := walk(t, root)
	for _, name := range []string{"001", "001/readme.md", "001/002", "001/002/notes.txt", "003", "004/main.go"} {
		assert.Contains(t, after, name)
	}
}

func TestRename_SequenceCanBeRunAgain(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	_, _, err := run(t, "rf", "--seq", root)
	require.NoError(t, err)
	before := walk(t, root)

	// The same numbering: nothing to do.
	stdout, stderr, err := run(t, "rf", "--seq", root)
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no files found\n", stderr)
	assert.Equal(t, before, walk(t, root))

	// The other way round: the first and the last swap their names, none is lost.
	size := func(name string) int64 {
		info, statErr := os.Stat(filepath.Join(root, name))
		require.NoError(t, statErr)

		return info.Size()
	}
	assert.EqualValues(t, 5, size("001.txt"), "it was a.txt")

	stdout, _, err = run(t, "rf", "--seq", "-s", "-name", root)
	require.NoError(t, err)
	assert.Equal(t, []string{"003.txt", "001.txt"}, rows(stdout), "002.bin keeps its name, and is not shown")
	assert.Equal(t, before, walk(t, root))
	assert.EqualValues(t, 5, size("003.txt"), "a.txt is now the last")
	assert.EqualValues(t, 0, size("001.txt"), "zero.txt is now the first")
}

func TestRename_SequenceStopsOnATakenName(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for _, name := range []string{"a.txt", "b.txt", "001.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(name), 0o600))
	}
	before := walk(t, root)

	stdout, _, err := run(t, "rf", "--seq", "-f", "^[ab]", root)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "001.txt already exists and is not renamed")
	assert.Empty(t, stdout)
	assert.Equal(t, before, walk(t, root))
}

func TestRename_SequenceFlagErrors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name    string
		args    []string
		message string
	}{
		{"uuid and seq", []string{"rf", "--uuid", "--seq", root}, "if any flags in the group [uuid seq] are set none of the others can be"},
		{"seq options without seq", []string{"rf", "--uuid", "--seq-start", "5", root}, "only go with --seq"},
		{"negative start", []string{"rf", "--seq", "--seq-start", "-1", root}, "--seq-start cannot be negative"},
		{"no digits", []string{"rd", "--seq", "--seq-digits", "0", root}, "--seq-digits must be at least 1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before := walk(t, root)
			_, _, err := run(t, tt.args...)
			require.ErrorContains(t, err, tt.message)
			assert.Equal(t, before, walk(t, root))
		})
	}
}
