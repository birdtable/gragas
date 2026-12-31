package coreapi

import (
	"bytes"
	"testing"
)

// wholeLine has every key a rule line can hold, each in its ruled place, and
// free values whose own keys stand in no order.
const wholeLine = `{"id":"go.style.1","aliases":["golang.style.1"],"statement":"a <b> & c","strength":"must","status":"retired","replaced_by":"go.style.2","review_by":"2027-03-01","zero_by":"2027-06-01","origin":"migrated","files":["**/*.go"],"scopes":["tests"],"tags":["go","lang"],"reasoning":{"definition":"d","pros":["p"],"cons":["c"],"decision":"wrap"},"sources":[{"ref":"r","where":"w","says":"s","backs":"statement"}],"relations":{"relates":["go.style.2"]},"exemptions":[{"scope":"tests","reason":"why"}],"pairs":[{"number":1,"target":"go"}],"bindings":[{"tool":"t","target":"go","entry":"e","value":{"z":1,"a":[]},"severity":"error","rung":2,"run_point":"commit","pair":1,"pair_path":"p","reason":"r","misses":"m","fills":{"z":"b","a":"c"},"options":{"z":1.50,"a":null},"remedy":"x","tightens":"y","checker":"k","owner":{"what":"w"}}]}` + "\n"

// TestARuleLineReadAndWrittenIsTheSameBytes: every key is read into its field
// and written back where it stood, a free value as it was.
// Risk: a command that changes one field of a rule reorders, rewrites or drops
// the rest of its line.
func TestARuleLineReadAndWrittenIsTheSameBytes(t *testing.T) {
	t.Parallel()
	rule, err := readRuleLine([]byte(wholeLine))
	if err != nil {
		t.Fatal(err)
	}
	got, err := writeRuleLine(rule)
	if err != nil || !bytes.Equal(got, []byte(wholeLine)) {
		t.Fatalf("%v\n%s\nwant\n%s", err, got, wholeLine)
	}
	if _, err := readRuleLine([]byte(`{"id":"go.style.1","note":"x"}`)); err == nil {
		t.Error("a key no field holds was read, so writing the line again would lose it")
	}
}

// FuzzRuleLine: whatever a line holds, reading it never fails the program, and
// a line that reads is written as one that reads again to the same bytes.
func FuzzRuleLine(f *testing.F) {
	f.Add([]byte(wholeLine))
	f.Add([]byte(`{"id":1}`))
	f.Fuzz(func(t *testing.T, line []byte) {
		rule, err := readRuleLine(line)
		if err != nil {
			return
		}
		once, err := writeRuleLine(rule)
		if err != nil {
			t.Fatal(err)
		}
		again, err := readRuleLine(once)
		if err != nil {
			t.Fatal(err)
		}
		if twice, err := writeRuleLine(again); err != nil || !bytes.Equal(once, twice) {
			t.Fatalf("%v\n%s\n%s", err, once, twice)
		}
	})
}
