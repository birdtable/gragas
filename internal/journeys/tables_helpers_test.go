package journeys

import (
	"fmt"
	"maps"
	"strings"
	"testing"
)

// The parts of a rulebook kept as tables, as a person writes them: an
// identity, a structure of one part and one concern, and one rule. Journeys
// reach gragas only as its binary, so each file is stated as its text.
const (
	vIdentity = `{"checker_second_reviewer":false,"contract":3,"contribution":"open","decision_required":false,"extends":[],"imports":[],"kind":"base","language":"en","licence_rules":"CC-BY-4.0","name":"example","owners":[{"checker_publishers":false,"owner_id":"team-a"}],"reasoning_words":0,"review_days":30,"rule_file_dimensions":["layer","part","concern"],"statement_words":0,"trial_releases":1,"version":"1.0.0"}
`
	vDimensions = `{"description":"layer","dimension_id":"layer","when_missing":"nothing"}
{"description":"part","dimension_id":"part","when_missing":"nothing"}
{"description":"concern","dimension_id":"concern","when_missing":"nothing"}
{"description":"kind","dimension_id":"kind","when_missing":"nothing"}
`
	vTags = `{"description":"Language","dimension_id":"layer","name":"Language","position":1,"tag_id":"language"}
{"description":"Go","dimension_id":"part","name":"Go","position":2,"tag_id":"go"}
{"description":"Errors","dimension_id":"concern","name":"Errors","position":3,"tag_id":"go.errors"}
`
	vRelations = `{"related_tag_id":"language","relation":"implies","tag_id":"go"}
{"related_tag_id":"go","relation":"implies","tag_id":"go.errors"}
`
	vRules = `{"id":"go.errors.1","statement":"Wrap an error.","strength":"must","status":"proposed","origin":"authored","tags":["go","go.errors"]}
`
)

// rulesFile is where the rules of the one concern are kept.
const rulesFile = "language/go/rules/errors.jsonl"

// bookOf is the tables of the one part and concern, holding the rules given.
func bookOf(identity, rules string) map[string]string {
	return map[string]string{
		"rulebook.json":       identity,
		"dimensions.jsonl":    vDimensions,
		"tags.jsonl":          vTags,
		"tag_relations.jsonl": vRelations,
		rulesFile:             rules,
	}
}

// toolRows is tools.jsonl for the tools the rules bind, in the order given,
// which is the order of their names.
func toolRows(names ...string) string {
	var b strings.Builder
	for _, n := range names {
		fmt.Fprintf(&b, `{"description":%q,"hand_written_presets":false,"tool_id":%q}`+"\n", n, n)
	}
	return b.String()
}

// withTested is the identity with a tested set of the tools given, each
// "name version", and the oldest engine.
func withTested(t *testing.T, identity string, tools ...string) string {
	t.Helper()
	rows := make([]string, len(tools))
	for i, tool := range tools {
		name, version, ok := strings.Cut(tool, " ")
		if !ok {
			t.Fatalf("%q is not a name and a version", tool)
		}
		rows[i] = fmt.Sprintf(`{"tool_id":%q,"version":%q}`, name, version)
	}
	out := strings.Replace(identity, `"name":"example",`, `"min_engine":"0.1.0","name":"example",`, 1)
	out = strings.Replace(out, `"trial_releases":`, `"tested_adapters":[],"tested_plugins":[],"tested_tools":[`+strings.Join(rows, ",")+`],"trial_releases":`, 1)
	if out == identity || !strings.Contains(out, "tested_tools") || !strings.Contains(out, "min_engine") {
		t.Fatalf("the identity took no tested set:\n%s", identity)
	}
	return out
}

// plus is base with more laid over it.
func plus(base, more map[string]string) map[string]string {
	out := maps.Clone(base)
	maps.Copy(out, more)
	return out
}
