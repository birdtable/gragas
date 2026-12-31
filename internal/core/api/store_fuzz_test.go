package coreapi

import (
	"bytes"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// FuzzRuleSites (tests.generated.1): whatever a rule file holds,
// reading where its rules stand does not panic, and every site it answers is a
// written line of that file.
func FuzzRuleSites(f *testing.F) {
	for _, s := range []string{"", "\n\n", `{"id":"a.b.1"}` + "\n\n" + `{"id":"a.b.2","review_by":"2027-01-01"}` + "\n", `{"id":7}`, "{", "null"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		sites, err := ruleSites("book", []model.StoreFile{{Name: format.RuleLinesFile, Data: data, From: []model.FileLines{{Path: "a/b/rules/c.jsonl", Lines: bytes.Count(data, []byte("\n")) + 1}}}})
		if err != nil {
			return
		}
		lines := bytes.Split(data, []byte("\n"))
		for entity, s := range sites {
			if s.File != "book/a/b/rules/c.jsonl" || s.Line < 1 || s.Line > len(lines) || len(bytes.TrimSpace(lines[s.Line-1])) == 0 {
				t.Errorf("%s stands at %s:%d, no written line of the file", entity, s.File, s.Line)
			}
		}
	})
}

// FuzzTableCell (tests.generated.1): whatever a table's JSON cell holds, it is
// decoded exactly when it is one JSON value that holds no number whose exponent
// is past canon's bound, and no number is left as text for its reader to
// convert.
func FuzzTableCell(f *testing.F) {
	for _, s := range []string{"", "1", `{"a":3,"b":[1.5,"x",true,null]}`, "1e999", "9223372036854775808", "1 2", "1 }", "{", "1e1000000"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		v, err := jsonValue(text)
		valid := json.Valid([]byte(text))
		past := valid && holdsPastExponent(t, text)
		if (err == nil) != (valid && !past) {
			t.Fatalf("%q: error %v, one JSON value: %t, an exponent past the bound: %t", text, err, valid, past)
		}
		var walk func(any)
		walk = func(x any) {
			switch x := x.(type) {
			case json.Number:
				t.Errorf("%q: the number %s was left undecoded", text, x)
			case []any:
				for _, e := range x {
					walk(e)
				}
			case map[string]any:
				for _, e := range x {
					walk(e)
				}
			}
		}
		walk(v)
	})
}

// holdsPastExponent says whether the value of text, one JSON value, holds a
// number whose exponent is past canon's bound.
func holdsPastExponent(t *testing.T, text string) bool {
	t.Helper()
	d := json.NewDecoder(strings.NewReader(text))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	var past func(any) bool
	past = func(x any) bool {
		switch x := x.(type) {
		case json.Number:
			return canon.ExponentOut(x.String()) != 0
		case []any:
			return slices.ContainsFunc(x, past)
		case map[string]any:
			return slices.ContainsFunc(slices.Collect(maps.Values(x)), past)
		}
		return false
	}
	return past(v)
}

// FuzzPlaceBindings (tests.generated.1): whatever a release's bindings table
// holds, placing its rows' n on the bundle's rules does not panic.
func FuzzPlaceBindings(f *testing.F) {
	for _, s := range []string{"", "\n\n", `{"rule_id":"a.b.1","n":2}` + "\n" + `{"rule_id":"a.b.1","n":1}` + "\n", `{"rule_id":7}`, "{", "null"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		rules := []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{{}}}}
		_ = placeBindings(rules, []model.StoreFile{{Name: contract.TableFiles()["bindings"], Data: data}})
	})
}

// FuzzNotJSON (tests.generated.1): whatever a docs profile holds, asking where
// it stops being JSON does not panic, a file that is not JSON is always said to
// be none, and the line said is one of the file's.
func FuzzNotJSON(f *testing.F) {
	for _, s := range []string{"", "{}", "{\n\"a\": }", "[1,\n2", "1e999", "\n\n{", "{} {}"} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		line, bad := notJSON(data)
		if !bad && !json.Valid(data) {
			t.Fatalf("%q is not JSON and passes", data)
		}
		if bad && (line < 1 || line > 1+bytes.Count(data, []byte("\n"))) {
			t.Errorf("%q: line %d is no line of it", data, line)
		}
	})
}
