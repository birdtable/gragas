package pinedit_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/pinedit"
)

// strict refuses a CR, as the pin's reader does. What else that reader refuses,
// the package refuses itself.
func strict(data []byte) error {
	if bytes.ContainsRune(data, '\r') {
		return errors.New("a CR")
	}
	return nil
}

// lenient takes every text.
func lenient([]byte) error { return nil }

const skip = `{"rule":"go.errors.1"}`

// TestAChangeLeavesEveryOtherByte: each row is a pin, the pin with one element
// or member more, and the change there and back. Risk: a write lays out anew
// lines that nobody changed.
func TestAChangeLeavesEveryOtherByte(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, out string }{
		"an odd layout": {
			"{\n   \"a\" : 1,\n \"skip\": [\n      {\"rule\":\"x\"}\n  ],\n  \"z\":2 }\n",
			"{\n   \"a\" : 1,\n \"skip\": [\n      {\"rule\":\"x\"},\n      " + skip + "\n  ],\n  \"z\":2 }\n",
		},
		"one line":                   {`{"skip":[1,2]}` + "\n", `{"skip":[1,2,` + skip + `]}` + "\n"},
		"one line with spaces":       {`{"skip": [1, 2]}`, `{"skip": [1, 2, ` + skip + `]}`},
		"an empty list":              {"{\n  \"skip\": []\n}\n", "{\n  \"skip\": [" + skip + "]\n}\n"},
		"an empty list on two lines": {"{\n  \"skip\": [\n  ]\n}\n", "{\n  \"skip\": [\n    " + skip + "\n  ]\n}\n"},
		"tabs":                       {"{\n\t\"skip\": [\n\t\t1\n\t]\n}\n", "{\n\t\"skip\": [\n\t\t1,\n\t\t" + skip + "\n\t]\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			added, err := pinedit.Append([]byte(c.in), "/skip", []byte(skip), strict)
			if err != nil || string(added) != c.out {
				t.Fatalf("Append = %q, %v, want %q", added, err, c.out)
			}
			at := length(t, added) - 1
			back, err := pinedit.Remove(added, "/skip", at, strict)
			if err != nil || string(back) != c.in {
				t.Errorf("Remove = %q, %v, want the first bytes %q", back, err, c.in)
			}
		})
	}
}

// TestAMemberIsSetAndTakenOutAgain: a member that is not there yet takes the
// line and the indent of the one before it.
func TestAMemberIsSetAndTakenOutAgain(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, out string }{
		"on lines":           {"{\n    \"a\": 1,\n    \"b\" :2\n}\n", "{\n    \"a\": 1,\n    \"b\" :2,\n    \"skip\" :[]\n}\n"},
		"on one line":        {`{"a":1}`, `{"a":1,"skip":[]}`},
		"the first member":   {"{}\n", "{\"skip\":[]}\n"},
		"the first on lines": {"{\n}\n", "{\n  \"skip\":[]\n}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			set, err := pinedit.Set([]byte(c.in), "", "skip", []byte("[]"), strict)
			if err != nil || string(set) != c.out {
				t.Fatalf("Set = %q, %v, want %q", set, err, c.out)
			}
			back, err := pinedit.Unset(set, "", "skip", strict)
			if err != nil || string(back) != c.in {
				t.Errorf("Unset = %q, %v, want the first bytes %q", back, err, c.in)
			}
		})
	}
	t.Run("a member that is there", func(t *testing.T) {
		t.Parallel()
		got, err := pinedit.Set([]byte("{ \"a\" : 1 , \"b\":2}"), "", "a", []byte(` "x" `), strict)
		if want := `{ "a" : "x" , "b":2}`; err != nil || string(got) != want {
			t.Errorf("Set = %q, %v, want %q", got, err, want)
		}
	})
}

// TestAnElementIsTakenOutOfAnyPlace: the first, a middle one, the last and the
// only one.
func TestAnElementIsTakenOutOfAnyPlace(t *testing.T) {
	t.Parallel()
	const three = "{\n \"skip\": [\n  1,\n  2,\n  3\n ]\n}\n"
	for name, c := range map[string]struct {
		in   string
		at   int
		want string
	}{
		"the first":                {three, 0, "{\n \"skip\": [\n  2,\n  3\n ]\n}\n"},
		"a middle one":             {three, 1, "{\n \"skip\": [\n  1,\n  3\n ]\n}\n"},
		"the last":                 {three, 2, "{\n \"skip\": [\n  1,\n  2\n ]\n}\n"},
		"the first on a line":      {`{"skip":[1, 2]}`, 0, `{"skip":[2]}`},
		"the only one":             {`{"skip":[1]}`, 0, `{"skip":[]}`},
		"the only one on lines":    {"{\"skip\":[\n  1\n]}", 0, "{\"skip\":[\n]}"},
		"a space before the comma": {`{"skip":[1 ,2]}`, 1, `{"skip":[1]}`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, err := pinedit.Remove([]byte(c.in), "/skip", c.at, strict)
			if err != nil || string(got) != c.want {
				t.Errorf("Remove = %q, %v, want %q", got, err, c.want)
			}
		})
	}
}

// TestLineEndsOfTheFileAreKept: a reader that takes CRLF gets CRLF back.
func TestLineEndsOfTheFileAreKept(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"{\r\n  \"skip\": [\r\n    1\r\n  ]\r\n}\r\n": "{\r\n  \"skip\": [\r\n    1,\r\n    2\r\n  ]\r\n}\r\n",
		"{\r\n  \"skip\": [\r\n  ]\r\n}\r\n":          "{\r\n  \"skip\": [\r\n    2\r\n  ]\r\n}\r\n",
	} {
		got, err := pinedit.Append([]byte(in), "/skip", []byte("2"), lenient)
		if err != nil || string(got) != want {
			t.Errorf("Append(%q) = %q, %v, want %q", in, got, err, want)
		}
	}
}

// TestAPinTheReaderRefusesIsNotChanged: the judge is asked before the change
// and of the result, and a change with no place to go is refused.
func TestAPinTheReaderRefusesIsNotChanged(t *testing.T) {
	t.Parallel()
	for name, in := range map[string]string{
		"a name twice":        `{"skip":[],"skip":[]}`,
		"a comment":           "{\"skip\":[] // no\n}",
		"a comma at the end":  `{"skip":[1,]}`,
		"a name twice deeper": `{"skip":[{"a":1,"a":2}]}`,
		"text after the end":  `{"skip":[]} {}`,
		"no list there":       `{"a":1}`,
		"not a list":          `{"skip":{}}`,
	} {
		if got, err := pinedit.Append([]byte(in), "/skip", []byte("1"), lenient); err == nil || got != nil {
			t.Errorf("%s: Append = %q, %v, want a refusal", name, got, err)
		}
	}
	if got, err := pinedit.Append([]byte(`{"skip":[]}`), "/skip", []byte(`{"a":1,"a":2}`), strict); err == nil || got != nil {
		t.Errorf("a result the reader refuses: Append = %q, %v", got, err)
	}
	for _, at := range []int{-1, 1} {
		if got, err := pinedit.Remove([]byte(`{"skip":[1]}`), "/skip", at, strict); err == nil || got != nil {
			t.Errorf("Remove at %d = %q, %v, want a refusal", at, got, err)
		}
	}
	if got, err := pinedit.Unset([]byte(`{"a":1}`), "", "b", strict); err == nil || got != nil {
		t.Errorf("Unset of no member = %q, %v, want a refusal", got, err)
	}
}

// TestAnyLayoutKeepsTheBytesOutsideTheList: every mix of indent, line ends,
// order and length, with an element put in and each one taken out. Risk: a
// layout the table above does not hold loses a byte.
func TestAnyLayoutKeepsTheBytesOutsideTheList(t *testing.T) {
	t.Parallel()
	for _, pin := range layouts() {
		start, after := strings.Index(pin, "["), len(pin)-strings.Index(pin, "]")-1
		kept := func(got []byte, err error) {
			t.Helper()
			if err != nil || strict(got) != nil || string(got[:start]) != pin[:start] || string(got[len(got)-after:]) != pin[len(pin)-after:] {
				t.Errorf("%q became %q, %v", pin, got, err)
			}
		}
		added, err := pinedit.Append([]byte(pin), "/skip", []byte(skip), strict)
		kept(added, err)
		n := length(t, []byte(pin))
		if back, err := pinedit.Remove(added, "/skip", n, strict); err != nil || string(back) != pin {
			t.Errorf("%q there and back = %q, %v", pin, back, err)
		}
		for at := range n {
			got, err := pinedit.Remove([]byte(pin), "/skip", at, strict)
			kept(got, err)
		}
	}
}

// length is the number of elements of the pin's skip list.
func length(t *testing.T, pin []byte) int {
	t.Helper()
	var read struct{ Skip []any }
	if err := json.Unmarshal(pin, &read); err != nil {
		t.Fatal(err)
	}
	return len(read.Skip)
}

// layouts are pins that differ in their indent, line ends, spaces, place of the
// list among the members and its length.
func layouts() []string {
	var out []string
	for _, nl := range []string{"", "\n"} {
		for _, pad := range []string{"", " ", "  ", "\t"} {
			for length := range 4 {
				for place := range 3 {
					line := func(depth int) string {
						if nl == "" {
							return pad
						}
						return nl + strings.Repeat(pad, depth)
					}
					var elements []string
					for i := range length {
						elements = append(elements, line(2)+fmt.Sprint(i))
					}
					members := []string{line(1) + `"a":` + pad + "1", line(1) + `"z":2`}
					list := line(1) + `"skip":` + pad + "[" + strings.Join(elements, ",") + line(1) + "]"
					members = append(members[:place%3], append([]string{list}, members[place%3:]...)...)
					out = append(out, "{"+strings.Join(members, ",")+line(0)+"}"+nl)
				}
			}
		}
	}
	return out
}

// TestSpaceAroundCommasAndColonsStays: the decoder passes over commas and
// colons without a word, so white space stands before and after each.
func TestSpaceAroundCommasAndColonsStays(t *testing.T) {
	t.Parallel()
	const in = "{ \"a\" \n: 1 \t, \"skip\" : [ 1 \n, 2 ] , \"z\"\t:\t3 }"
	for name, c := range map[string]struct {
		change func() ([]byte, error)
		want   string
	}{
		"an element put in": {
			func() ([]byte, error) { return pinedit.Append([]byte(in), "/skip", []byte("9"), strict) },
			"{ \"a\" \n: 1 \t, \"skip\" : [ 1 \n, 2, 9 ] , \"z\"\t:\t3 }",
		},
		"the first element out": {
			func() ([]byte, error) { return pinedit.Remove([]byte(in), "/skip", 0, strict) },
			"{ \"a\" \n: 1 \t, \"skip\" : [ 2 ] , \"z\"\t:\t3 }",
		},
		"the last element out": {
			func() ([]byte, error) { return pinedit.Remove([]byte(in), "/skip", 1, strict) },
			"{ \"a\" \n: 1 \t, \"skip\" : [ 1 ] , \"z\"\t:\t3 }",
		},
		"a value set": {
			func() ([]byte, error) { return pinedit.Set([]byte(in), "", "z", []byte("4"), strict) },
			"{ \"a\" \n: 1 \t, \"skip\" : [ 1 \n, 2 ] , \"z\"\t:\t4 }",
		},
		"a member put in": {
			func() ([]byte, error) { return pinedit.Set([]byte(in), "", "n", []byte("4"), strict) },
			"{ \"a\" \n: 1 \t, \"skip\" : [ 1 \n, 2 ] , \"z\"\t:\t3, \"n\"\t:\t4 }",
		},
		"a middle member out": {
			func() ([]byte, error) { return pinedit.Unset([]byte(in), "", "skip", strict) },
			"{ \"a\" \n: 1 , \"z\"\t:\t3 }",
		},
	} {
		if got, err := c.change(); err != nil || string(got) != c.want {
			t.Errorf("%s: %q, %v, want %q", name, got, err, c.want)
		}
	}
}

// TestAPlaceIsFoundByItsPath: the same name deeper down or inside a string is
// not the member, and a name or value written with escapes is found and kept.
func TestAPlaceIsFoundByItsPath(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ in, out string }{
		"the name deeper down":  {`{"a":{"skip":[0]},"skip":[1]}`, `{"a":{"skip":[0]},"skip":[1,2]}`},
		"the name in a string":  {`{"a":"\"skip\":[","skip":[1]}`, `{"a":"\"skip\":[","skip":[1,2]}`},
		"a name with an escape": {`{"sk\u0069p":[1]}`, `{"sk\u0069p":[1,2]}`},
		"brackets in strings":   {`{"a]":"}","skip":["],\"","[{"]}`, `{"a]":"}","skip":["],\"","[{",2]}`},
	} {
		if got, err := pinedit.Append([]byte(c.in), "/skip", []byte("2"), strict); err != nil || string(got) != c.out {
			t.Errorf("%s: Append = %q, %v, want %q", name, got, err, c.out)
		}
	}
}
