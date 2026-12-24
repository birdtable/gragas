package proof

import (
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/canon"
)

// The bounds the bytes show by themselves. How many runs there are, and what all of them weigh, is the opener's.
const (
	maxRunBytes    = 1 << 20
	maxOutputBytes = 16 << 20
	maxTotalBytes  = 64 << 20
	maxText        = 1 << 10
	maxEach        = 64
	maxItems       = 10_000
	maxList        = 20_000
)

// RecordRefusal is why a recorded run is not read, and the place. Error says Line, At and Why alone, which hold
// words of the form and never a word of a file. Name and Output are for a caller that says them through the masks.
type RecordRefusal struct {
	// Name is the name the caller gave the reader.
	Name string
	// Output is the name of the output, or of the file beside run.json, that is refused; empty elsewhere.
	Output string
	// Line is the record's line, from 1; 0 in run.json and for a file as a whole.
	Line int
	// At is the place in the object, "commands[0].exit"; empty for the file or the line as a whole.
	At  string
	Why string
}

func (r *RecordRefusal) Error() string {
	var at []string
	if r.Line > 0 {
		at = append(at, "line "+strconv.Itoa(r.Line))
	}
	if r.At != "" {
		at = append(at, r.At)
	}
	return strings.Join(append(at, r.Why), ": ")
}

// spot is where the reader stands.
type spot struct {
	name string
	line int
	at   string
}

func (p spot) refuse(why string) *RecordRefusal {
	return &RecordRefusal{Name: p.name, Line: p.line, At: p.at, Why: why}
}

// in is the place of a key below p.
func (p spot) in(key string) spot {
	if p.at != "" {
		key = p.at + "." + key
	}
	p.at = key
	return p
}

// nth is the place of an element of the list at p.
func (p spot) nth(i int) spot {
	p.at += "[" + strconv.Itoa(i) + "]"
	return p
}

// object reads b as one object. canon refuses a key twice, bytes that are not UTF-8 and anything after the value; a
// number written any other way than as plain digits is refused here, since canon reads 1.0 and 1e0 as 1.
func (p spot) object(b []byte) (canon.Object, error) {
	v, err := canon.Decode(b)
	if err != nil {
		if bad, ok := errors.AsType[*canon.Error](err); ok {
			return nil, p.refuse(bad.Kind.String() + " at byte " + strconv.Itoa(bad.Offset))
		}
		return nil, p.refuse("not read")
	}
	if at := unplainNumber(b); at >= 0 {
		return nil, p.refuse("a number that is not plain digits at byte " + strconv.Itoa(at))
	}
	o, ok := v.(canon.Object)
	if !ok {
		return nil, p.refuse("not an object")
	}
	return o, nil
}

// unplainNumber is where in b, which canon has read, a number stands that holds a sign, a point or an exponent; -1
// where none does.
func unplainNumber(b []byte) int {
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
		case c == '-' || (c >= '0' && c <= '9'):
			start := i
			for i+1 < len(b) && strings.IndexByte("+-.eE0123456789", b[i+1]) >= 0 {
				i++
			}
			if strings.Trim(string(b[start:i+1]), "0123456789") != "" {
				return start
			}
		}
	}
	return -1
}

// keys refuses a key that is not one of must and may, and a must that is missing.
func (p spot) keys(o canon.Object, must, may []string) error {
	found := 0
	for _, k := range must {
		if _, ok := o[k]; !ok {
			return p.in(k).refuse("missing")
		}
		found++
	}
	for _, k := range may {
		if _, ok := o[k]; ok {
			found++
		}
	}
	if found != len(o) {
		return p.refuse("an unknown key")
	}
	return nil
}

func (p spot) text(v canon.Value) (string, error) {
	s, ok := v.(canon.String)
	switch {
	case !ok:
		return "", p.refuse("not a text")
	case len(s) > maxText:
		return "", p.refuse("a text over 1 KiB")
	case strings.IndexFunc(string(s), unicode.IsControl) >= 0:
		return "", p.refuse("a control character")
	}
	return string(s), nil
}

// whole reads a whole number from 0 to 2^53-1; canon has refused a larger one.
func (p spot) whole(v canon.Value) (int64, error) {
	n, ok := v.(canon.Int)
	if !ok || n < 0 {
		return 0, p.refuse("not a whole number")
	}
	return int64(n), nil
}

func (p spot) flag(v canon.Value) (bool, error) {
	b, ok := v.(canon.Bool)
	if !ok {
		return false, p.refuse("not true or false")
	}
	return bool(b), nil
}

func (p spot) list(v canon.Value, most int) (canon.Array, error) {
	a, ok := v.(canon.Array)
	switch {
	case !ok:
		return nil, p.refuse("not a list")
	case len(a) > most:
		return nil, p.refuse("more than " + strconv.Itoa(most))
	}
	return a, nil
}

func (p spot) texts(v canon.Value, most int) ([]string, error) {
	a, err := p.list(v, most)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(a))
	for i, e := range a {
		if out[i], err = p.nth(i).text(e); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// hexID says whether s has the form of git's id of an object: 40 or 64 small hex digits.
func hexID(s string) bool {
	return (len(s) == 40 || len(s) == 64) && strings.Trim(s, "0123456789abcdef") == ""
}
