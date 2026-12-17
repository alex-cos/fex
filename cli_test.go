package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alex-cos/files"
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
	err := show(cmd, 1, "files", incomplete, func(w io.Writer) error {
		_, werr := w.Write([]byte("table\n"))

		return werr
	})
	require.NoError(t, err)
	assert.Equal(t, "table\n", stdout.String())
	assert.Contains(t, stderr.String(), "warning: incomplete results")
	assert.Contains(t, stderr.String(), "permission denied")
}
