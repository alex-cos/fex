package main

import (
	"encoding/csv"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fixture has the directories docs, empty1 and src, and the files a.txt,
// big.bin and zero.txt at its root.

func TestLs_Default(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, stderr, err := run(t, "ls", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Equal(t, []string{"docs", "empty1", "src", "a.txt", "big.bin", "zero.txt"}, rows(stdout))
	assert.Contains(t, stdout, "category")
	assert.Contains(t, stdout, "Directory")
	assert.Contains(t, stdout, "Document")
}

func TestLs_Options(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	tests := []struct {
		name string
		args []string
		want string
	}{
		{"names only", []string{"-1"}, "docs\nempty1\nsrc\na.txt\nbig.bin\nzero.txt\n"},
		{"files first", []string{"-1", "-s", "-type,name"}, "a.txt\nbig.bin\nzero.txt\ndocs\nempty1\nsrc\n"},
		{"by size", []string{"-1", "-s", "-size", "-h", "2"}, "big.bin\nsrc\n"},
		{"directories only", []string{"-1", "-F", "type=dir"}, "docs\nempty1\nsrc\n"},
		{"directory is a type too", []string{"-1", "-F", "type=Directory && size>0"}, "docs\nsrc\n"},
		{"files only", []string{"-1", "-F", "type=file && ext=txt"}, "a.txt\nzero.txt\n"},
		{"by category", []string{"-1", "-F", "category=directory"}, "docs\nempty1\nsrc\n"},
		{"name filter", []string{"-1", "-f", "^[ds]"}, "docs\nsrc\n"},
		{"empty ones", []string{"-1", "-e"}, "empty1\nzero.txt\n"},
		{
			"recursive is sorted by path",
			[]string{"-1", "-r", "-F", "path~/^docs/ || name=a.txt"},
			"a.txt\ndocs\ndocs/deep\ndocs/deep/notes.txt\ndocs/readme.md\n",
		},
		{"depth", []string{"-1", "-d", "2", "-F", "path~/^src/"}, "src\nsrc/main.go\nsrc/main_test.go\n"},
		{"exclusion", []string{"-1", "-r", "-x", "docs", "-x", "src", "-x", "empty1"}, "a.txt\nbig.bin\nzero.txt\n"},
		{"tail", []string{"-1", "-t", "1"}, "zero.txt\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, err := run(t, append([]string{"ls"}, append(tt.args, root)...)...)
			require.NoError(t, err)
			assert.Empty(t, stderr)
			assert.Equal(t, tt.want, stdout)
		})
	}
}

func TestLs_Output(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	stdout, _, err := run(t, "ls", "-o", "json", "-F", "name=docs || name=a.txt", root)
	require.NoError(t, err)

	var records []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &records))
	require.Len(t, records, 2)
	assert.Equal(t, map[string]any{"name": "docs", "path": "docs", "type": "dir", "category": "Directory"},
		pick(records[0], "name", "path", "type", "category"))
	assert.Equal(t, map[string]any{"name": "a.txt", "type": "file", "category": "Document", "size": float64(5)},
		pick(records[1], "name", "type", "category", "size"))

	stdout, _, err = run(t, "ls", "-o", "csv", "-h", "1", root)
	require.NoError(t, err)

	table, err := csv.NewReader(strings.NewReader(stdout)).ReadAll()
	require.NoError(t, err)
	assert.Equal(t, []string{"name", "path", "type", "category", "size", "created", "modified"}, table[0])
	assert.Equal(t, []string{"docs", "docs", "dir", "Directory"}, table[1][:4])
}

func pick(record map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	for _, key := range keys {
		out[key] = record[key]
	}

	return out
}

func TestLs_Sizes(t *testing.T) {
	t.Parallel()

	// docs holds 1 + 4 bytes, at two levels.
	stdout, _, err := run(t, "ls", "-o", "csv", "-F", "name=docs", fixture(t))
	require.NoError(t, err)
	assert.Contains(t, stdout, "docs,docs,dir,Directory,5,")
}

func TestLs_NothingFound(t *testing.T) {
	t.Parallel()

	stdout, stderr, err := run(t, "ls", "-F", "size>1Tb", fixture(t))
	require.NoError(t, err)
	assert.Empty(t, stdout)
	assert.Equal(t, "no entries found\n", stderr)
}

func TestLs_Errors(t *testing.T) {
	t.Parallel()

	root := fixture(t)

	for args, message := range map[string]string{
		"-s foo":           `unknown sort column "foo"`,
		"-F color=red":     `unknown field "color"`,
		"-F files>1":       `unknown field "files"`,
		"-x [":             "invalid exclusion",
		"-1 -o json":       "cannot be used with -1 or --width",
		"-d 0":             "--depth must be at least 1",
		"-h 1 -t 1":        "none of the others can be",
		"-F type=dir -f (": "invalid name filter",
	} {
		_, _, err := run(t, append(append([]string{"ls"}, strings.Fields(args)...), root)...)
		require.ErrorContains(t, err, message, args)
	}
}
