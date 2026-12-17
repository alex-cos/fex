// Package expr compiles filter expressions such as
//
//	size>1Mb && (ext=txt || name~/^notes/i)
//
// into predicates over an item type chosen by the caller.
//
// Grammar:
//
//	expr  = and { ("||" | "or") and }
//	and   = unary { ("&&" | "and") unary }
//	unary = ("!" | "not") unary | "(" expr ")" | field op value
//	op    = "=" | "==" | "!=" | "<" | "<=" | ">" | ">=" | "~" | "!~"
//	value = /regex/[i] | 'text' | "text" | bare
//
// A bare value ends at a space, a parenthesis, '&' or '|'. Quote or use a
// /regex/ literal for values containing them.
package expr

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// Kind is the type of a field, which tells how a value is read and compared.
type Kind int

const (
	// KindString is a text field. It supports =, !=, ~ and !~.
	KindString Kind = iota
	// KindSize is a number of bytes, written with an optional unit (1.5Mb).
	KindSize
	// KindInt is a plain integer.
	KindInt
	// KindTime is a date: 2024-01-31, "2024-01-31 15:04", now-7d, today...
	KindTime
)

// Field tells how to read one field of an item of type T. Only the accessor
// matching Kind is used: Str for KindString, Num for KindSize and KindInt,
// Time for KindTime.
type Field[T any] struct {
	Kind Kind
	Str  func(T) string
	Num  func(T) int64
	Time func(T) time.Time
	// Norm, when set, is applied to both sides of = and !=. It is typically
	// strings.ToLower, to compare without case.
	Norm func(string) string
}

// SyntaxError reports an invalid expression.
type SyntaxError struct {
	Expr string
	// Pos is the offset, in bytes, of the problem in Expr.
	Pos int
	Msg string
}

// Error implements the error interface.
func (e *SyntaxError) Error() string {
	return fmt.Sprintf("invalid filter %q: %s (at position %d)", e.Expr, e.Msg, e.Pos+1)
}

// Compile turns src into a predicate. Field names are matched without case;
// two names may share a Field to be aliases. now is the reference of the
// relative dates (now-7d, today).
func Compile[T any](src string, fields map[string]Field[T], now time.Time) (func(T) bool, error) {
	p := &parser[T]{src: src, fields: fields, now: now}

	pred, err := p.parseOr()
	if err != nil {
		return nil, err
	}

	p.skipSpaces()
	if p.pos < len(p.src) {
		return nil, p.fail(p.pos, "unexpected %q", p.src[p.pos:])
	}

	return pred, nil
}

type parser[T any] struct {
	src    string
	pos    int
	fields map[string]Field[T]
	now    time.Time
}

func (p *parser[T]) fail(pos int, format string, args ...any) error {
	return &SyntaxError{Expr: p.src, Pos: pos, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser[T]) skipSpaces() {
	for p.pos < len(p.src) && isSpace(p.src[p.pos]) {
		p.pos++
	}
}

// accept consumes the symbol sym or the word word, whichever comes next.
// A word must not be followed by more identifier characters.
func (p *parser[T]) accept(sym, word string) bool {
	p.skipSpaces()
	rest := p.src[p.pos:]

	if strings.HasPrefix(rest, sym) {
		p.pos += len(sym)
		return true
	}

	if word != "" && len(rest) >= len(word) && strings.EqualFold(rest[:len(word)], word) &&
		(len(rest) == len(word) || !isIdent(rest[len(word)])) {
		p.pos += len(word)
		return true
	}

	return false
}

func (p *parser[T]) parseOr() (func(T) bool, error) {
	left, err := p.parseAnd()
	if err != nil {
		return nil, err
	}

	for p.accept("||", "or") {
		right, err := p.parseAnd()
		if err != nil {
			return nil, err
		}
		l, r := left, right
		left = func(v T) bool { return l(v) || r(v) }
	}

	return left, nil
}

func (p *parser[T]) parseAnd() (func(T) bool, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}

	for p.accept("&&", "and") {
		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}
		l, r := left, right
		left = func(v T) bool { return l(v) && r(v) }
	}

	return left, nil
}

func (p *parser[T]) parseUnary() (func(T) bool, error) {
	if p.accept("!", "not") {
		inner, err := p.parseUnary()
		if err != nil {
			return nil, err
		}

		return func(v T) bool { return !inner(v) }, nil
	}

	if p.accept("(", "") {
		inner, err := p.parseOr()
		if err != nil {
			return nil, err
		}
		if !p.accept(")", "") {
			return nil, p.fail(p.pos, "missing closing parenthesis")
		}

		return inner, nil
	}

	return p.parseCondition()
}

func (p *parser[T]) parseCondition() (func(T) bool, error) {
	p.skipSpaces()

	start := p.pos
	for p.pos < len(p.src) && isIdent(p.src[p.pos]) {
		p.pos++
	}
	if start == p.pos {
		return nil, p.fail(p.pos, "expected a field name")
	}

	name := strings.ToLower(p.src[start:p.pos])
	field, ok := p.fields[name]
	if !ok {
		return nil, p.fail(start, "unknown field %q (available: %s)",
			p.src[start:p.pos], strings.Join(slices.Sorted(maps.Keys(p.fields)), ", "))
	}

	p.skipSpaces()
	opPos := p.pos
	op := p.readOperator()
	if op == "" {
		return nil, p.fail(opPos, "expected an operator (=, !=, <, <=, >, >=, ~, !~) after %q", name)
	}

	p.skipSpaces()
	val, err := p.readValue()
	if err != nil {
		return nil, err
	}

	pred, err := p.build(name, field, op, val)
	if err != nil {
		return nil, p.fail(val.pos, "%s", err)
	}

	return pred, nil
}

// operators lists the operators, the longest first so that "<=" wins over "<".
var operators = []string{"!=", "!~", "<=", ">=", "==", "=", "<", ">", "~"}

func (p *parser[T]) readOperator() string {
	rest := p.src[p.pos:]
	for _, op := range operators {
		if strings.HasPrefix(rest, op) {
			p.pos += len(op)
			return op
		}
	}

	return ""
}

func isSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

// isIdent tells whether c can be part of a field name or a keyword. '#' is
// accepted so that the names of the columns (#files) can be used as is.
func isIdent(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '#'
}
