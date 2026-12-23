package project

import (
	"errors"
	"fmt"
	"strconv"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/ordered"
)

// MaxToolFile is the most of a tool's own baseline file the engine reads, in
// bytes: a larger one is not counted, so no file grows the read or the parse
// past it.
const MaxToolFile = 8 << 20

// maxToolCount is the largest count a tool's file may hold: the largest a
// baseline's own count may be (fields.count), so the two always compare.
const maxToolCount = 1<<31 - 1

// errNotCounted is the cause of every refusal CountToolFile gives.
var errNotCounted = errors.New("the tool's baseline file cannot be counted")

// reached is one value a step reached, and where: a JSON pointer from the
// file's root, "" being the root itself.
type reached struct {
	v  any
	at string
}

// CountToolFile is the count the tool's own baseline file holds (spec S60),
// as the tool's adapter says to count it. data is the file's whole content,
// read as how's format: json by canon.Decode, yaml by ordered.ParseStrict, so
// a key written twice, an anchor, an alias or a tag is refused, never read one
// way of two. The file's entries are the values each's steps reach from the
// root: a key steps into that member of a mapping, and * into every member of
// a mapping or item of a list. With count, an entry adds the whole number of 0
// or more its keys reach from it; with none, an entry adds 1. An empty yaml
// document holds no entries. A step that finds no such member, a value of
// another shape, a number that is not a whole one of 0 or more, a sum past
// maxToolCount, or data past MaxToolFile is an error matching errNotCounted
// that names file, and the step and where it stood, and no count. It reads
// data alone: it runs nothing and writes nothing.
func CountToolFile(file string, data []byte, how plugin.ToolBaseline) (int, error) {
	if len(data) > MaxToolFile {
		return 0, fmt.Errorf("%w: %s holds %d bytes, past the %d the engine reads of a tool's baseline file", errNotCounted, file, len(data), MaxToolFile)
	}
	root, err := toolFileRoot(how.Format, data)
	if err != nil {
		return 0, fmt.Errorf("%w: %s, %w", errNotCounted, file, err)
	}
	if root == nil {
		return 0, nil
	}
	entries := []reached{{v: root}}
	for i, step := range how.Each {
		var next []reached
		for _, e := range entries {
			got, err := stepInto(e, step)
			if err != nil {
				return 0, fmt.Errorf("%w: %s: each step %d (%s), at %s: %w", errNotCounted, file, i, step, shownAt(e.at), err)
			}
			next = append(next, got...)
		}
		entries = next
	}
	total := 0
	for _, e := range entries {
		n, err := entryCount(e, how.Count)
		if err != nil {
			return 0, fmt.Errorf("%w: %s: the count of the entry at %s: %w", errNotCounted, file, shownAt(e.at), err)
		}
		if n > maxToolCount-total {
			return 0, fmt.Errorf("%w: %s: the count passes %d, the most a baseline counts", errNotCounted, file, maxToolCount)
		}
		total += n
	}
	return total, nil
}

// toolFileRoot is data parsed as format: nil for an empty yaml document.
func toolFileRoot(format plugin.BaselineFormat, data []byte) (any, error) {
	switch format {
	case plugin.BaselineFormatJSON:
		v, err := canon.Decode(data)
		if err != nil {
			// canon's detail can quote a key of the file, so it is not said
			if ce, ok := errors.AsType[*canon.Error](err); ok {
				err = &canon.Error{Kind: ce.Kind, Offset: ce.Offset}
			}
			return nil, fmt.Errorf("read as json: %w", err)
		}
		return v, nil
	case plugin.BaselineFormatYAML:
		v, err := ordered.ParseStrict(data)
		if err != nil {
			return nil, fmt.Errorf("read as yaml: %w", err)
		}
		return v, nil
	default:
		return nil, fmt.Errorf("read as %q, no format the engine reads", format)
	}
}

// stepInto is what step reaches from e: its member named step, or with *
// every member or item, in the file's order (a JSON object's in key order).
func stepInto(e reached, step string) ([]reached, error) {
	if step == "*" {
		return everyOf(e)
	}
	v, err := memberOf(e.v, step)
	if err != nil {
		return nil, err
	}
	return []reached{{v: v, at: e.at + "/" + step}}, nil
}

// everyOf is every member of the mapping or item of the list e holds.
func everyOf(e reached) ([]reached, error) {
	var out []reached
	switch x := e.v.(type) {
	case canon.Object:
		for _, k := range canon.SortedKeys(x) {
			out = append(out, reached{v: x[k], at: e.at + "/" + keyShown(k)})
		}
	case *ordered.Map:
		for _, k := range x.Keys() {
			v, _ := x.Get(k)
			out = append(out, reached{v: v, at: e.at + "/" + keyShown(k)})
		}
	case canon.Array:
		for i, v := range x {
			out = append(out, reached{v: v, at: e.at + "/" + strconv.Itoa(i)})
		}
	case []any:
		for i, v := range x {
			out = append(out, reached{v: v, at: e.at + "/" + strconv.Itoa(i)})
		}
	default:
		return nil, fmt.Errorf("* steps into a mapping or a list, and this is %s", shapeOf(e.v))
	}
	return out, nil
}

// memberOf is the member k of the mapping v.
func memberOf(v any, k string) (any, error) {
	var got any
	ok := false
	switch x := v.(type) {
	case canon.Object:
		got, ok = x[k]
	case *ordered.Map:
		got, ok = x.Get(k)
	default:
		return nil, fmt.Errorf("a key steps into a mapping, and this is %s", shapeOf(v))
	}
	if !ok {
		return nil, fmt.Errorf("the mapping has no member %s", k)
	}
	return got, nil
}

// entryCount is what e adds: 1 with no count keys, or the whole number they
// reach, 0 or more.
func entryCount(e reached, count []string) (int, error) {
	if len(count) == 0 {
		return 1, nil
	}
	v := e.v
	for _, k := range count {
		got, err := memberOf(v, k)
		if err != nil {
			return 0, fmt.Errorf("count key %s: %w", k, err)
		}
		v = got
	}
	var n int64
	switch x := v.(type) {
	case canon.Int:
		n = int64(x)
	case int64:
		n = x
	default:
		return 0, fmt.Errorf("a count is a whole number, and this is %s", shapeOf(v))
	}
	if n < 0 || n > maxToolCount {
		return 0, fmt.Errorf("a count is a whole number from 0 to %d, and this is %d", maxToolCount, n)
	}
	return int(n), nil
}

// shapeOf names the shape of v, never its text: what a file holds is shown
// by where it stands, not by what it says.
func shapeOf(v any) string {
	switch v.(type) {
	case canon.Object, *ordered.Map:
		return "a mapping"
	case canon.Array, []any:
		return "a list"
	case canon.String, string:
		return "a text"
	case canon.Int, int64:
		return "a whole number"
	case canon.Float, float64:
		return "a number that is not whole"
	case canon.Bool, bool:
		return "true or false"
	case canon.Null, nil:
		return "null"
	default:
		return "a value of no shape the engine counts"
	}
}

// keyShown is a key a file holds as a step of a pointer that is shown: a key
// of letters, digits, _, . and - as it is, and any other quoted, so no byte
// of the file reaches a terminal unescaped and no / or ~ reads as a step.
func keyShown(k string) string {
	if k == "" {
		return `""`
	}
	for _, r := range k {
		if !plainKeyRune(r) {
			return strconv.QuoteToASCII(k)
		}
	}
	return k
}

// plainKeyRune says whether r stands unquoted in a shown key: a letter or a
// digit of ASCII, _, . or -.
func plainKeyRune(r rune) bool {
	return r == '_' || r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
}

// shownAt is where a value stands, the root shown as such.
func shownAt(at string) string {
	if at == "" {
		return "the root"
	}
	return at
}
