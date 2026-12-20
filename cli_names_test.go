package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// longName is longer than the width names are shortened to in a table.
const longName = "a very long file name which a table would shorten.txt"

func namesFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "sub", "deep"), 0o750))
	for name, content := range map[string]string{
		longName: "same", "b.txt": "same", "sub/c.log": "other one", "sub/deep/d.log": "other one",
	} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	return root
}

func TestNames(t *testing.T) {
	t.Parallel()

	root := namesFixture(t)

	tests := []struct {
		name string
		args []string
		want []string
	}{
		{"files", []string{"lf", "-1"}, []string{longName, "b.txt"}},
		{"long flag", []string{"lf", "--names"}, []string{longName, "b.txt"}},
		{
			"files, recursive",
			[]string{"lf", "-r1"},
			[]string{longName, "b.txt", "sub/c.log", "sub/deep/d.log"},
		},
		{"sorted and limited", []string{"lf", "-1", "-r", "-s", "-name", "-h", "2"}, []string{"sub/deep/d.log", "sub/c.log"}},
		{"directories", []string{"ld", "-1"}, []string{"sub"}},
		{"directories, recursive", []string{"ld", "-1", "-r"}, []string{"sub", "sub/deep"}},
		{
			"duplicates, a blank line between the groups",
			[]string{"dup", "-r", "-1"},
			[]string{"sub/c.log", "sub/deep/d.log", "", longName, "b.txt"},
		},
		{"one group", []string{"dup", "-1"}, []string{longName, "b.txt"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := run(t, append(tt.args, root)...)
			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Equal(t, strings.Join(tt.want, "\n")+"\n", stdout)
		})
	}
}

func TestNames_NothingFound(t *testing.T) {
	t.Parallel()

	stdout, stderr, err := run(t, "lf", "-1", "-f", "nothing", namesFixture(t))
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no files found\n", stderr)
}

func TestNames_Errors(t *testing.T) {
	t.Parallel()

	root := namesFixture(t)

	for _, command := range []string{"lf", "ld", "dup"} {
		_, _, err := run(t, command, "-1", "-w", "10", root)
		require.ErrorContains(t, err, "[names width]", command)
	}

	// Renaming shows the old and the new names: it has no such flag.
	for _, command := range []string{"rf", "rd"} {
		_, _, err := run(t, command, "-1", "--uuid", "-n", root)
		require.ErrorContains(t, err, "unknown shorthand flag", command)
	}
}
