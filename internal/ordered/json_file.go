package ordered

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
)

// ErrJSON marks a document that is not readable JSON.
var ErrJSON = errors.New("json")

// JSONError is a document that is not readable JSON: Detail says why, with no
// prefix, for a person, and Line where, 0 when the whole document is meant.
// Detail holds no key and no value of the document.
type JSONError struct {
	Line   int
	Detail string
	err    error
}

func (e *JSONError) Error() string {
	if e.Line == 0 {
		return ErrJSON.Error() + ": " + e.Detail
	}
	return fmt.Sprintf("%s: line %d: %s", ErrJSON.Error(), e.Line, e.Detail)
}

// Is makes a JSONError match ErrJSON.
func (e *JSONError) Is(target error) bool { return target == ErrJSON }

// Unwrap is the parser's own error under it, if any.
func (e *JSONError) Unwrap() error { return e.err }

// ParseJSONFile reads the one JSON value in data (RFC 8259), a file a person
// writes, into the values ParseYAML gives: a *Map with the line of each key and
// every key written twice, a list, a string, a bool, nil, an int64 for a number
// written whole and a float64 for any other. Nothing but white space may stand
// round the value: no comment, no second value, no byte order mark. An empty
// document is refused, and so are a number out of range and nesting deeper than
// maxDepth. ParseJSON, for a file gragas writes, refuses a key written twice
// itself; here the caller does, naming both lines.
func ParseJSONFile(data []byte) (any, error) {
	if err := utf8Only(data); err != nil {
		if s, ok := errors.AsType[*SyntaxError](err); ok {
			return nil, &JSONError{Detail: s.Detail}
		}
		return nil, err
	}
	if bytes.HasPrefix(data, []byte("\xEF\xBB\xBF")) {
		return nil, &JSONError{Line: 1, Detail: "a byte order mark stands before the document; save it as UTF-8 without one"}
	}
	r := &jsonReader{data: data, line: 1, d: jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true))}
	t, err := r.next()
	if errors.Is(err, io.EOF) {
		return nil, &JSONError{Detail: "the document is empty"}
	}
	if err != nil {
		return nil, err
	}
	v, err := r.value(t, 0)
	if err != nil {
		return nil, err
	}
	switch _, err := r.next(); {
	case errors.Is(err, io.EOF):
		return v, nil
	case err != nil:
		return nil, err
	}
	return nil, r.refuse("more stands after the end of the document")
}

// jsonReader reads the tokens of data, and holds the line of the last one.
type jsonReader struct {
	d    *jsontext.Decoder
	data []byte
	// read is how much of data line has counted.
	read int64
	line int
}

// next is the next token, io.EOF at the end of the document. No token holds a
// line break, so the line it ends on is the line it is written on.
func (r *jsonReader) next() (jsontext.Token, error) {
	t, err := r.d.ReadToken()
	if err == nil {
		r.to(r.d.InputOffset())
		return t, nil
	}
	if s, ok := errors.AsType[*jsontext.SyntacticError](err); ok {
		r.to(s.ByteOffset)
		if errors.Is(s.Err, io.ErrUnexpectedEOF) {
			return t, &JSONError{Line: r.line, Detail: "the document ends before it is whole", err: s.Err}
		}
		// Err alone: the error's own text names the place by its keys.
		return t, &JSONError{Line: r.line, Detail: s.Err.Error(), err: s.Err}
	}
	if errors.Is(err, io.EOF) {
		return t, io.EOF
	}
	return t, &JSONError{Line: r.line, Detail: "the document ends before it is whole", err: err}
}

// to counts the lines up to the byte at offset.
func (r *jsonReader) to(offset int64) {
	offset = min(offset, int64(len(r.data)))
	if offset > r.read {
		r.line += bytes.Count(r.data[r.read:offset], []byte("\n"))
		r.read = offset
	}
}

func (r *jsonReader) refuse(detail string) error { return &JSONError{Line: r.line, Detail: detail} }

// value is the value that starts with t.
func (r *jsonReader) value(t jsontext.Token, depth int) (any, error) {
	if depth > maxDepth {
		return nil, r.refuse("nesting deeper than " + strconv.Itoa(maxDepth))
	}
	switch t.Kind() {
	case jsontext.KindBeginObject:
		return r.object(depth)
	case jsontext.KindBeginArray:
		return r.array(depth)
	case jsontext.KindString:
		return t.String(), nil
	case jsontext.KindNumber:
		return r.number(t.String())
	case jsontext.KindTrue, jsontext.KindFalse:
		return t.Bool(), nil
	default:
		return nil, nil
	}
}

func (r *jsonReader) object(depth int) (any, error) {
	m := NewMap(r.line)
	for {
		t, err := r.next()
		if err != nil {
			return nil, err
		}
		if t.Kind() == jsontext.KindEndObject {
			return m, nil
		}
		key, line := t.String(), r.line
		if t, err = r.next(); err != nil {
			return nil, err
		}
		v, err := r.value(t, depth+1)
		if err != nil {
			return nil, err
		}
		if first, again := m.keyLines[key]; again {
			m.repeats = append(m.repeats, Repeat{Key: key, First: first, Again: line})
		}
		m.Set(key, v, line)
	}
}

func (r *jsonReader) array(depth int) (any, error) {
	out := []any{}
	for {
		t, err := r.next()
		if err != nil {
			return nil, err
		}
		if t.Kind() == jsontext.KindEndArray {
			return out, nil
		}
		v, err := r.value(t, depth+1)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
}

// number is s, a number as JSON writes it. Its text is in no refusal.
func (r *jsonReader) number(s string) (any, error) {
	if !strings.ContainsAny(s, ".eE") {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, r.refuse("a whole number is out of range")
		}
		return n, nil
	}
	if canon.ExponentOut(s) != 0 {
		return nil, r.refuse("the exponent of a number is out of range")
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return nil, r.refuse("a number is out of range")
	}
	return f, nil
}
