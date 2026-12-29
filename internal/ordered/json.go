package ordered

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
)

// ErrAfterValue is text after the one JSON value.
var ErrAfterValue = errors.New("text after the JSON value")

// ErrDuplicateName is an object that names a member twice.
var ErrDuplicateName = jsontext.ErrDuplicateName

// ParseJSON reads one JSON document into the values of this package, keys in
// their order and with their lines, for a file that is JSON by its name. It
// takes what ParseJSONFile takes, but for three things: a key written twice in one
// object is refused here, a byte order mark inside a string is read as any other
// character, and a document of white space alone is nil. Each
// refusal is a SyntaxError that names the line and does not call the document
// YAML; one of text after the value matches ErrAfterValue, and one of a key
// written twice ErrDuplicateName.
func ParseJSON(data []byte) (any, error) {
	if len(bytes.Trim(data, jsonSpace)) == 0 {
		return nil, nil
	}
	v, err := readJSON(data, true)
	if e, ok := errors.AsType[*JSONError](err); ok {
		err = e.syntax()
	}
	if bad, ok := errors.AsType[*SyntaxError](err); ok {
		bad.json = true
	}
	return v, err
}

// syntax is e as a SyntaxError. A refusal of the parser's own says that the
// document is not JSON; any other says what is wrong with it.
func (e *JSONError) syntax() error {
	switch {
	case errors.Is(e.err, ErrAfterValue):
		return ofKind(syntaxAt(e.Line, "something follows the document"), ErrAfterValue)
	case e.err != nil:
		return syntaxAt(e.Line, "not JSON: %w", errors.New(e.Detail))
	}
	return syntaxAt(e.Line, "%w", errors.New(e.Detail))
}

// ofKind is err, a SyntaxError, as one that matches kind too.
func ofKind(err, kind error) error {
	if bad, ok := errors.AsType[*SyntaxError](err); ok {
		bad.kind = kind
	}
	return err
}

// writtenAgain is the refusal of key, written at line and at first before it.
func writtenAgain(key string, line, first int) error {
	return ofKind(syntaxAt(line, "the key %s is written again, first at line %d", docWord(key), first), ErrDuplicateName)
}
