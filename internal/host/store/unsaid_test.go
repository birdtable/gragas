package store

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/go-sql/load"
	"github.com/duckdb/duckdb-go/v2"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARefusedLineIsSaidWithoutAnAddress: a refused line is named with its
// file, and the reason never repeats what the line holds.
// Risk: the database's words repeat an address with a login in it.
func TestARefusedLineIsSaidWithoutAnAddress(t *testing.T) {
	t.Parallel()
	const at = "https://someone:kumquat@host.example/r"
	const leftOut = "line 2 was not loaded, and the reason is left out"
	const twice = "line 2 was not loaded, since a key or another constraint of the table refuses it"
	const noColumn = "line 2 was not loaded, since a member names no column of the table"
	long := "https://kumquat" + strings.Repeat("a", 300) + "@host.example/r"
	parent := func(id string) string { return `{"parent_id":"` + id + `"}` }
	for name, c := range map[string]struct{ file, first, second, want string }{
		"a key twice, an address":           {"parents", parent(at), parent(at), twice},
		"a key twice, a long address":       {"parents", parent(long), parent(long), twice},
		"a key twice, an escaped address":   {"parents", parent(`someone:kumquat\u0040host`), parent(`someone:kumquat\u0040host`), twice},
		"a key twice, a name":               {"parents", parent("p1"), parent("p1"), twice},
		"a key twice, beside a question":    {"children", `{"child_id":"c1","parent_id":"p1","kind":"a"}`, `{"child_id":"c1","parent_id":"p1","kind":"a","place":"is it so?"}`, twice},
		"a wrong type, an address":          {"parents", parent("p1"), `{"parent_id":["` + at + `"]}`, "line 2 was not loaded, since a value does not fit its column"},
		"a member named by an address":      {"parents", parent("p1"), `{"` + at + `":"p2"}`, noColumn},
		"a member named by a long address":  {"parents", parent("p1"), `{"` + long + `":"p2"}`, noColumn},
		"a broken line in an address":       {"parents", parent("p1"), `{"` + at + `":x}`, leftOut},
		"a broken line in an address, long": {"parents", parent("p1"), `{"` + long + strings.Repeat("a", 300) + `":x}`, leftOut},
		"a broken line, an address":         {"parents", parent("p1"), `{"parent_id":` + at, leftOut},
	} {
		_, err := New(fileOf(), nil).Load(t.Context(), testTables(), nil, nil, []model.StoreFile{file(c.file+".jsonl", c.first+"\n"+c.second+"\n")})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), `the file "`+c.file+`.jsonl"`) || !strings.Contains(err.Error(), c.want) ||
			strings.Contains(err.Error(), "kumquat") {
			t.Errorf("%s: Load = %v, want a refusal that says %s and no address", name, err, c.want)
		}
	}
}

// TestAFailedLoadIsSaidByItsKind: a known kind is said in words of this
// package, and one nobody knows is left out, whatever its words look like and
// whatever a wrapper above it or a cause below it says.
// Risk: a new kind of failure repeats a login that no mark in it gives away.
func TestAFailedLoadIsSaidByItsKind(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		kind error
		want string
	}{
		"nobody knows it":          {errors.New("kumquat"), ", and the reason is left out,"},
		"a database's other":       {&duckdb.Error{Type: duckdb.ErrorTypeInternal, Msg: "kumquat"}, ", and the reason is left out,"},
		"a constraint":             {&duckdb.Error{Type: duckdb.ErrorTypeConstraint, Msg: "kumquat"}, ", since a key or another constraint of the table refuses it,"},
		"a conversion":             {&duckdb.Error{Type: duckdb.ErrorTypeConversion, Msg: "kumquat"}, ", since a value does not fit its column,"},
		"out of range":             {&duckdb.Error{Type: duckdb.ErrorTypeOutOfRange, Msg: "kumquat"}, ", since a value does not fit its column,"},
		"the disk":                 {&duckdb.Error{Type: duckdb.ErrorTypeIO, Msg: "kumquat"}, ", since the database could not read or write its files,"},
		"no memory":                {&duckdb.Error{Type: duckdb.ErrorTypeOutOfMemory, Msg: "kumquat"}, ", since the database ran out of memory,"},
		"load.ErrUnknownColumn":    {load.ErrUnknownColumn, ", since a member names no column of the table,"},
		"load.ErrMissingColumn":    {load.ErrMissingColumn, ", since a column that needs a value has none,"},
		"load.ErrColumnType":       {load.ErrColumnType, ", since a value does not fit its column,"},
		"jsonl.ErrDuplicateName":   {jsonl.ErrDuplicateName, ", since a member is named twice,"},
		"jsonl.ErrBlankLine":       {jsonl.ErrBlankLine, ", since the line is blank,"},
		"jsonl.ErrNotObject":       {jsonl.ErrNotObject, ", since the line is not a JSON object,"},
		"jsonl.ErrNotCanonical":    {jsonl.ErrNotCanonical, ", since the line is not in canonical form,"},
		"jsonl.ErrLineTooLong":     {jsonl.ErrLineTooLong, ", since the line is too long,"},
		"jsonl.ErrInexactInteger":  {jsonl.ErrInexactInteger, ", since an integer is not written with its exact digits,"},
		"context.Canceled":         {context.Canceled, ", since the run was stopped,"},
		"context.DeadlineExceeded": {context.DeadlineExceeded, ", since the time for it ran out,"},
	} {
		got := sayable(fmt.Errorf("kumquat above: %w", &jsonl.LineError{Line: 2, Err: fmt.Errorf("kumquat: %w: %w", c.kind, errors.New("kumquat below"))}))
		if !errors.Is(got, c.kind) || !strings.HasPrefix(got.Error(), "line 2 was not loaded"+c.want) || strings.Contains(got.Error(), "kumquat") {
			t.Errorf("%s: sayable = %v, want line 2 was not loaded%s none of its words, and the failure still found", name, got, c.want)
		}
	}
	failed := errors.New("no line of its own")
	for want, err := range map[string]error{"it was not loaded": failed, "one of lines 1 to 9 was not loaded": &load.ChunkError{First: 1, Last: 9, Err: failed}} {
		if got := sayable(err); !errors.Is(got, failed) || !strings.HasPrefix(got.Error(), want) {
			t.Errorf("sayable = %v, want %s, and the failure still found", got, want)
		}
	}
}

// TestARefusedLineNamesWhatIsAtFault: a refused line names the column or the member at fault, and no text of it that
// only a secret would hold.
// Risk: a writer guesses which column is wrong, or a member's name prints a login or steers the terminal.
func TestARefusedLineNamesWhatIsAtFault(t *testing.T) {
	t.Parallel()
	const at = "someone:kumquat@host"
	unknown, missing, wrong, twice := "a member names no column of the table", "a column that needs a value has none",
		"a value does not fit its column", "a member is named twice"
	// by is what was said, with the name where one is shown
	for name, c := range map[string]struct{ line, why, names string }{
		"an unknown member":               {`{"parent_id":"p2","colour":"red"}`, unknown, `"colour"`},
		"an unknown member, a login":      {`{"parent_id":"p2","` + at + `":"red"}`, unknown, ""},
		"an unknown member, a login path": {`{"parent_id":"p2","/kumquat@host":"red"}`, unknown, ""},
		"an unknown member, a control":    {`{"parent_id":"p2","a\u001b[2Jb":"red"}`, unknown, `"a\x1b[2Jb"`},
		"an unknown member, a long one":   {`{"parent_id":"p2","` + strings.Repeat("k", 300) + `":"red"}`, unknown, `"..."`},
		"an unknown member, long words":   {`{"parent_id":"p2","` + strings.Repeat("kk ", 40) + `":"red"}`, unknown, `"..."`},
		"a missing value":                 {`{}`, missing, `"parent_id"`},
		"a wrong type":                    {`{"parent_id":["p2"]}`, wrong, `"parent_id"`},
		"a key twice in a line":           {`{"parent_id":"p2","parent_id":"p3"}`, twice, `"parent_id"`},
		"a key twice in a line, a login":  {`{"` + at + `":1,"` + at + `":2}`, twice, ""},
		"a key twice, within another":     {`{"parent_id":{"a":1,"a":2}}`, twice, `"parent_id.a"`},
		"a key twice within another, at":  {`{"` + at + `":{"a":1,"a":2}}`, twice, ""},
	} {
		_, err := New(fileOf(), nil).Load(t.Context(), testTables(), nil, nil,
			[]model.StoreFile{file("parents.jsonl", `{"parent_id":"p1"}`+"\n"+c.line+"\n")})
		want := "line 2 was not loaded, since " + c.why + ", and what it holds is not shown"
		if c.names != "" {
			want = "line 2 was not loaded, since " + c.why + ": " + c.names + ", and what it holds is not shown"
		}
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "kumquat") {
			t.Errorf("%s: Load = %v, want a refusal that says %s", name, err, want)
		}
	}
	// a column is a name of the table's, which a line can't write: the library's error is built by hand
	for name, c := range map[string]struct {
		kind  error
		why   string
		named func(string) error
	}{
		"a missing value": {load.ErrMissingColumn, missing, func(s string) error { return &load.RowError{Column: s, Err: load.ErrMissingColumn} }},
		"a wrong type":    {load.ErrColumnType, wrong, func(s string) error { return &load.RowError{Column: s, Member: s, Err: load.ErrColumnType} }},
		"a key twice":     {jsonl.ErrDuplicateName, twice, func(s string) error { return &jsonl.MemberError{Member: []string{s}, Err: jsonl.ErrDuplicateName} }},
	} {
		for given, shown := range map[string]string{"word": `: "word"`, at: ""} {
			got := sayable(&jsonl.LineError{Line: 2, Err: c.named(given)})
			want := "line 2 was not loaded, since " + c.why + shown + ", and what it holds is not shown"
			if !errors.Is(got, c.kind) || got.Error() != want {
				t.Errorf("%s, %q: sayable = %v, want %s", name, given, got, want)
			}
		}
	}
}
