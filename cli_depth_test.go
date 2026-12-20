package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func depthFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "a", "b"), 0o750))
	for _, name := range []string{"1.txt", "a/2.txt", "a/b/3.txt"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte("same"), 0o600))
	}

	return root
}

func TestDepth(t *testing.T) {
	t.Parallel()

	root := depthFixture(t)

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"implies -r", []string{"lf", "-1", "--depth", "2"}, "1.txt\na/2.txt\n"},
		{"short flag, with -r", []string{"lf", "-1", "-r", "-d", "2"}, "1.txt\na/2.txt\n"},
		{"depth 1", []string{"lf", "-1", "-d", "1"}, "1.txt\n"},
		{"ld", []string{"ld", "-1", "-d", "1"}, "a\n"},
		{"dup", []string{"dup", "-1", "-d", "2"}, "1.txt\na/2.txt\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := run(t, append(tt.args, root)...)
			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Equal(t, tt.want, stdout)
		})
	}
}

func TestDepth_Rename(t *testing.T) {
	t.Parallel()

	for command, want := range map[string]string{"rf": "a/2.txt", "rd": "a"} {
		stdout, _, err := run(t, command, "--seq", "-n", "-d", "2", depthFixture(t))
		require.NoError(t, err)
		assert.Contains(t, rows(stdout), want, command)
		assert.NotContains(t, rows(stdout), "a/b/3.txt", command)
	}
}

func TestDepth_Errors(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"0", "-2"} {
		_, _, err := run(t, "lf", "--depth", value, depthFixture(t))
		require.ErrorContains(t, err, "--depth must be at least 1", value)
	}
}
