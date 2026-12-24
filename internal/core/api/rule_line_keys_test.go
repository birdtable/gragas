package coreapi

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALineWithAKeyThatWouldBeDroppedIsRefused: a command that reads a line and
// a load of a rulebook both refuse a misspelt key at any depth, a key named
// twice and a key in another letter case, naming the key.
// Risk: the store takes the line without the key, and an owner, a reason or a
// value is gone with no word of it.
func TestALineWithAKeyThatWouldBeDroppedIsRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, was, is, says string }{
		{"misspelt in a binding", `"reason":"r"`, `"raison":"r"`, "raison"},
		{"misspelt in the reasoning", `"definition":"d"`, `"definiton":"d"`, "definiton"},
		{"misspelt in a source", `"where":"w","says"`, `"wehre":"w","says"`, "wehre"},
		{"misspelt in an exemption", `"reason":"why"`, `"resaon":"why"`, "resaon"},
		{"misspelt in a pair", `"number":1,`, `"number":1,"numbr":1,`, "numbr"},
		{"a key twice", `"severity":"error"`, `"severity":"error","severity":"warning"`, "severity"},
		{"a key twice in a free value", `{"z":1,"a":[]}`, `{"z":1,"z":2}`, `"z" twice`},
		{"another letter case", `"statement":`, `"Statement":`, "Statement"},
		{"another letter case in a binding", `"owner":`, `"Owner":`, "Owner"},
	} {
		line := strings.Replace(wholeLine, c.was, c.is, 1)
		if line == wholeLine {
			t.Fatalf("%s: the line holds no %s", c.name, c.was)
		}
		if _, err := readRuleLine([]byte(line)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: readRuleLine = %v, want it to name %s", c.name, err, c.says)
		}
		// no store is seeded: a load that reaches it fails the test
		_, err := loadTables(context.Background(), porttest.NewWorld(t).Ports().Store, []model.StoreFile{{Name: format.RuleLinesFile, Data: []byte(wholeLine + line)}})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "go.style.1") || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: loadTables = %v, want the rulebook refused, naming the rule and %s", c.name, err, c.says)
		}
	}
}

// TestARuleLineThatIsNoJSONIsRefusedByItsNumber: a load refuses a line the
// reader cannot take whole, naming its number, and passes over an empty one.
// Risk: the store is more lenient than the reader, takes the line and drops a
// key with no word of it.
func TestARuleLineThatIsNoJSONIsRefusedByItsNumber(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, line string }{
		{"a comma before the closing brace", strings.TrimSuffix(wholeLine, "}\n") + ",}\n"},
		{"a rule over two lines", strings.Replace(wholeLine, `,"statement":`, ",\n\"statement\":", 1)},
		{"no object", "null\n"},
	} {
		if c.line == wholeLine {
			t.Fatalf("%s: the line is unchanged", c.name)
		}
		// no store is seeded: a load that reaches it fails the test
		_, err := loadTables(context.Background(), porttest.NewWorld(t).Ports().Store, []model.StoreFile{{Name: format.RuleLinesFile, Data: []byte(wholeLine + "\n" + c.line)}})
		if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "rule line 3") {
			t.Errorf("%s: loadTables = %v, want the rulebook refused at rule line 3", c.name, err)
		}
	}
}

// TestARefusedRuleLineIsNamedInItsOwnFile: two rule files are loaded as one,
// and a line of the second that does not read is named by that file and by its
// number there. Risk: the reader counts through the joined lines and sends the
// person to a line no file has.
func TestARefusedRuleLineIsNamedInItsOwnFile(t *testing.T) {
	t.Parallel()
	f := model.StoreFile{Name: format.RuleLinesFile, Data: []byte(wholeLine + "null\n"),
		From: []model.FileLines{{Path: "core/go/rules/a.jsonl", Lines: 1}, {Path: "core/go/rules/b.jsonl", Lines: 1}}}
	_, err := loadTables(context.Background(), porttest.NewWorld(t).Ports().Store, []model.StoreFile{f})
	if !errors.Is(err, port.ErrRulebookRefused) || !strings.Contains(err.Error(), "rule line 1 of core/go/rules/b.jsonl") {
		t.Errorf("loadTables = %v, want line 1 of the second rule file", err)
	}
}
