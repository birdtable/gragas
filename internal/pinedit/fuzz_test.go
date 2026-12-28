package pinedit_test

import (
	"bytes"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/pinedit"
)

const (
	doAppend = iota
	doRemove
	doSet
	doUnset
	doCount
)

// asked is one change as the fuzzer draws it.
type asked struct {
	op, at        int
	pointer, name string
	value         []byte
}

// FuzzAChange: whatever the text and the change, an error gives no text back,
// and a result holds the old value with that one change, spliced in one place.
// Risk: a change to the pin moves bytes nobody asked it to.
func FuzzAChange(f *testing.F) {
	for _, text := range []string{
		`{"a":[]}`,
		`{"a":[1,2],"b":{"c":1}}`,
		"{\r\n  \"a\": [\r\n    1\r\n  ]\r\n}\r\n",
		"{\n\"a\": [\n1,\n2\n],\n\"b\": 1\n}\n",
		`{"a":1,"a":2}`,
		`{"a":["x\"],\u005b"],"b\n":1}`,
		`{"a":[1,`,
		`{"format":1,"rulebooks":[{"name":"fixture-parent","source":"example.com/book","version":"0.8.0"}],"tags":["part:base","kind:library"]}` + "\n",
	} {
		for op := range doCount {
			f.Add([]byte(text), op, "/a", "b", []byte(`"v"`), 0)
			f.Add([]byte(text), op, "", "tags", []byte(`{"x":[]}`), 1)
		}
	}
	f.Add([]byte(`{}`), doSet, "", "\xff", []byte(`1`), 0)
	f.Fuzz(func(t *testing.T, text []byte, op int, pointer, name string, value []byte, at int) {
		var out []byte
		var err error
		before := bytes.Clone(text)
		switch op {
		case doAppend:
			out, err = pinedit.Append(text, pointer, value, lenient)
		case doRemove:
			out, err = pinedit.Remove(text, pointer, at, lenient)
		case doSet:
			out, err = pinedit.Set(text, pointer, name, value, lenient)
		case doUnset:
			out, err = pinedit.Unset(text, pointer, name, lenient)
		default:
			return
		}
		if !bytes.Equal(text, before) {
			t.Fatalf("the text handed in was written over: %q, was %q", text, before)
		}
		if err != nil {
			if out != nil {
				t.Fatalf("an error %v gave back %q", err, out)
			}
			return
		}
		old, cut := oneChange(t, text, asked{op: op, at: at, pointer: pointer, name: name, value: value})
		if got := decoded(t, out); !reflect.DeepEqual(got, old) {
			t.Fatalf("%q became %q: it holds %v, want %v", text, out, got, old)
		}
		onePlace(t, text, out, op, cut)
	})
}

// onePlace holds out to text but for one splice: what was added stands between
// two runs of the old bytes, what was taken out leaves two such runs, and a
// value replaced is no longer than the cut bytes of the old one.
func onePlace(t *testing.T, text, out []byte, op, cut int) {
	t.Helper()
	head := 0
	for head < min(len(text), len(out)) && text[head] == out[head] {
		head++
	}
	tail := 0
	for tail < min(len(text), len(out)) && text[len(text)-1-tail] == out[len(out)-1-tail] {
		tail++
	}
	need := len(text) - cut
	if op == doRemove || op == doUnset {
		need = len(out)
	}
	if head+tail < need {
		t.Fatalf("%q became %q: more than one place differs", text, out)
	}
}

func decoded(t *testing.T, text []byte) any {
	t.Helper()
	d := json.NewDecoder(bytes.NewReader(text))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil || !json.Valid(text) {
		t.Fatalf("%q is not one JSON value: %v", text, err)
	}
	return v
}

// oneChange is old with the change made to what pointer names, and how many
// bytes of text a replaced value took: 0 where nothing was
// there to replace.
func oneChange(t *testing.T, text []byte, c asked) (any, int) {
	t.Helper()
	op, at, pointer, name, value := c.op, c.at, c.pointer, c.name, c.value
	old, cut := decoded(t, text), 0
	var walk func(v any, steps []string) any
	walk = func(v any, steps []string) any {
		if len(steps) > 0 {
			step := strings.ReplaceAll(strings.ReplaceAll(steps[0], "~1", "/"), "~0", "~")
			switch c := v.(type) {
			case map[string]any:
				out := maps.Clone(c)
				out[step] = walk(c[step], steps[1:])
				return out
			case []any:
				i, err := strconv.Atoi(step)
				if err != nil {
					t.Fatalf("a change was made at %q", pointer)
				}
				out := slices.Clone(c)
				out[i] = walk(c[i], steps[1:])
				return out
			}
			t.Fatalf("a change was made at %q", pointer)
		}
		if list, ok := v.([]any); ok && op == doAppend {
			return append(slices.Clone(list), decoded(t, bytes.TrimSpace(value)))
		}
		if list, ok := v.([]any); ok && op == doRemove {
			return slices.Delete(slices.Clone(list), at, at+1)
		}
		object, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("a change was made to %v", v)
		}
		out := maps.Clone(object)
		_, held := object[name]
		switch op {
		case doSet:
			if held {
				cut = len(rawAt(t, text, pointer, name))
			}
			out[name] = decoded(t, bytes.TrimSpace(value))
		case doUnset:
			delete(out, name)
		}
		return out
	}
	return walk(old, strings.Split(pointer, "/")[1:]), cut
}

// rawAt is the bytes of the member name of the object at pointer, as text holds
// them.
func rawAt(t *testing.T, text []byte, pointer, name string) json.RawMessage {
	t.Helper()
	raw := json.RawMessage(text)
	var steps []string
	for _, step := range strings.Split(pointer, "/")[1:] {
		steps = append(steps, strings.ReplaceAll(strings.ReplaceAll(step, "~1", "/"), "~0", "~"))
	}
	for _, step := range append(steps, name) {
		var object map[string]json.RawMessage
		var list []json.RawMessage
		if json.Unmarshal(raw, &object) == nil {
			raw = object[step]
			continue
		}
		i, err := strconv.Atoi(step)
		if err != nil || json.Unmarshal(raw, &list) != nil {
			t.Fatalf("%q holds no %q", raw, step)
		}
		raw = list[i]
	}
	return raw
}
