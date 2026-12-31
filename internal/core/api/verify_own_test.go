package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// ownRuleProject is the project's side of verifyWorld with one rule of its own,
// bound to the setting own-wrap of lint-b, and that rule's example pair.
func ownRuleProject(t *testing.T) map[string]string {
	t.Helper()
	const id = "acme.errors.1"
	return map[string]string{
		verifyPin: strings.Replace(skipping(t)[verifyPin], "{", `{"own":"own","name":"acme",`, 1),
		"own/dimensions.jsonl": `{"description":"layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"part","dimension_id":"part","when_missing":"nothing"}
{"description":"concern","dimension_id":"concern","when_missing":"nothing"}
{"description":"kind","dimension_id":"kind","when_missing":"nothing"}
`,
		"own/tags.jsonl": `{"description":"Language","dimension_id":"layer","name":"Language","position":1,"tag_id":"language"}
{"description":"Acme","dimension_id":"part","name":"Acme","position":2,"tag_id":"acme"}
{"description":"Errors","dimension_id":"concern","name":"Errors","position":3,"tag_id":"acme.errors"}
`,
		"own/tag_relations.jsonl": `{"related_tag_id":"language","relation":"implies","tag_id":"acme"}
{"related_tag_id":"acme","relation":"implies","tag_id":"acme.errors"}
`,
		"own/sources.jsonl": `{"attribution":"The Go authors","kind":"guide","locator":"https://go.dev/doc/effective_go","source_id":"effective-go","title":"Effective Go","verified":"2026-11-01"}
`,
		"own/tools.jsonl": `{"description":"lint-b","hand_written_presets":false,"tool_id":"lint-b"}
`,
		"own/language/acme/rules/errors.jsonl": `{"id":"` + id + `","statement":"Name the caller.","strength":"must","status":"active","origin":"authored","tags":["acme","acme.errors"],"pairs":[{"number":1,"target":"source"}],"sources":[{"ref":"effective-go","backs":"statement"}],"bindings":[{"tool":"lint-b","target":"source","entry":"own-wrap","severity":"error","rung":2,"run_point":"push","pair":1,"pair_path":"errors.go"}]}
`,
		"own/pairs/" + id + "/1/good.go": "package x\n",
		"own/pairs/" + id + "/1/bad.go":  "package x // bad\n",
	}
}

// TestVerifyRunsTheExamplesOfAProjectsOwnRule: the examples of a rule of the
// project's own are read from its folder; the rule holds where its config
// refuses the bad one, and is named with the file and the setting where it
// does not.
//
// Risk: they are looked for in the rulebook, and every own rule is not
// checked. Planted failure: all pairs are loaded from the rulebook's folder.
func TestVerifyRunsTheExamplesOfAProjectsOwnRule(t *testing.T) {
	t.Parallel()
	const bound = "errors.go:1:wrap-errors:wrap the error\n"
	for name, tc := range map[string]struct {
		bad  string
		want model.VerifyRule
	}{
		"the setting on":  {bound + "errors.go:1:own-wrap:name the caller\n", model.VerifyRule{Rule: "acme.errors.1", Answer: model.VerifyHolds}},
		"the setting off": {bound, model.VerifyRule{Rule: "acme.errors.1", Answer: model.VerifyNotHolding, Breaks: []model.VerifyBreak{{Tool: "lint-b", Files: []string{"lint.json"}, Setting: "own-wrap"}}}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			change := verifyChange{files: ownRuleProject(t)}
			e, steps := verifyWorldOf(t, false, tc.bad, change)
			seedsBookQueries(e.World)
			e.ReadTables(coreapi.LoadQueries())
			steps.ports.Store = e.Ports().Store
			got, err := coreapi.VerifyProject(t.Context(), steps.ports, string(e.root), verifyPin, e.ask)
			if err != nil {
				t.Fatalf("verify: %v", err)
			}
			if len(got.Rules) != 2 || !reflect.DeepEqual(got.Rules[1], tc.want) {
				t.Errorf("verify = %+v; want the own rule %+v", got, tc.want)
			}
		})
	}
}
