package coreapi

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// tableSeeds are lines a table file may hold, most of them of a shape its
// reader does not expect.
func tableSeeds() []string {
	return []string{
		"", "\n\n", "{", "null", "[1]", `{"rule_id":7}`,
		`{"rule_id":"a.b.1","related_rule_id":"a.b.2","source_id":"s","decision_id":"d"}`,
		`{"id":"a.b.1","aliases":["a.b.0"],"tags":[1],"reasoning":{"decision":"d"},"relations":{"replaces":["a.b.2"]}}`,
		`{"id":"a.b.1","reasoning":7,"sources":[null],"exemptions":{},"bindings":[null]}`,
		`{"id":"a.b.1","reasoning":{"decision":"d"},"relations":{"replaces":["a.b.2"]}}`,
		`{"guides":[{"part":"p","tags":["t"]},null],"owners":[{"owner_id":"o"}]}`,
		`{"cited_rules":["a.b.1"],"cited_bindings":["a.b.1 tool key"]}`,
	}
}

// FuzzJoinTables (tests.generated.1): whatever the table files of two
// rulebooks hold, joining them does not panic.
func FuzzJoinTables(f *testing.F) {
	names := []string{format.RuleLinesFile, format.RulebookRowFile, "sources.jsonl", "decisions.jsonl", "tags.jsonl", "rule_history.jsonl", guideRowsFile}
	for i := range names {
		for _, s := range tableSeeds() {
			f.Add(i, []byte(s+"\n"))
		}
	}
	f.Fuzz(func(_ *testing.T, at int, data []byte) {
		file := []model.StoreFile{{Name: names[uint(at)%uint(len(names))], Data: data}}
		rules := []model.Rule{{ID: "a.b.1", Books: []string{"one", "two"}}, {ID: "two:a.b.2", Books: []string{"two"}}}
		_, _ = joinTables([]namedTables{{name: "one", files: file}, {name: "two", files: file}}, rules)
	})
}

// FuzzHeldValues (tests.generated.1): whatever a rule's line or a row of the
// bindings table holds, writing the held values into it does not panic.
func FuzzHeldValues(f *testing.F) {
	for _, s := range tableSeeds() {
		f.Add([]byte(s + "\n"))
	}
	f.Add([]byte(`{"id":"a.b.1","bindings":[{"tool":"t","entry":"k","value":1}]}` + "\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		rules := []model.Rule{{ID: "a.b.1", Bindings: []model.Binding{{Tool: "t", Key: "k", Value: 2}}}}
		for _, name := range []string{format.RuleLinesFile, contract.TableFiles()["bindings"]} {
			_ = heldValues(rules, []model.StoreFile{{Name: name, Data: data}})
		}
	})
}

// FuzzBaseChecks (tests.generated.1): whatever the lines and the tables of
// checks hold, a check taken from a base is one that is bound, and says which
// rulebook it is from.
func FuzzBaseChecks(f *testing.F) {
	for _, s := range tableSeeds() {
		f.Add([]byte(s + "\n"))
	}
	f.Add([]byte(`{"checker":"c","bindings":[{"checker":"d"}]}` + "\n"))
	f.Add([]byte(`{"name":"c","tool":"t","publisher":"p","digest":"x"}` + "\n"))
	f.Add([]byte(`{"name":"c","From":"elsewhere"}` + "\n"))
	f.Add([]byte(`{"name":"unbound"}` + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		bound := boundChecks(nil, map[string][]byte{bindingsTable: data, "a/b/rules/c.jsonl": data})
		bound["c"] = true
		for _, own := range [][]byte{nil, data} {
			taken, _, err := takenChecks("base", own, data, bound)
			if err != nil {
				continue
			}
			for _, r := range taken.rows {
				if !bound[r.Name] || r.From == "" {
					t.Errorf("%q: took %q from %q", data, r.Name, r.From)
				}
			}
		}
	})
}

// FuzzKeptLines (tests.generated.1): whatever a base's table holds, the lines
// kept of it are lines of it.
func FuzzKeptLines(f *testing.F) {
	for _, s := range tableSeeds() {
		f.Add([]byte(s + "\n"))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		out := baseCompose{kept: []model.Rule{{ID: "a.b.1"}}}.ofKept(data)
		lines := fileLines(data)
		for _, line := range fileLines(out) {
			if !slices.ContainsFunc(lines, func(l []byte) bool { return bytes.Equal(l, line) }) {
				t.Errorf("%q: %q is no line of it", data, line)
			}
		}
	})
}

// FuzzBaseRows (tests.generated.1): whatever the differences.json of a base's
// release holds, reading its rows does not panic.
func FuzzBaseRows(f *testing.F) {
	for _, s := range []string{"", "{", "null", "[]", `{"differences":[null,{"rule":7}]}`, `{"Differences":[{"rule":"a.b.1","was":{}}]}`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		w := porttest.NewWorld(t)
		got := &pinnedRelease{held: release.Fetched{
			Root: w.Seed("/base", map[string]string{folderDifferences: text}),
			List: release.List{Files: []release.Entry{{Path: folderDifferences, Digest: digest.Hex([]byte(text))}}},
		}}
		_, _ = baseRows(w.Ports(), got)
	})
}

// FuzzBaseOwnLines (tests.generated.1): whatever a rulebook's own rule file
// holds, reading its ids does not panic and finds no more rules than lines.
func FuzzBaseOwnLines(f *testing.F) {
	for _, s := range tableSeeds() {
		f.Add([]byte(s + "\n"))
	}
	f.Add([]byte(`{"ID":"a.b.1","Level":"base"}` + "\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		out, err := baseOwnLines(map[string][]byte{"a/b/rules/c.jsonl": data})
		if err == nil && len(out) > len(fileLines(data)) {
			t.Errorf("%q: %d rules", data, len(out))
		}
	})
}

// FuzzOnBase (tests.generated.1): whatever rulebook.json holds, asking whether
// the rulebook stands on a base does not panic, and takes no check where it
// ends in an error.
func FuzzOnBase(f *testing.F) {
	for _, s := range []string{
		"", "{", "null", `{"name":"a"}`, `{"base":null}`, `{"base":7}`, `{"base":{}}`,
		`{"name":"a","Base":{"name":"b","version":"1.0.0","source":"https://example.invalid/b"}}`,
		`{"base":{"Publishers":["y"]}}`, `{"base":{"fingerprint":"a","Fingerprint":"b"}}`, `{"base":{"ſource":"b"}}`,
		`{"base":{"source":5}}`, `{"base":{"publishers":[5]}}`, `{"base":{"source":"b","Source":5}}`,
		`{"base":{"source":"https://u:p@example.invalid/b"}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		w := porttest.NewWorld(t)
		root := w.Seed("/book", map[string]string{format.RulebookFile: text})
		// the fake answers for a source it was told of, and for no other
		var named struct {
			Base *model.Base `json:"base"`
		}
		if json.Unmarshal([]byte(text), &named) == nil && named.Base != nil {
			w.SeedRelease(named.Base.Source, "v"+named.Base.Version, map[string]string{"x": ""})
		}
		rs := Releases{Cache: "/cache", Say: func(s string) string { return s }}
		if _, taken, err := onBase(t.Context(), w.Ports(), rs, root); err != nil && len(taken.rows) > 0 {
			t.Errorf("%q: %d checks beside %v", text, len(taken.rows), err)
		}
	})
}

// FuzzReadBaseRow (tests.generated.1): whatever a rulebook.json holds, its base
// row is read with a base or not at all, and one that is no JSON object is
// refused.
func FuzzReadBaseRow(f *testing.F) {
	for _, s := range []string{
		"", "{", "null", "[]", `{"name":"a"}`, `{"base":7}`, `{"base":{}}`,
		`{"name":"a","base":{"name":"b","version":"1.0.0","source":"https://example.invalid/b"}}`,
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, text string) {
		w := porttest.NewWorld(t)
		root := w.Seed("/book", map[string]string{format.RulebookFile: text})
		row, err := readBaseRow(w.Ports(), root, func(s string) string { return s })
		if err == nil && row.base == nil {
			t.Errorf("%q is read with no base", text)
		}
		var top map[string]json.RawMessage
		if json.Unmarshal([]byte(text), &top) != nil && err == nil {
			t.Errorf("%q is no JSON object and is read", text)
		}
	})
}

// FuzzDifferencesIn (tests.generated.1): whatever a differences.json holds, it
// is read or refused, never both, and only JSON is read.
func FuzzDifferencesIn(f *testing.F) {
	for _, s := range []string{
		"", "{", "null", "[]", `{"differences":null}`, `{"differences":[null]}`, `{"differences":[{"rule":7}]}`,
		`{"differences":[{"rulebook":"b","rule":"a.b.1","kind":"value","was":1,"is":{"x":[2]}}]}`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		rows, err := differencesIn(data)
		if err != nil && rows != nil {
			t.Errorf("%q gives %d rows beside %v", data, len(rows), err)
		}
		if err == nil && !json.Valid(data) {
			t.Errorf("%q is not JSON and is read", data)
		}
	})
}
