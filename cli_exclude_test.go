package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExclude(t *testing.T) {
	t.Parallel()

	root := depthFixture(t) // 1.txt, a/2.txt, a/b/3.txt

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"lf", []string{"lf", "-1", "-r", "-x", "b"}, "1.txt\na/2.txt\n"},
		{"ld, repeated", []string{"ld", "-1", "-r", "--exclude", "x", "--exclude", "b"}, "a\n"},
		{"dup", []string{"dup", "-1", "-r", "-x", "./a/b"}, "1.txt\na/2.txt\n"},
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

func TestExclude_Rename(t *testing.T) {
	t.Parallel()

	for command, want := range map[string]string{"rf": "a/2.txt", "rd": "a"} {
		stdout, _, err := run(t, command, "--seq", "-n", "-r", "-x", "b", depthFixture(t))
		require.NoError(t, err)
		assert.Contains(t, rows(stdout), want, command)
		assert.NotContains(t, stdout, "3.txt", command)
		assert.NotContains(t, rows(stdout), "a/b", command)
	}
}

func TestExclude_Errors(t *testing.T) {
	t.Parallel()

	_, _, err := run(t, "lf", "-x", "[", depthFixture(t))
	require.ErrorContains(t, err, "invalid exclusion")
}
