package explorer //nolint:testpackage // The tests also cover unexported helpers.

import (
	"bytes"
	"errors"
	"testing"
	"time"

	"github.com/alex-cos/files"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errWrite = errors.New("cannot write")

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errWrite }

func TestParseFormat(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"table", "json", "csv"} {
		format, err := ParseFormat(name)
		require.NoError(t, err)
		assert.Equal(t, name != "table", format.ForPrograms(), name)
	}
	_, err := ParseFormat("JSON ")
	require.Error(t, err)
	assert.False(t, Format("").ForPrograms())
}

func TestOutput_FailedRename(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	renames := []Rename{{From: "root/a", To: "root/b", Err: errWrite}}
	require.NoError(t, RenderRenames(&out, renames, RenderOptions{Root: "root", Format: FormatCSV}))
	assert.Equal(t, "from,to,result,error\na,b,failed,cannot write\n", out.String())
}

func TestOutput_NoDate(t *testing.T) {
	t.Parallel()

	assert.Empty(t, recordDate(time.Time{}))
}

func TestOutput_WriteErrors(t *testing.T) {
	t.Parallel()

	list := []*files.FileInfo{{Name: "a", Path: "a"}}
	for _, format := range []Format{FormatJSON, FormatCSV} {
		err := RenderFiles(brokenWriter{}, list, RenderOptions{Root: ".", Format: format})
		require.ErrorIs(t, err, errWrite, format)
	}
}
