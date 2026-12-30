package project

import (
	"bytes"
	"errors"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/ordered"
)

// pinJSON is the one JSON value a pin's bytes hold, or the line it is refused
// at and why, without the line. A blank text is refused: nil is the value null
// alone. A key the refusal names is in quotes, for readError to judge, and one
// that may hold a secret is not in it.
func pinJSON(data []byte) (doc any, line int, err error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, 1, errors.New("it holds no JSON value")
	}
	doc, err = ordered.ParseJSON(data)
	if err == nil {
		return doc, 0, nil
	}
	bad, ok := errors.AsType[*ordered.SyntaxError](err)
	if !ok {
		return nil, 1, pinUnread{why: "it does not read as JSON", err: err}
	}
	why := bad.Detail
	if bad.Apart() {
		why = bad.Said(strconv.Quote)
	}
	why = strings.TrimPrefix(why, "line "+strconv.Itoa(bad.Line)+": ")
	return nil, bad.Line, pinUnread{why: readError{errors.New(why)}.String(), err: err}
}

// pinUnread is why a pin's text is no JSON value. It matches what the reader's
// own error matches and does not unwrap to it, since that one writes a key out
// as it was read.
type pinUnread struct {
	why string
	err error
}

func (e pinUnread) Error() string { return e.why }

func (e pinUnread) Is(target error) bool { return errors.Is(e.err, target) }
