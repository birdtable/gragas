package coreapi_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestTheProjectDocumentIsTheOneGragasDevReads: the documents cmd/gragas-dev
// holds its self-check reader to (testdata/check) are what ProjectDocOf writes
// for a run that ended done, for one that ended findings, and for one that
// ended done listing a finding. Risk: a reader tested against a document the
// check does not write, so a green check reads as red, or a finding is not seen.
func TestTheProjectDocumentIsTheOneGragasDevReads(t *testing.T) {
	t.Parallel()
	finding := model.ProjectCheck{Findings: []model.GateFinding{{Kind: model.GateToolConfig, Rule: "go.cycle.2",
		Entity: ".golangci.yml", Msg: "the linter the rule binds is not on"}}}
	for _, c := range []struct {
		file  string
		check model.ProjectCheck
		word  model.Word
	}{
		{"done.json", model.ProjectCheck{}, model.Done},
		{"findings.json", model.ProjectCheck{}, model.Findings},
		{"done-finding.json", finding, model.Done},
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", "cmd", "gragas-dev", "testdata", "check", c.file))
		if err != nil {
			t.Fatal(err)
		}
		want, err := json.Marshal(coreapi.ProjectDocOf(c.check, c.word))
		if err != nil {
			t.Fatal(err)
		}
		var a, b any
		if err := json.Unmarshal(raw, &a); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(want, &b); err != nil {
			t.Fatal(err)
		}
		if !jsonEqual(a, b) {
			t.Errorf("%s is %s; ProjectDocOf writes %s", c.file, raw, want)
		}
	}
}

func jsonEqual(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// TestTheProjectDocumentGivesTheMustRulesNotKnownToRunInCI: the number is in
// the document under its key, and no key is there at 0. Risk: the closing line
// says a number that a reader of --json never gets.
func TestTheProjectDocumentGivesTheMustRulesNotKnownToRunInCI(t *testing.T) {
	t.Parallel()
	for n, want := range map[int]string{0: "", 3: "3"} {
		raw, err := json.Marshal(coreapi.ProjectDocOf(model.ProjectCheck{MustNotInCI: n}, model.Done))
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]json.RawMessage
		if err := json.Unmarshal(raw, &doc); err != nil {
			t.Fatal(err)
		}
		if got := string(doc["must_rules_not_known_in_ci"]); got != want {
			t.Errorf("%d rules: the key holds %q, want %q in %s", n, got, want, raw)
		}
	}
}
