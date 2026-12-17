package expr

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// value is the right-hand side of a condition.
type value struct {
	text string
	// regex is true for a /regex/ literal, whose flags are in flags.
	regex bool
	flags string
	// pos is the offset of the value in the expression.
	pos int
}

// readValue reads a /regex/ literal, a quoted text or a bare word.
func (p *parser[T]) readValue() (value, error) {
	val := value{pos: p.pos}
	if p.pos >= len(p.src) {
		return val, p.fail(p.pos, "expected a value")
	}

	switch c := p.src[p.pos]; c {
	case '/':
		text, err := p.readDelimited('/')
		if err != nil {
			return val, err
		}
		val.text, val.regex = strings.ReplaceAll(text, `\/`, "/"), true

		start := p.pos
		for p.pos < len(p.src) && p.src[p.pos] >= 'a' && p.src[p.pos] <= 'z' {
			p.pos++
		}
		val.flags = p.src[start:p.pos]
	case '\'', '"':
		text, err := p.readDelimited(c)
		if err != nil {
			return val, err
		}
		val.text = strings.ReplaceAll(text, `\`+string(c), string(c))
	default:
		start := p.pos
		for p.pos < len(p.src) && !isSpace(p.src[p.pos]) && !strings.ContainsRune(")&|", rune(p.src[p.pos])) {
			p.pos++
		}
		if start == p.pos {
			return val, p.fail(p.pos, "expected a value")
		}
		val.text = p.src[start:p.pos]
	}

	return val, nil
}

// readDelimited reads from the opening delimiter at the current position up
// to the next closing one, which a backslash can escape. It returns what is
// between them, escapes untouched.
func (p *parser[T]) readDelimited(delim byte) (string, error) {
	open := p.pos
	p.pos++

	for start := p.pos; p.pos < len(p.src); p.pos++ {
		switch p.src[p.pos] {
		case '\\':
			p.pos++
		case delim:
			text := p.src[start:p.pos]
			p.pos++

			return text, nil
		}
	}

	return "", p.fail(open, "missing closing %c", delim)
}

// build makes the predicate of one condition.
func (p *parser[T]) build(name string, field Field[T], op string, val value) (func(T) bool, error) {
	if field.Kind == KindString {
		return buildString(name, field, op, val)
	}

	if val.regex {
		return nil, fmt.Errorf("a /regex/ only applies to text fields, not to %q", name)
	}
	if op == "~" || op == "!~" {
		return nil, fmt.Errorf("operator %s only applies to text fields, not to %q", op, name)
	}

	order := orderTest(op)

	switch field.Kind {
	case KindSize:
		n, err := parseSize(val.text)
		if err != nil {
			return nil, err
		}

		return func(v T) bool { return order(cmp.Compare(field.Num(v), n)) }, nil
	case KindInt:
		n, err := strconv.ParseInt(val.text, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("invalid number %q", val.text)
		}

		return func(v T) bool { return order(cmp.Compare(field.Num(v), n)) }, nil
	case KindTime:
		return buildTime(p.now, field, order, val.text)
	case KindString:
		// Handled above.
	}

	return nil, fmt.Errorf("unsupported kind of field %q", name)
}

// orderTest returns the test of an operator over the result of a comparison.
// op is one of the operators, "~" and "!~" excepted.
func orderTest(op string) func(int) bool {
	switch op {
	case "!=":
		return func(c int) bool { return c != 0 }
	case "<":
		return func(c int) bool { return c < 0 }
	case "<=":
		return func(c int) bool { return c <= 0 }
	case ">":
		return func(c int) bool { return c > 0 }
	case ">=":
		return func(c int) bool { return c >= 0 }
	default:
		return func(c int) bool { return c == 0 }
	}
}

func buildString[T any](name string, field Field[T], op string, val value) (func(T) bool, error) {
	switch op {
	case "~", "!~":
		re, err := compileRegex(val)
		if err != nil {
			return nil, err
		}
		negate := op == "!~"

		return func(v T) bool { return re.MatchString(field.Str(v)) != negate }, nil
	case "=", "==", "!=":
		if val.regex {
			return nil, errors.New("a /regex/ needs the operator ~ or !~")
		}
		norm := field.Norm
		if norm == nil {
			norm = func(s string) string { return s }
		}
		want := norm(val.text)
		negate := op == "!="

		return func(v T) bool { return (norm(field.Str(v)) == want) != negate }, nil
	default:
		return nil, fmt.Errorf("operator %s does not apply to the text field %q", op, name)
	}
}

func compileRegex(val value) (*regexp.Regexp, error) {
	pattern := val.text

	for _, flag := range val.flags {
		if flag != 'i' {
			return nil, fmt.Errorf("unknown regex flag %q (only i is supported)", flag)
		}
	}
	if val.flags != "" {
		pattern = "(?i)" + pattern
	}

	re, err := regexp.Compile(pattern)
	if err != nil {
		return nil, fmt.Errorf("invalid regex: %w", err)
	}

	return re, nil
}

// sizeUnits maps a unit, in lower case, to its number of bytes. The units are
// binary, as in files.FormatSize.
var sizeUnits = map[string]float64{
	"": 1, "b": 1,
	"k": 1 << 10, "kb": 1 << 10, "kib": 1 << 10,
	"m": 1 << 20, "mb": 1 << 20, "mib": 1 << 20,
	"g": 1 << 30, "gb": 1 << 30, "gib": 1 << 30,
	"t": 1 << 40, "tb": 1 << 40, "tib": 1 << 40,
	"p": 1 << 50, "pb": 1 << 50, "pib": 1 << 50,
}

var sizeRe = regexp.MustCompile(`^(\d+(?:\.\d+)?)\s*([a-zA-Z]*)$`)

// parseSize reads a size such as 512, 10k, 1.5Mb or 2GiB, in bytes.
func parseSize(s string) (int64, error) {
	m := sizeRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, fmt.Errorf("invalid size %q (examples: 512, 10k, 1.5Mb, 2GiB)", s)
	}

	unit, ok := sizeUnits[strings.ToLower(m[2])]
	if !ok {
		return 0, fmt.Errorf("unknown size unit %q in %q (use b, k, m, g, t or p, with an optional b or ib)", m[2], s)
	}

	n, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0, fmt.Errorf("invalid size %q", s)
	}

	bytes := math.Round(n * unit)
	if bytes >= math.MaxInt64 {
		return 0, fmt.Errorf("size %q is too large", s)
	}

	return int64(bytes), nil
}

// precision is how much of a date the user wrote. A file date is cut down to
// it before the comparison, so that modified=2024-01-31 means "that day".
type precision int

const (
	precExact precision = iota
	precSecond
	precMinute
	precDay
)

var dateLayouts = []struct {
	layout string
	prec   precision
}{
	{"2006-01-02", precDay},
	{"2006-01-02T15:04", precMinute},
	{"2006-01-02 15:04", precMinute},
	{"2006-01-02T15:04:05", precSecond},
	{"2006-01-02 15:04:05", precSecond},
	{time.RFC3339, precExact},
}

var (
	relativeRe = regexp.MustCompile(`^(now|today)\s*(?:([+-])\s*(.+))?$`)
	durationRe = regexp.MustCompile(`^\s*(\d+)\s*([smhdw])`)
)

// parseTime reads a date: an absolute one (2024-01-31, 2024-01-31 15:04,
// 2024-01-31T15:04:05, RFC 3339) or one relative to now: now, today (the
// start of the day), optionally followed by +/- and a duration such as 7d,
// 12h, 1w2d or 90m. Absolute dates without a zone are read in the zone of now.
func parseTime(s string, now time.Time) (time.Time, precision, error) {
	s = strings.TrimSpace(s)

	if m := relativeRe.FindStringSubmatch(strings.ToLower(s)); m != nil {
		t, err := relativeTime(m[1], m[2], m[3], now)

		return t, precExact, err
	}

	for _, l := range dateLayouts {
		if t, err := time.ParseInLocation(l.layout, s, now.Location()); err == nil {
			return t, l.prec, nil
		}
	}

	return time.Time{}, precExact, fmt.Errorf(
		"invalid date %q (examples: 2024-01-31, \"2024-01-31 15:04\", now-7d, today)", s)
}

func relativeTime(base, sign, offset string, now time.Time) (time.Time, error) {
	t := now
	if base == "today" {
		t = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	}
	if offset == "" {
		return t, nil
	}

	days, rest, err := parseDuration(offset)
	if err != nil {
		return time.Time{}, err
	}
	if sign == "-" {
		days, rest = -days, -rest
	}

	// Days move by calendar days, so that they stay days across a clock change.
	return t.AddDate(0, 0, days).Add(rest), nil
}

// parseDuration reads a sequence of numbers followed by a unit among s, m, h,
// d and w (1d12h), and splits it into whole days and the rest.
func parseDuration(s string) (int, time.Duration, error) {
	var (
		days int
		rest time.Duration
		rem  = strings.TrimSpace(s)
	)

	for rem != "" {
		m := durationRe.FindStringSubmatch(rem)
		if m == nil {
			return 0, 0, fmt.Errorf("invalid duration %q (examples: 90m, 12h, 7d, 2w)", s)
		}

		n, err := strconv.Atoi(m[1])
		if err != nil || n > math.MaxInt32 {
			return 0, 0, fmt.Errorf("duration %q is too large", s)
		}

		switch m[2] {
		case "w":
			days += 7 * n
		case "d":
			days += n
		case "h":
			rest += time.Duration(n) * time.Hour
		case "m":
			rest += time.Duration(n) * time.Minute
		case "s":
			rest += time.Duration(n) * time.Second
		}
		rem = rem[len(m[0]):]
	}

	return days, rest, nil
}

func buildTime[T any](now time.Time, field Field[T], order func(int) bool, text string) (func(T) bool, error) {
	want, prec, err := parseTime(text, now)
	if err != nil {
		return nil, err
	}
	loc := now.Location()

	return func(v T) bool {
		return order(truncate(field.Time(v), prec, loc).Compare(want))
	}, nil
}

// truncate cuts a date down to prec, in the zone loc.
func truncate(t time.Time, prec precision, loc *time.Location) time.Time {
	t = t.In(loc)

	switch prec {
	case precDay:
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, loc)
	case precMinute:
		return t.Truncate(time.Minute)
	case precSecond:
		return t.Truncate(time.Second)
	case precExact:
		return t
	}

	return t
}
