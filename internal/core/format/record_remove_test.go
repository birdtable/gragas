package format

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// cited is a concern file whose rules cite more than one source, in each style
// a person writes a list of records in: a block list with comments and blank
// lines between its items, a flow list, a flow list with quotes and commas in
// its texts, and a block list of one.
const cited = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error with what was being done.
    strength: must
    status: active
    origin: authored
    sources:
      - ref: wrap-errors   # the first
        where: section 2
        backs: statement

      # the standard
      - ref: rfc-9110
        backs: statement
      - {ref: go-faq, backs: check}
    owner: team-a

  - id: go.errors.2
    statement: Return an error and never panic in a library.
    strength: should
    status: active
    origin: authored
    sources: [{ref: wrap-errors, backs: statement}, {ref: rfc-9110, backs: statement}]   # flow

  - id: go.errors.3
    statement: Log an error once.
    strength: may
    status: active
    origin: authored
    sources: [{ref: go-faq, says: "a, b and [c]", backs: statement},{ref: rfc-9110, where: 'it''s 4, a', backs: statement}]

  - id: go.errors.4
    statement: Wrap with the verb w.
    strength: should
    status: proposed
    origin: authored
    sources:
      - ref: wrap-errors
        backs: statement
    owner: team-b
`

func dropRecord(id, field, before string) model.Delta { return setRule(id, field+"{}", before, "") }

func TestARecordIsTakenOutOfEachListInEachStyleAndTouchesNothingElse(t *testing.T) {
	t.Parallel()
	cases := []struct{ name, id, record, want string }{
		{"the first of a block list, with its blank line", "go.errors.1", "ref: wrap-errors\nwhere: section 2\nbacks: statement",
			"-      - ref: wrap-errors   # the first\n-        where: section 2\n-        backs: statement\n-\n"},
		{"the middle of a block list, with the comment above it", "go.errors.1", "ref: rfc-9110\nbacks: statement",
			"-      # the standard\n-      - ref: rfc-9110\n-        backs: statement\n"},
		{"the last of a block list, written in flow style", "go.errors.1", "ref: go-faq\nbacks: check",
			"-      - {ref: go-faq, backs: check}\n"},
		{"the first of a flow list", "go.errors.2", "ref: wrap-errors\nbacks: statement",
			"-    sources: [{ref: wrap-errors, backs: statement}, {ref: rfc-9110, backs: statement}]   # flow\n+    sources: [{ref: rfc-9110, backs: statement}]   # flow\n"},
		{"the last of a flow list", "go.errors.2", "ref: rfc-9110\nbacks: statement",
			"-    sources: [{ref: wrap-errors, backs: statement}, {ref: rfc-9110, backs: statement}]   # flow\n+    sources: [{ref: wrap-errors, backs: statement}]   # flow\n"},
		{"a flow item with commas and brackets in quotes", "go.errors.3", "ref: go-faq\nsays: a, b and [c]\nbacks: statement",
			"-    sources: [{ref: go-faq, says: \"a, b and [c]\", backs: statement},{ref: rfc-9110, where: 'it''s 4, a', backs: statement}]\n+    sources: [{ref: rfc-9110, where: 'it''s 4, a', backs: statement}]\n"},
		{"the second flow item, quoted with a doubled quote", "go.errors.3", "ref: rfc-9110\nwhere: it's 4, a\nbacks: statement",
			"-    sources: [{ref: go-faq, says: \"a, b and [c]\", backs: statement},{ref: rfc-9110, where: 'it''s 4, a', backs: statement}]\n+    sources: [{ref: go-faq, says: \"a, b and [c]\", backs: statement}]\n"},
		{"the only one, with its key", "go.errors.4", "ref: wrap-errors\nbacks: statement",
			"-    sources:\n-      - ref: wrap-errors\n-        backs: statement\n"},
	}
	for _, c := range cases {
		out := one(t, cited, dropRecord(c.id, "sources", c.record))
		if got := diff(cited, out); got != c.want {
			t.Errorf("%s: diff\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

func TestTwoRecordsAreTakenOutOfOneListInOneDelta(t *testing.T) {
	t.Parallel()
	d := dropRecord("go.errors.1", "sources", "ref: wrap-errors\nwhere: section 2\nbacks: statement")
	d.Changes = append(d.Changes, dropRecord("go.errors.1", "sources", "ref: go-faq\nbacks: check").Changes...)
	const was = "      - ref: wrap-errors   # the first\n        where: section 2\n        backs: statement\n\n" +
		"      # the standard\n      - ref: rfc-9110\n        backs: statement\n      - {ref: go-faq, backs: check}\n"
	want := strings.Replace(cited, was, "      # the standard\n      - ref: rfc-9110\n        backs: statement\n", 1)
	if got := one(t, cited, d); got != want {
		t.Errorf("diff\n%s", diff(want, got))
	}
}

func TestARecordIsTakenOutOfAListInAGuideBlock(t *testing.T) {
	t.Parallel()
	added, err := guideRender(t, proseGuide, addRecord("go.layout.9", "sources", "ref: rfc-9110\nbacks: statement"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := guideRender(t, string(added), dropRecord("go.layout.9", "sources", "ref: rfc-9110\nbacks: statement"))
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != proseGuide {
		t.Errorf("the record and its key were not all taken out:\n%s", diff(proseGuide, string(out)))
	}
}

func TestARecordTheListDoesNotHoldIsNotTakenOut(t *testing.T) {
	t.Parallel()
	const flowInFlow = "rules:\n  - id: a.b.1\n    reasoning: {sources: [{ref: a, backs: statement}]}\n"
	cases := []struct{ name, body, id, field, record, says string }{
		{"a record the list does not hold", cited, "go.errors.1", "sources", "ref: go-faq\nbacks: statement", "does not hold"},
		{"a record with a place the list holds without it", cited, "go.errors.2", "sources", "ref: rfc-9110\nwhere: x\nbacks: statement", "does not hold"},
		{"a rule with no list", recorded, "go.errors.3", "sources", "ref: wrap-errors\nbacks: statement", "does not hold"},
		{"a field that is not a list", cited, "go.errors.1", "owner", "ref: a\nbacks: statement", "owner is not a list"},
		{"a record that is not a mapping", cited, "go.errors.1", "sources", "- ref: x", "not a mapping"},
		{"a list inside a flow mapping", flowInFlow, "a.b.1", "reasoning.sources", "ref: a\nbacks: statement", "written in flow style"},
		{"a rule not in the file", cited, "go.errors.9", "sources", "ref: a\nbacks: statement", "not in the file"},
	}
	for _, c := range cases {
		tx, err := newText("f.yaml", []byte(c.body))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		err = tx.apply(model.Change{Entity: "rule:" + c.id, Field: c.field + "{}", Before: c.record})
		if err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: err = %v; want one saying %q", c.name, err, c.says)
		}
		if string(tx.bytes()) != c.body {
			t.Errorf("%s: a refused removal changed the text", c.name)
		}
	}
}

// TestARecordChangeWithABeforeAndAnAfterIsMadeInPlace: a change
// that names both changes the record that holds the before keys on the lines
// they stand on, and leaves the record's other keys and comments as written; a
// change that adds a key, or whose before the list does not hold, moves nothing.
func TestARecordChangeWithABeforeAndAnAfterIsMadeInPlace(t *testing.T) {
	t.Parallel()
	tx, err := newText("f.yaml", []byte(cited))
	if err != nil {
		t.Fatal(err)
	}
	change := func(before, after string) error {
		return tx.apply(model.Change{Entity: "rule:go.errors.1", Field: "sources{}", Before: before, After: after})
	}
	if err := change("ref: wrap-errors\nbacks: statement", "ref: wrap-errors\nbacks: check"); err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(cited, "        backs: statement\n\n      # the standard", "        backs: check\n\n      # the standard", 1)
	if want == cited || string(tx.bytes()) != want {
		t.Errorf("the text after the change:\n%s\nwant:\n%s", tx.bytes(), want)
	}
	for name, c := range map[string][2]string{
		"a key the record holds, added": {"ref: wrap-errors\nbacks: check", "ref: wrap-errors\nbacks: check\nwhere: here"},
		"a record not held":             {"ref: nobody\nbacks: statement", "ref: nobody\nbacks: check"},
	} {
		kept := string(tx.bytes())
		if err := change(c[0], c[1]); err == nil || string(tx.bytes()) != kept {
			t.Errorf("%s: err = %v, or the text changed; want a refusal that moves nothing", name, err)
		}
	}
}

func TestFlowItemsPartsAListOnlyAtItsOwnCommas(t *testing.T) {
	t.Parallel()
	cases := []struct {
		list string
		want []string
		ok   bool
	}{
		{"[a, b]", []string{"a", "b"}, true},
		{"[ a ,b ]", []string{"a", "b"}, true},
		{`[{x: "a, b"}, 'c, ''d''', [e, f]]`, []string{`{x: "a, b"}`, `'c, ''d'''`, "[e, f]"}, true},
		{`["a\", b", c]`, []string{`"a\", b"`, "c"}, true},
		{"[]", nil, true},
		{"[a, , b]", nil, false},
		{"[a, b", nil, false},
		{"[a] x", nil, false},
		{"[{a: b]", nil, false},
	}
	for _, c := range cases {
		spans, ok := flowItems(c.list)
		var got []string
		for _, s := range spans {
			got = append(got, c.list[s[0]:s[1]])
		}
		if ok != c.ok || (ok && strings.Join(got, "|") != strings.Join(c.want, "|")) {
			t.Errorf("flowItems(%q) = %q, %v; want %q, %v", c.list, got, ok, c.want, c.ok)
		}
	}
}

func FuzzRemoveRecord(f *testing.F) {
	f.Add(cited, "go.errors.1", "sources", "ref: rfc-9110\nbacks: statement")
	f.Add(cited, "go.errors.3", "sources", "ref: go-faq\nsays: a, b and [c]\nbacks: statement")
	f.Add(cited, "go.errors.4", "sources", "ref: wrap-errors\nbacks: statement")
	f.Fuzz(func(t *testing.T, body, id, field, before string) {
		tx, err := newText("f.yaml", []byte(body))
		if err != nil || before == "" {
			return
		}
		err = tx.apply(model.Change{Entity: "rule:" + id, Field: field + "{}", Before: before})
		if err != nil {
			if string(tx.bytes()) != body {
				t.Fatalf("a refused removal changed the text:\n%q\n%q", body, tx.bytes())
			}
			return
		}
		if _, err := tx.doc(); err != nil {
			t.Fatalf("a removal left text that does not parse: %v\n%q", err, tx.bytes())
		}
	})
}

// TestABindingWithOptionsIsTakenOutWholeAndANestedMappingMustMatch: the record
// goes with its option lines, a comment above the next stays, and a record whose
// options differ is not the one asked for.
func TestABindingWithOptionsIsTakenOutWholeAndANestedMappingMustMatch(t *testing.T) {
	t.Parallel()
	const body = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error with what was being done.
    strength: must
    status: active
    origin: authored
    bindings:
      - tool: lint-a
        target: config
        key: wrap
        options:
          max: 3
          skip: [a, b]
        severity: error
        rung: 1
        run_point: commit
      # the second
      - tool: lint-b
        target: config
        key: other
        severity: error
        rung: 1
        run_point: commit
`
	const rec = "tool: lint-a\ntarget: config\nkey: wrap\noptions:\n  max: 3\n  skip: [a, b]\nseverity: error\nrung: 1\nrun_point: commit"
	out := one(t, body, dropRecord("go.errors.1", "bindings", rec))
	want := "-      - tool: lint-a\n-        target: config\n-        key: wrap\n-        options:\n-          max: 3\n-          skip: [a, b]\n-        severity: error\n-        rung: 1\n-        run_point: commit\n"
	if got := diff(body, out); got != want {
		t.Errorf("diff\n%s\nwant\n%s", got, want)
	}
	tx, err := newText("f.yaml", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	other := strings.Replace(rec, "max: 3", "max: 4", 1)
	err = tx.apply(model.Change{Entity: "rule:go.errors.1", Field: "bindings{}", Before: other})
	if err == nil || !strings.Contains(err.Error(), "does not hold") || string(tx.bytes()) != body {
		t.Errorf("a record with other options: err = %v, text changed = %v", err, string(tx.bytes()) != body)
	}
}

// TestARecordOfAListOfMappingsIsFoundWhateverItsKeyOrder: a binding whose
// value nests a list of mappings, written in block form with its keys in
// another order, is the record a delta names in byte order, and one whose
// list holds its items in another order is not. Risk: a rebind or unbind
// that cannot find the binding a bind wrote, or one that finds another.
func TestARecordOfAListOfMappingsIsFoundWhateverItsKeyOrder(t *testing.T) {
	t.Parallel()
	body := `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error with what was being done.
    strength: must
    status: active
    origin: authored
    sources:
      - ref: wrap-errors
        backs: statement
    bindings:
      - tool: lint-a
        target: config
        key: ast
        value:
          rule:
            any:
              - pattern: a
              - has:
                  field: f
                kind: b
        severity: error
        rung: 1
        run_point: commit
`
	const rec = "tool: lint-a\ntarget: config\nkey: ast\nvalue: {rule: {any: [{pattern: a}, {kind: b, has: {field: f}}]}}\nseverity: error\nrung: 1\nrun_point: commit"
	out := one(t, body, dropRecord("go.errors.1", "bindings", rec))
	if strings.Contains(out, "key: ast") {
		t.Errorf("the binding was not found and taken out:\n%s", out)
	}
	tx, err := newText("f.yaml", []byte(body))
	if err != nil {
		t.Fatal(err)
	}
	swapped := "tool: lint-a\ntarget: config\nkey: ast\nvalue: {rule: {any: [{kind: b, has: {field: f}}, {pattern: a}]}}\nseverity: error\nrung: 1\nrun_point: commit"
	err = tx.apply(model.Change{Entity: "rule:go.errors.1", Field: "bindings{}", Before: swapped})
	if err == nil || !strings.Contains(err.Error(), "does not hold") {
		t.Errorf("a list in another order: err = %v, want it not found", err)
	}
}

// TestAKeyAddedToARecordIsWrittenAfterTheRecordsLastLine: a change whose after
// holds a key its before lacks writes that key on a line of its own after the
// last line the record holds, at the column of its keys, and leaves the
// hand-written options and the comments between the records as they are. Risk:
// a rebind --pair on a binding with nested options that rewrites the options or
// is refused.
func TestAKeyAddedToARecordIsWrittenAfterTheRecordsLastLine(t *testing.T) {
	t.Parallel()
	body := `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error with what was being done.
    strength: must
    status: active
    origin: authored
    sources:
      - ref: wrap-errors
        backs: statement
    bindings:
      - tool: lint-a
        target: config
        key: wrap
        options:
          max: 3
          ignore:
            tests: [a, b]   # kept
        severity: error
        rung: 1
        run_point: commit
      # the second
      - tool: lint-b
        target: config
        key: other
        severity: error
        rung: 1
        run_point: commit
`
	const before = "tool: lint-a\ntarget: config\nkey: wrap\nseverity: error\nrung: 1\nrun_point: commit"
	const after = before + "\npair: 2"
	out := one(t, body, setRule("go.errors.1", "bindings{}", before, after))
	if got, want := diff(body, out), "+        pair: 2\n"; got != want {
		t.Errorf("diff\n%s\nwant\n%s", got, want)
	}
	if !strings.Contains(out, "run_point: commit\n        pair: 2\n      # the second\n") {
		t.Errorf("the key is not after the record's last line, before the comment of the next:\n%s", out)
	}
}
