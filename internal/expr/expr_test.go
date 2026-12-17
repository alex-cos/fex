package expr //nolint:testpackage // The tests also cover unexported helpers.

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type item struct {
	name     string
	ext      string
	size     int64
	files    int64
	modified time.Time
}

var testNow = time.Date(2024, time.March, 15, 10, 30, 0, 0, time.UTC)

var testFields = map[string]Field[item]{
	"name": {Kind: KindString, Str: func(i item) string { return i.name }},
	"ext": {
		Kind: KindString,
		Str:  func(i item) string { return i.ext },
		Norm: func(s string) string { return strings.ToLower(strings.TrimPrefix(s, ".")) },
	},
	"size":     {Kind: KindSize, Num: func(i item) int64 { return i.size }},
	"files":    {Kind: KindInt, Num: func(i item) int64 { return i.files }},
	"#files":   {Kind: KindInt, Num: func(i item) int64 { return i.files }},
	"modified": {Kind: KindTime, Time: func(i item) time.Time { return i.modified }},
}

func match(t *testing.T, src string, it item) bool {
	t.Helper()

	pred, err := Compile(src, testFields, testNow)
	require.NoError(t, err, src)

	return pred(it)
}

func TestCompile_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		src  string
		item item
		want bool
	}{
		{"ext=txt", item{ext: "txt"}, true},
		{"ext=txt", item{ext: "md"}, false},
		{"ext=.TXT", item{ext: "txt"}, true},
		{"ext==txt", item{ext: "txt"}, true},
		{"ext!=txt", item{ext: "md"}, true},
		{"EXT = txt", item{ext: "txt"}, true},
		{"name=Readme.md", item{name: "Readme.md"}, true},
		{"name=readme.md", item{name: "Readme.md"}, false},
		{"name~/.*test.*/", item{name: "my_test_file"}, true},
		{"name~/.*test.*/", item{name: "other"}, false},
		{"name~/^TEST/i", item{name: "testing"}, true},
		{"name~/^TEST/", item{name: "testing"}, false},
		{"name!~/test/", item{name: "other"}, true},
		{"name!~/test/", item{name: "a_test"}, false},
		{"name~test", item{name: "a_test_b"}, true},
		{`name~"^a.c$"`, item{name: "abc"}, true},
		{`name~/a\/b/`, item{name: "a/b"}, true},
		{"name~/a{1,3}/", item{name: "aa"}, true},
		{"name='my file.txt'", item{name: "my file.txt"}, true},
		{`name="it's"`, item{name: "it's"}, true},
		{`name='it\'s'`, item{name: "it's"}, true},
		{`name=a\b`, item{name: `a\b`}, true},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, match(t, tt.src, tt.item))
		})
	}
}

func TestCompile_Size(t *testing.T) {
	t.Parallel()

	const mib = 1 << 20

	tests := []struct {
		src  string
		size int64
		want bool
	}{
		{"size<1Mb", mib - 1, true},
		{"size<1Mb", mib, false},
		{"size<=1Mb", mib, true},
		{"size>1MB", mib, false},
		{"size>=1mib", mib, true},
		{"size=1024", 1024, true},
		{"size=1k", 1024, true},
		{`size = "2 KiB"`, 2048, true},
		{"size>1.5Mb", mib + mib/2 + 1, true},
		{"size>1.5Mb", mib + mib/2, false},
		{"size!=0", 0, false},
		{"size<1g", 1 << 30, false},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, match(t, tt.src, item{size: tt.size}))
		})
	}
}

func TestCompile_Int(t *testing.T) {
	t.Parallel()

	assert.True(t, match(t, "files<50", item{files: 49}))
	assert.False(t, match(t, "files<50", item{files: 50}))
	assert.True(t, match(t, "#files>=3", item{files: 3}))
	assert.True(t, match(t, "files=0", item{}))
}

func TestCompile_Time(t *testing.T) {
	t.Parallel()

	at := func(s string) item {
		ts, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.UTC)
		require.NoError(t, err)

		return item{modified: ts}
	}

	tests := []struct {
		src  string
		item item
		want bool
	}{
		// A date alone stands for the whole day.
		{"modified=2024-03-10", at("2024-03-10 23:59:59"), true},
		{"modified=2024-03-10", at("2024-03-11 00:00:00"), false},
		{"modified>2024-03-10", at("2024-03-10 23:59:59"), false},
		{"modified>2024-03-10", at("2024-03-11 00:00:00"), true},
		{"modified>=2024-03-10", at("2024-03-10 00:00:00"), true},
		{"modified<2024-03-10", at("2024-03-09 23:59:59"), true},
		{"modified!=2024-03-10", at("2024-03-10 12:00:00"), false},
		// Down to the minute.
		{`modified="2024-03-10 12:30"`, at("2024-03-10 12:30:59"), true},
		{`modified="2024-03-10 12:30"`, at("2024-03-10 12:31:00"), false},
		{"modified=2024-03-10T12:30:05", at("2024-03-10 12:30:05"), true},
		{"modified=2024-03-10T12:30:00Z", at("2024-03-10 12:30:00"), true},
		// Relative to now (2024-03-15 10:30:00).
		{"modified>now-1d", at("2024-03-14 10:30:01"), true},
		{"modified>now-1d", at("2024-03-14 10:30:00"), false},
		{"modified<now-7d", at("2024-03-08 10:00:00"), true},
		{"modified>now-2h", at("2024-03-15 08:31:00"), true},
		{`modified>"now - 90m"`, at("2024-03-15 09:01:00"), true},
		{"modified>=today", at("2024-03-15 00:00:00"), true},
		{"modified>=today", at("2024-03-14 23:59:59"), false},
		{"modified>=today-1d", at("2024-03-14 00:00:00"), true},
		{"modified<now+1w", at("2024-03-22 10:29:59"), true},
		{"modified<now-1w2d", at("2024-03-05 10:29:00"), true},
		{"modified<NOW-1D", at("2024-03-14 10:29:00"), true},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, match(t, tt.src, tt.item))
		})
	}
}

func TestCompile_TimeZone(t *testing.T) {
	t.Parallel()

	// 2024-03-15 23:30 in UTC is already the 16th in Paris (UTC+1).
	paris := time.FixedZone("CET", 3600)
	now := time.Date(2024, time.March, 15, 12, 0, 0, 0, paris)
	pred, err := Compile("modified=2024-03-16", testFields, now)
	require.NoError(t, err)

	assert.True(t, pred(item{modified: time.Date(2024, time.March, 15, 23, 30, 0, 0, time.UTC)}))
	assert.False(t, pred(item{modified: time.Date(2024, time.March, 16, 23, 30, 0, 0, time.UTC)}))
}

func TestCompile_Combinations(t *testing.T) {
	t.Parallel()

	txt := item{name: "a.txt", ext: "txt", size: 10}
	bigTxt := item{name: "b.txt", ext: "txt", size: 5000}
	bigMd := item{name: "c.md", ext: "md", size: 5000}

	tests := []struct {
		src  string
		item item
		want bool
	}{
		{"ext=txt && size>1k", txt, false},
		{"ext=txt && size>1k", bigTxt, true},
		{"ext=txt and size>1k", bigTxt, true},
		{"ext=txt AND size>1k", bigTxt, true},
		{"ext=txt&&size>1k", bigTxt, true},
		{"ext=txt || size>1k", bigMd, true},
		{"ext=txt or size>1k", txt, true},
		{"ext=txt||size>1k", bigMd, true},
		{"!ext=txt", bigMd, true},
		{"not ext=txt", bigTxt, false},
		{"!(ext=txt)", bigMd, true},
		{"not (ext=txt and size>1k)", txt, true},
		{"ext=md || ext=txt && size>1k", txt, false},
		{"(ext=md || ext=txt) && size>1k", bigTxt, true},
		{"(ext=md || ext=txt) && size>1k", txt, false},
		{"(ext=md)and(size>1k)", bigMd, true},
		{"!!ext=md", bigMd, true},
		{" ext=md ", bigMd, true},
		{"name~/a|b/ && ext=txt", bigTxt, true},
		{"name~/a(b|c)/", item{name: "ac"}, true},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, match(t, tt.src, tt.item))
		})
	}
}

func TestCompile_Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		src     string
		message string
	}{
		{"", "expected a field name"},
		{"   ", "expected a field name"},
		{"color=red", `unknown field "color" (available: #files, ext, files, modified, name, size)`},
		{"ext", `expected an operator`},
		{"ext=", "expected a value"},
		{"ext= && size>1", "expected a value"},
		{"ext=txt &&", "expected a field name"},
		{"ext=txt size>1", `unexpected "size>1"`},
		{"(ext=txt", "missing closing parenthesis"},
		{"ext=txt)", `unexpected ")"`},
		{"name~/abc", "missing closing /"},
		{"name='abc", "missing closing '"},
		{"name~/(/", "invalid regex"},
		{"name~/a/x", `unknown regex flag 'x'`},
		{"name=/a/", "needs the operator ~ or !~"},
		{"name<a", "does not apply to the text field"},
		{"size<abc", `invalid size "abc"`},
		{"size<1zb", `unknown size unit "zb"`},
		{"size<99999999999999999999", "too large"},
		{"size<-1", `invalid size "-1"`},
		{"size~1", "only applies to text fields"},
		{"size=/1/", "only applies to text fields"},
		{"files<x", `invalid number "x"`},
		{"modified>yesterday", `invalid date "yesterday"`},
		{"modified>2024-13-01", "invalid date"},
		{"modified>now-7x", "invalid duration"},
		{"modified>now-", "invalid date"},
	}

	for _, tt := range tests {
		t.Run(tt.src, func(t *testing.T) {
			t.Parallel()

			_, err := Compile(tt.src, testFields, testNow)
			require.Error(t, err)
			assert.Contains(t, err.Error(), tt.message)

			var syntaxErr *SyntaxError
			require.ErrorAs(t, err, &syntaxErr)
			assert.Equal(t, tt.src, syntaxErr.Expr)
		})
	}
}

func TestSyntaxError_Position(t *testing.T) {
	t.Parallel()

	_, err := Compile("ext=txt && size<abc", testFields, testNow)

	var syntaxErr *SyntaxError
	require.ErrorAs(t, err, &syntaxErr)
	assert.Equal(t, 16, syntaxErr.Pos)
	assert.Contains(t, err.Error(), "(at position 17)")
}

func TestParseSize(t *testing.T) {
	t.Parallel()

	tests := map[string]int64{
		"0":      0,
		"1":      1,
		"1b":     1,
		"1K":     1024,
		"1kb":    1024,
		"1KiB":   1024,
		"1.5k":   1536,
		"1m":     1 << 20,
		"2G":     2 << 30,
		"1t":     1 << 40,
		"1p":     1 << 50,
		"0.5Mb":  1 << 19,
		"10 MB":  10 << 20,
		" 3k ":   3072,
		"1.0001": 1,
	}

	for in, want := range tests {
		got, err := parseSize(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got, in)
	}
}

func TestParseDuration(t *testing.T) {
	t.Parallel()

	days, rest, err := parseDuration("1w2d3h4m5s")
	require.NoError(t, err)
	assert.Equal(t, 9, days)
	assert.Equal(t, 3*time.Hour+4*time.Minute+5*time.Second, rest)

	days, rest, err = parseDuration(" 2 d ")
	require.NoError(t, err)
	assert.Equal(t, 2, days)
	assert.Zero(t, rest)

	for _, bad := range []string{"d", "5", "5x", "1d2", "-1d", "99999999999d"} {
		_, _, err = parseDuration(bad)
		assert.Error(t, err, bad)
	}
}

func TestRelativeTime_KeepsCalendarDays(t *testing.T) {
	t.Parallel()

	// Around the clock change of 2024-03-31 in Paris, a day is 23 hours long.
	paris, err := time.LoadLocation("Europe/Paris")
	if err != nil {
		t.Skip("time zone database not available")
	}
	now := time.Date(2024, time.March, 31, 12, 0, 0, 0, paris)

	got, _, err := parseTime("now-1d", now)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, time.March, 30, 12, 0, 0, 0, paris), got)

	got, _, err = parseTime("today", now)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2024, time.March, 31, 0, 0, 0, 0, paris), got)
}
