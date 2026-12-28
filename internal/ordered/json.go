package ordered

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
)

// jsonDoc is one JSON text as it is read: objects keep their members' order and
// each member's line, a whole number is an int64.
type jsonDoc struct {
	data []byte
	d    *jsontext.Decoder
	// at is the offset the lines are counted to, line the line there.
	at, line int
}

// ErrAfterValue is text after the one JSON value.
var ErrAfterValue = errors.New("text after the JSON value")

// ErrDuplicateName is an object that names a member twice.
var ErrDuplicateName = jsontext.ErrDuplicateName

// ParseJSON reads data as one JSON value in any layout. A member named twice
// and a string that is not UTF-8 are refused, as jsontext refuses them. The
// line answered with an error is the line the decoder stopped on.
func ParseJSON(data []byte) (any, int, error) {
	r := &jsonDoc{data: data, d: jsontext.NewDecoder(bytes.NewReader(data)), line: 1}
	v, err := r.value()
	if err != nil {
		return nil, r.nextLine(), err
	}
	// read before the decoder moves
	after := r.nextLine()
	if _, err := r.d.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, after, ErrAfterValue
	}
	return v, 0, nil
}

// nextLine is the line of the next token's first byte, where the text after the
// last one goes wrong.
func (r *jsonDoc) nextLine() int {
	rest := bytes.TrimLeft(r.data[r.d.InputOffset():], " \t\r\n,:")
	return 1 + bytes.Count(r.data[:len(r.data)-len(rest)], []byte("\n"))
}

// lineNow is the line the decoder has read to.
func (r *jsonDoc) lineNow() int {
	to := int(r.d.InputOffset())
	r.line += bytes.Count(r.data[r.at:to], []byte("\n"))
	r.at = to
	return r.line
}

func (r *jsonDoc) value() (any, error) {
	t, err := r.d.ReadToken()
	if err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	switch t.Kind() {
	case '{':
		return r.object()
	case '[':
		return r.list()
	case '"':
		return t.String(), nil
	case '0':
		if n, err := t.Int(); err == nil {
			return n, nil
		}
		f, err := t.Float()
		if err != nil {
			return nil, fmt.Errorf("%w", err)
		}
		return f, nil
	case 't', 'f':
		return t.Bool(), nil
	case 'n', '}', ']', 0:
		// a null is nil; an end or a broken token never comes without an error
	}
	return nil, nil
}

func (r *jsonDoc) object() (any, error) {
	m := NewMap(r.lineNow())
	for r.d.PeekKind() != '}' {
		t, err := r.d.ReadToken()
		if err != nil {
			return nil, fmt.Errorf("%w", err)
		}
		name, line := t.String(), r.lineNow()
		v, err := r.value()
		if err != nil {
			return nil, err
		}
		m.Set(name, v, line)
	}
	if _, err := r.d.ReadToken(); err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return m, nil
}

func (r *jsonDoc) list() (any, error) {
	l := []any{}
	for r.d.PeekKind() != ']' {
		v, err := r.value()
		if err != nil {
			return nil, err
		}
		l = append(l, v)
	}
	if _, err := r.d.ReadToken(); err != nil {
		return nil, fmt.Errorf("%w", err)
	}
	return l, nil
}
