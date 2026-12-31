package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARulebookFileLocksOnlyRulesInForceAndOpensOnlyThose: lock names active or
// trial rules and their subjects, once each, and a row of allow opens one of
// them for one project until a day, with what require asks for.
//
// Risk: a mistyped lock holds nothing unsaid, or an opening never ends. Planted:
// a check of lockChecks left out.
func TestARulebookFileLocksOnlyRulesInForceAndOpensOnlyThose(t *testing.T) {
	t.Parallel()
	checks := slices.DeleteFunc(contract.RulebookFileChecks(), func(c port.TableCheck) bool {
		return !strings.Contains(c.Name, "lock") && !strings.Contains(c.Name, "allow")
	})
	names := contract.TableFiles()
	names["rulebook_file"] = "rulebook_file.jsonl"
	rows := map[string]string{
		"dimensions.jsonl": `{"dimension_id":"subject","description":"d"}`,
		"tags.jsonl":       `{"tag_id":"subject.errors","dimension_id":"subject","description":"d"}`,
		"rules.jsonl": `{"rule_id":"go.a.1","statement":"s","strength":"must","status":"active","origin":"authored"}` + "\n" +
			`{"rule_id":"go.b.1","statement":"s","strength":"must","status":"proposed","origin":"authored"}` + "\n" +
			`{"rule_id":"go.c.1","statement":"s","strength":"must","status":"trial","origin":"authored"}`,
		"rule_tags.jsonl": `{"rule_id":"go.a.1","tag_id":"subject.errors"}`,
	}
	const line = `{"rule":"go.a.1","project":"billing","reason":"a move","until":"2027-03-01"}`
	allow := func(lines ...string) string {
		return `,"lock":["go.a.1"],"allow":[` + strings.Join(lines, ",") + `]`
	}
	for name, c := range map[string]struct{ member, says string }{
		"no lock":               {"", ""},
		"a rule and a subject":  {`,"lock":["go.c.1","subject:errors"]`, ""},
		"an opening":            {allow(line), ""},
		"by the subject":        {`,"lock":["subject:errors"],"allow":[` + line + `]`, ""},
		"no such rule":          {`,"lock":["go.z.1"]`, "a row of lock is an active or trial rule"},
		"a proposed rule":       {`,"lock":["go.b.1"]`, "a row of lock is an active or trial rule"},
		"no such subject":       {`,"lock":["subject:none"]`, "a row of lock is an active or trial rule"},
		"a rule twice":          {`,"lock":["go.a.1","go.a.1"]`, "lock names a rule or a subject once"},
		"an empty lock":         {`,"lock":[]`, "lock names a rule where rulebook.json writes it"},
		"another key":           {allow(strings.Replace(line, `"reason"`, `"why":"x","reason"`, 1)), "and no more"},
		"no project":            {allow(strings.Replace(line, `"project":"billing",`, "", 1)), "leaves none of"},
		"no day":                {allow(strings.Replace(line, `,"until":"2027-03-01"`, "", 1)), "leaves none of"},
		"a day that is none":    {allow(strings.Replace(line, "2027-03-01", "2027-02-30", 1)), "are days"},
		"a rule not locked":     {allow(strings.Replace(line, "go.a.1", "go.c.1", 1)), "opens a rule the rulebook locks"},
		"an opening of no rule": {allow(strings.Replace(line, "go.a.1", "go.z.1", 1)), "opens a rule the rulebook locks"},
		"two days for one":      {allow(line, strings.Replace(line, "2027-03-01", "2027-04-01", 1)), "one row for a rule and a project"},
		"without an asked name": {`,"require":["approved_by"]` + allow(line), "holds each field require asks for"},
	} {
		files := []model.StoreFile{{Name: "rulebook_file.jsonl", Data: []byte(`{"name":"acme"` + c.member + `}` + "\n")}}
		for file, data := range rows {
			files = append(files, model.StoreFile{Name: file, Data: []byte(data + "\n")})
		}
		rb, err := store.New(names, nil).Load(t.Context(), append(contract.Tables(), contract.RulebookFile()), checks, nil, files)
		if err == nil {
			_ = rb.Close()
		}
		if c.says == "" && err != nil || c.says != "" && (err == nil || !strings.Contains(err.Error(), c.says)) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

// TestARulebookFilesBaseTakesNothingOfALayer: base, which a person writes, holds
// no lock, allow, require or require_rules: a release alone writes those, into a
// layer of bases.
//
// Risk: a person locks or opens a rule of the base from over it. Planted: the
// check of base's keys left out.
func TestARulebookFilesBaseTakesNothingOfALayer(t *testing.T) {
	t.Parallel()
	checks := slices.DeleteFunc(contract.RulebookFileChecks(), func(c port.TableCheck) bool {
		return !strings.HasPrefix(c.Name, "base holds name")
	})
	names := contract.TableFiles()
	names["rulebook_file"] = "rulebook_file.jsonl"
	for name, members := range map[string]string{
		"a base alone":    "",
		"a lock":          `,"lock":["go.a.1"]`,
		"an allow":        `,"allow":[]`,
		"a require":       `,"require":["reason"]`,
		"a require_rules": `,"require_rules":["go.a.1"]`,
	} {
		base := `{"name":"parent","version":"1.0.0"` + members
		files := []model.StoreFile{{Name: "rulebook_file.jsonl", Data: []byte(`{"name":"acme","base":` + base + "}}\n")}}
		rb, err := store.New(names, nil).Load(t.Context(), append(contract.Tables(), contract.RulebookFile()), checks, nil, files)
		if err == nil {
			_ = rb.Close()
		}
		if members == "" && err != nil || members != "" && (err == nil || !strings.Contains(err.Error(), "and no more")) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
