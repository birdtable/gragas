package canon

import (
	"encoding/json/jsontext"
	"errors"
	"io"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Decode reads b, JSON that anyone may have written, as one value. It reads
// RFC 8259 JSON with white space anywhere it allows and keys in any order,
// and refuses what two readers could read two ways or a reader could not
// hold:
//
//   - anything but one value with only white space around it, a byte order
//     mark included (BadSyntax);
//   - bytes that are not UTF-8, and an escape naming half a surrogate pair
//     (BadUTF8);
//   - an object that names one key twice (DuplicateKey);
//   - a number whose magnitude is past MaxSafe, too large for a binary64
//     included (TooLarge), and one other than zero too small for a binary64,
//     which would read as 0 (Underflow);
//   - arrays and objects nested deeper than MaxDepth (TooDeep).
//
// A number reads as RFC 8785 reads it, as the binary64 nearest to it. A whole
// one is an Int and any other a Float, whatever its spelling: 1, 1.0 and 1e0
// are all Int(1), and -0 is Int(0). An empty array or object is a non-nil
// empty Array or Object. The *Error's Offset is where in b Decode stopped.
func Decode(b []byte) (Value, error) {
	d := decoder{b: b, text: jsontext.NewDecoder(strings.NewReader(string(b)))}
	t, err := d.read()
	if err != nil {
		return nil, err
	}
	v, err := d.value(t)
	if err != nil {
		return nil, err
	}
	if at := d.space(int(d.text.InputOffset())); at < len(b) {
		return nil, &Error{Kind: BadSyntax, Offset: at, Detail: "something after the value"}
	}
	return v, nil
}

// decoder reads b's tokens through jsontext, which holds the grammar, the
// UTF-8 and the one use of each key, and holds canon's own limits.
type decoder struct {
	b    []byte
	text *jsontext.Decoder
}

// space is the first place from i on that is no white space.
func (d *decoder) space(i int) int {
	for i < len(d.b) && strings.IndexByte(" \t\r\n", d.b[i]) >= 0 {
		i++
	}
	return i
}

// read reads one token.
func (d *decoder) read() (jsontext.Token, error) {
	// at is where the token starts, behind the comma or colon before it.
	at := d.space(int(d.text.InputOffset()))
	if at < len(d.b) && (d.b[at] == ',' || d.b[at] == ':') {
		at = d.space(at + 1)
	}
	t, err := d.text.ReadToken()
	if err != nil {
		return t, d.refusal(err, at)
	}
	return t, nil
}

// refusal is jsontext's error as canon's, for the token that starts at at.
func (d *decoder) refusal(err error, at int) *Error {
	said, ok := errors.AsType[*jsontext.SyntacticError](err)
	if !ok {
		// io.EOF, the one other error reading a slice gives: there is no value.
		return &Error{Kind: BadSyntax, Offset: len(d.b), Detail: "the input holds no value"}
	}
	off, detail := int(said.ByteOffset), said.Err.Error()
	if errors.Is(said.Err, jsontext.ErrDuplicateName) {
		return &Error{Kind: DuplicateKey, Offset: off, Detail: strconv.Quote(said.JSONPointer.LastToken()) + " twice"}
	}
	var first byte
	if at < len(d.b) {
		first = d.b[at]
	}
	kind, n := d.text.StackIndex(d.text.StackDepth())
	switch {
	case n > 0 && (first == ']' || first == '}') && d.b[off] == ',':
		off = at // a comma before the end is refused at the end
	case off < at:
		// The comma or colon before the token is what is refused.
	case kind == '{' && n%2 == 0 && first != '"':
		off = at // what is no key is refused where it starts
	case first == 't' || first == 'f' || first == 'n':
		off = at // a word is refused where it starts
	case errors.Is(said.Err, io.ErrUnexpectedEOF) && (first == '-' || first >= '0' && first <= '9'):
		off = len(d.b)
	case first == '"':
		return d.textRefusal(off, detail)
	}
	return &Error{Kind: BadSyntax, Offset: off, Detail: detail}
}

// textRefusal tells a string that is not UTF-8, by a byte or by half a
// surrogate pair, from one that breaks JSON's grammar.
func (d *decoder) textRefusal(off int, detail string) *Error {
	rest := d.b[min(off, len(d.b)):]
	kind := BadSyntax
	if r, n := utf8.DecodeRune(rest); r == utf8.RuneError && n == 1 {
		kind = BadUTF8
	}
	if u, ok := escaped(rest); ok && u >= 0xd800 && u <= 0xdfff {
		kind = BadUTF8
		// A first half before an escape that cannot be read is refused at
		// that escape, as any such escape is.
		if next := rest[6:]; u < 0xdc00 && strings.HasPrefix(string(next), `\u`) {
			if _, ok := escaped(next); !ok {
				kind, off = BadSyntax, off+6
			}
		}
	}
	return &Error{Kind: kind, Offset: off, Detail: detail}
}

// escaped is the code unit of the \uXXXX escape b starts with.
func escaped(b []byte) (uint64, bool) {
	if len(b) < 6 || b[0] != '\\' || b[1] != 'u' {
		return 0, false
	}
	u, err := strconv.ParseUint(string(b[2:6]), 16, 16)
	return u, err == nil
}

// value is the value t starts.
func (d *decoder) value(t jsontext.Token) (Value, error) {
	switch t.Kind() {
	case '{', '[':
		if d.text.StackDepth() > MaxDepth {
			return nil, &Error{Kind: TooDeep, Offset: int(d.text.InputOffset()) - 1, Detail: "more than " + strconv.Itoa(MaxDepth) + " levels"}
		}
		if t.Kind() == '{' {
			return d.object()
		}
		return d.array()
	case '"':
		return String(t.String()), nil
	case '0':
		return d.number(t.String())
	case 't':
		return Bool(true), nil
	case 'f':
		return Bool(false), nil
	default:
		return Null{}, nil
	}
}

func (d *decoder) object() (Value, error) {
	o := Object{}
	for {
		t, err := d.read()
		if err != nil {
			return nil, err
		}
		if t.Kind() == '}' {
			return o, nil
		}
		k := t.String() // t holds only until the next read
		if t, err = d.read(); err != nil {
			return nil, err
		}
		if o[k], err = d.value(t); err != nil {
			return nil, err
		}
	}
}

func (d *decoder) array() (Value, error) {
	a := Array{}
	for {
		t, err := d.read()
		if err != nil {
			return nil, err
		}
		if t.Kind() == ']' {
			return a, nil
		}
		v, err := d.value(t)
		if err != nil {
			return nil, err
		}
		a = append(a, v)
	}
}

// number is lit, a number in JSON's grammar that ends where jsontext is.
func (d *decoder) number(lit string) (Value, error) {
	start := int(d.text.InputOffset()) - len(lit)
	mantissa := len(lit) // the end of the digits before any exponent
	if e := strings.IndexAny(lit, "eE"); e >= 0 {
		mantissa = e
	}
	f, err := strconv.ParseFloat(lit, 64)
	past := ExponentOut(lit)
	switch {
	case past < 0:
		return nil, &Error{Kind: Underflow, Offset: start, Detail: "the exponent is out of range"}
	case past > 0:
		return nil, &Error{Kind: TooLarge, Offset: start, Detail: "the exponent is out of range"}
	case err != nil || math.Abs(f) > MaxSafe:
		// err is ErrRange alone here, a magnitude past a binary64's.
		return nil, &Error{Kind: TooLarge, Offset: start, Detail: lit + " is past 2^53 - 1, so a reader would round it"}
	case f == 0 && strings.ContainsAny(lit[:mantissa], "123456789"):
		return nil, &Error{Kind: Underflow, Offset: start, Detail: lit + " is too small for a binary64, so a reader would read 0"}
	case f == math.Trunc(f):
		return Int(int64(f)), nil
	}
	return Float(f), nil
}
