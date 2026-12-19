package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// dupFixture has two equal files at its root, and a third copy below it.
func dupFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "sub"), 0o750))
	for name, content := range map[string]string{
		"a.txt": "hello", "b.txt": "hello", "sub/c.txt": "hello", "d.txt": "other",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	return root
}

// groupRows returns "group name" for each row of a table of duplicates.
func groupRows(stdout string) []string {
	var out []string
	lines := strings.Split(strings.TrimRight(stdout, "\n"), "\n")
	for _, line := range lines[min(2, len(lines)):] {
		fields := strings.Fields(line)
		out = append(out, fields[0]+" "+fields[1])
	}

	return out
}

func TestDup_Examples(t *testing.T) {
	t.Parallel()

	root := dupFixture(t)

	stdout, stderr, err := run(t, "dup", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"1 a.txt", "1 b.txt"}, groupRows(stdout))

	stdout, stderr, err = run(t, "dup", "-r", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"1 a.txt", "1 b.txt", "1 sub/c.txt"}, groupRows(stdout))
}

func TestDup_NoDuplicates(t *testing.T) {
	t.Parallel()

	stdout, stderr, err := run(t, "dup", "-r", "-f", "^d", dupFixture(t))
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no duplicates found\n", stderr)
}

func TestDup_Errors(t *testing.T) {
	t.Parallel()

	root := dupFixture(t)
	for _, args := range [][]string{
		{"dup", filepath.Join(root, "missing")},
		{"dup", "-s", "files", root},
		{"dup", "-h", "0", root},
		{"dup", root, root},
	} {
		stdout, _, err := run(t, args...)
		require.Error(t, err, args)
		assert.NotContains(t, stdout, "group", args)
	}
}

func TestDup_Help(t *testing.T) {
	t.Parallel()

	stdout, _, err := run(t, "dup", "--help")
	require.NoError(t, err)
	for _, want := range []string{"--recursive", "--head", "first N groups", `(default "-size,name")`} {
		assert.Contains(t, stdout, want)
	}
}
