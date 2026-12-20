package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// oddName has what a table shortens and a CSV must quote.
const oddName = "a very long file name, with a comma & an ampersand in it.txt"

func outputFixture(t *testing.T) string {
	t.Helper()

	root := t.TempDir()
	require.NoError(t, os.Mkdir(filepath.Join(root, "sub"), 0o750))
	for name, content := range map[string]string{oddName: "hello", "sub/b.txt": "hello"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(content), 0o600))
	}

	return root
}

func decode(t *testing.T, stdout string) []map[string]any {
	t.Helper()

	var records []map[string]any
	require.NoError(t, json.Unmarshal([]byte(stdout), &records), stdout)

	return records
}

func readCSV(t *testing.T, stdout string) [][]string {
	t.Helper()

	rows, err := csv.NewReader(strings.NewReader(stdout)).ReadAll()
	require.NoError(t, err, stdout)

	return rows
}

func TestOutput_Files(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	stdout, stderr, err := run(t, "lf", "-r", "-o", "json", root)
	require.NoError(t, err)
	assert.Empty(t, stderr)
	assert.Contains(t, stdout, oddName, "neither shortened nor escaped")

	records := decode(t, stdout)
	require.Len(t, records, 2)
	assert.Equal(t, oddName, records[0]["path"])
	assert.Equal(t, "sub/b.txt", records[1]["path"])
	assert.Equal(t, "b.txt", records[1]["name"])
	assert.InDelta(t, 5, records[1]["size"], 0)
	assert.NotContains(t, records[1], "group")
	for _, field := range []string{"created", "modified"} {
		_, err = time.Parse(time.RFC3339, records[1][field].(string))
		require.NoError(t, err, field)
	}

	stdout, _, err = run(t, "lf", "-r", "--output", "csv", root)
	require.NoError(t, err)
	rows := readCSV(t, stdout)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"name", "path", "category", "size", "created", "modified"}, rows[0])
	assert.Equal(t, oddName, rows[1][0])
	assert.Equal(t, []string{"b.txt", "sub/b.txt"}, rows[2][:2])
	assert.Equal(t, "5", rows[2][3])
}

func TestOutput_Dirs(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	stdout, _, err := run(t, "ld", "-o", "json", root)
	require.NoError(t, err)
	assert.Equal(t, []map[string]any{
		{"name": "sub", "path": "sub", "size": 5.0, "dirs": 0.0, "files": 1.0},
	}, decode(t, stdout))

	stdout, _, err = run(t, "ld", "-o", "csv", root)
	require.NoError(t, err)
	assert.Equal(t, "name,path,size,dirs,files\nsub,sub,5,0,1\n", stdout)
}

func TestOutput_Duplicates(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	stdout, _, err := run(t, "dup", "-r", "-o", "json", root)
	require.NoError(t, err)
	records := decode(t, stdout)
	require.Len(t, records, 2)
	for _, record := range records {
		assert.InDelta(t, 1, record["group"], 0)
	}

	stdout, _, err = run(t, "dup", "-r", "-o", "csv", root)
	require.NoError(t, err)
	rows := readCSV(t, stdout)
	require.Len(t, rows, 3)
	assert.Equal(t, []string{"group", "name", "path", "category", "size", "created", "modified"}, rows[0])
	assert.Equal(t, []string{"1", "b.txt", "sub/b.txt"}, rows[2][:3])
}

func TestOutput_Renames(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	stdout, stderr, err := run(t, "rf", "--seq", "-r", "-n", "-o", "json", root)
	require.NoError(t, err)
	assert.Equal(t, "dry run: nothing was renamed\n", stderr)
	assert.Equal(t, []map[string]any{
		{"from": oddName, "to": "001.txt", "result": "planned", "error": ""},
		{"from": "sub/b.txt", "to": "002.txt", "result": "planned", "error": ""},
	}, decode(t, stdout))

	stdout, _, err = run(t, "rd", "--seq", "-o", "csv", root)
	require.NoError(t, err)
	assert.Equal(t, "from,to,result,error\nsub,001,renamed,\n", stdout)
}

func TestOutput_NothingFound(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	for command, header := range map[string]string{
		"lf":  "name,path,category,size,created,modified\n",
		"ld":  "name,path,size,dirs,files\n",
		"dup": "group,name,path,category,size,created,modified\n",
	} {
		stdout, stderr, err := run(t, command, "-f", "nothing", "-o", "json", root)
		require.NoError(t, err)
		assert.Equal(t, "[]\n", stdout, command)
		assert.Contains(t, stderr, "found", command)

		stdout, _, err = run(t, command, "-f", "nothing", "-o", "csv", root)
		require.NoError(t, err)
		assert.Equal(t, header, stdout, command)
	}

	stdout, _, err := run(t, "rf", "--uuid", "-f", "nothing", "-o", "json", root)
	require.NoError(t, err)
	assert.Equal(t, "[]\n", stdout)
}

func TestOutput_Flags(t *testing.T) {
	t.Parallel()

	root := outputFixture(t)

	table, _, err := run(t, "lf", root)
	require.NoError(t, err)
	stdout, _, err := run(t, "lf", "-o", "table", "-w", "32", root)
	require.NoError(t, err)
	assert.Equal(t, table, stdout)

	for _, tt := range []struct {
		args    []string
		message string
	}{
		{[]string{"lf", "-o", "xml"}, `unknown output format "xml"`},
		{[]string{"lf", "-o", "json", "-1"}, "--output json cannot be used with -1 or --width"},
		{[]string{"ld", "-o", "csv", "-w", "0"}, "--output csv cannot be used with -1 or --width"},
		{[]string{"rf", "--uuid", "-o", "xml"}, "unknown output format"},
	} {
		stdout, _, err := run(t, append(tt.args, root)...)
		require.ErrorContains(t, err, tt.message, tt.args)
		assert.NotContains(t, stdout, "path", tt.args)
	}
}
