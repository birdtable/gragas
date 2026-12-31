package main

import (
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

const heldRulebook = `{"only_row":1,"rule_file_dimensions":["part"],"contract":3,"language":"en","kind":"base","name":"book","version":"1.0.0",` +
	`"min_engine":"1.0.0","docs_url":"https://example.com/d","explorer_url":"https://example.com/e",` +
	`"statement_words":0,"reasoning_words":0,"contribution":"open","checker_second_reviewer":false,"checker_proof":"isolated",` +
	`"decision_required":false,"trial_releases":1,"review_days":1,"licence_rules":"MIT","licence_checker_code":"MIT","licence_presets":"MIT"}`

const heldHash = "t2:0000000000000000000000000000000000000000000000000000000000000000"

// spoiled is a case whose held row is row and whose broken one has old
// replaced by bad in it.
func spoiled(check, table, row, old, bad string) brokenRows {
	if !strings.Contains(row, old) {
		panic("the row of " + check + " does not hold " + old)
	}
	return brokenRows{
		check:  check,
		held:   storeRows{table: {row}},
		broken: storeRows{table: {strings.Replace(row, old, bad, 1)}},
	}
}

func tagCase(check, dimension, id, bad string) brokenRows {
	return spoiled(check, "tags", `{"tag_id":"`+id+`","dimension_id":"`+dimension+`","description":"x"}`, `"`+id+`"`, `"`+bad+`"`)
}

func shapeCases() []brokenRows {
	const (
		source   = `{"source_id":"s1","kind":"guide","title":"t","locator":"x","verified":"2026-01-02"}`
		term     = `{"term_id":"a-term","definition":"x"}`
		tool     = `{"tool_id":"a-tool","description":"x","hand_written_presets":false}`
		cite     = `{"rule_id":"go.errors.1","n":1,"source_id":"s1","backs":"statement","says":"wrap them"}`
		relation = `{"rule_id":"go.errors.1","related_rule_id":"go.errors.2","relation":"relates"}`
		pair     = `{"rule_id":"go.errors.1","number":1,"target":"source"}`
		binding  = heldBinding + `"severity":"off","reason":"x","checker":"a-check"}`
		layer    = `{"other_rulebook":"other","version":"1.0.0","fingerprint":"` + heldHash + `"}`
		baseRow  = `{"other_rulebook":"other","version":"1.0.0","fingerprint":"` + heldHash + `","publishers":[]}`
	)
	const ownerCheck = "a binding's owner says what its place is, a file or a folder, one in the repository"
	owned := heldBinding + `"severity":"error","owner":{"what":"w","place":"file","per":"repository"}}`
	dated := strings.Replace(heldRule, `}`, `,"review_by":"2026-01-02"}`, 1)
	return append(append(concernCases(), positionCases()...), []brokenRows{
		toolPartCase(),
		tagCase("no part is named "+model.EnginePart, "part", "go", model.EnginePart),
		tagCase("a layer's id is a slug", "layer", "code", "Code"),
		tagCase("a part's id is lower-case letters", "part", "go", "go-1"),
		tagCase("a concern's id is its part, a full stop and a slug", "concern", "go.errors", "errors"),
		tagCase("a kind's id is kind, a full stop and a slug", "kind", "kind.service", "service"),
		spoiled("a rule's id is part, concern and number", "rules", heldRule, "go.errors.1", "go.errors.01"),
		spoiled("a source's id is a slug", "sources", source, `"s1"`, `"S 1"`),
		spoiled("a decision's id is a slug", "decisions", heldDecision, `"d1"`, `"d_1"`),
		spoiled("a term's id is a slug", "terms", term, "a-term", "a term"),
		spoiled("a tool's id is a slug", "tools", tool, "a-tool", "a--tool"),
		spoiled("a binding's checker is a slug", "bindings", binding, "a-check", "../check"),
		spoiled(ownerCheck, "bindings", owned, `"what":"w",`, ""),
		spoiled(ownerCheck, "bindings", owned, `"what":"w"`, `"what":" \t\n "`),
		spoiled(ownerCheck, "bindings", owned, `"place":"file"`, `"place":"line"`),
		spoiled(ownerCheck, "bindings", owned, `"per":"repository"`, `"per":"program"`),
		spoiled(ownerCheck, "bindings", owned, `"per":"repository"`, `"par":"repository"`),
		spoiled("a rule's review date is a date", "rules", dated, "2026-01-02", "soon"),
		spoiled("a rule's zero-by date is a date", "rules", strings.Replace(dated, "review_by", "zero_by", 1), "2026-01-02", "soon"),
		spoiled("a source's verified date is a date", "sources", source, "2026-01-02", "2026-1-2"),
		spoiled("a decision's date is a date", "decisions", heldDecision, "2026-01-02", "2 Jan 2026"),
		spoiled("what a source says is at most 40 words", "rule_sources", cite, "wrap them", strings.Repeat("w ", 41)),
		spoiled("what a source says is at least 3 characters", "rule_sources", cite, "wrap them", "ok"),
		spoiled("a relation is one the rulebook knows", "rule_relations", relation, "relates", "likes"),
		spoiled("a pair's target is one the rulebook knows", "example_pairs", pair, "source", "sources"),
		spoiled("a binding's target is one the rulebook knows", "bindings", binding, "source", "sources"),
		spoiled("a rulebook's name is a slug", "rulebook", heldRulebook, `"book"`, `"A Book"`),
		spoiled("a rulebook's version is three numbers", "rulebook", heldRulebook, `"version":"1.0.0"`, `"version":"1.0"`),
		spoiled("the least engine version is three numbers", "rulebook", heldRulebook, `"min_engine":"1.0.0"`, `"min_engine":"v1.0.0"`),
		spoiled("the address of the rulebook's pages is an https address", "rulebook", heldRulebook, "https://example.com/d", "http://example.com/d"),
		spoiled("the address of the rulebook's explorer is an https address", "rulebook", heldRulebook, "https://example.com/e", "example.com/e"),
		spoiled("the version of a rulebook's base is three numbers", "rulebook_base", baseRow, "1.0.0", "1.0"),
		spoiled("the fingerprint of a rulebook's base is a content hash", "rulebook_base", baseRow, heldHash, "t2:0"),
		spoiled("the name of a layer below a rulebook is a slug", "rulebook_bases", layer, `"other"`, `"../x"`),
		spoiled("the version of a layer below a rulebook is three numbers", "rulebook_bases", layer, "1.0.0", "1"),
		spoiled("the fingerprint of a layer below a rulebook is a content hash", "rulebook_bases", layer, heldHash, "sha256:0"),
	}...)
}

// toolPartCase is a tool for a part the vocabulary has, beside one that names
// none, and the same tool for a part no tag is.
func toolPartCase() brokenRows {
	rows := func(part string) storeRows {
		return storeRows{
			"tags": {`{"tag_id":"go","dimension_id":"part","description":"x"}`},
			"tools": {
				`{"tool_id":"a-tool","description":"x","hand_written_presets":false,"parts":["` + part + `"]}`,
				`{"tool_id":"b-tool","description":"x","hand_written_presets":false}`,
			},
		}
	}
	return brokenRows{check: "a tool's part is a part of the vocabulary", held: rows("go"), broken: rows("ts")}
}

// positionCases are two parts of one layer, and two layers, at one position.
func positionCases() []brokenRows {
	return append(tagPositionCases(), decisionPositionCase())
}

// decisionPositionCase is two decisions of one day at one position.
func decisionPositionCase() brokenRows {
	decision := func(id, position string) string {
		return `{"decision_id":"` + id + `","title":"t","text":"x","rejected":[],"cited_sources":[],"cited_rules":[],"cited_bindings":[],"who":"w","decided_on":"2026-01-02","position":` + position + `}`
	}
	return brokenRows{
		check:  "two decisions of one day stand at different positions",
		held:   storeRows{"decisions": {decision("a", "1"), decision("b", "2")}},
		broken: storeRows{"decisions": {decision("a", "1"), decision("b", "1")}},
	}
}

func tagPositionCases() []brokenRows {
	const check = "sibling tags stand at different positions"
	tag := func(id, dimension, position string) string {
		return `{"tag_id":"` + id + `","dimension_id":"` + dimension + `","description":"x","position":` + position + `}`
	}
	implies := func(part string) string {
		return `{"tag_id":"` + part + `","related_tag_id":"code","relation":"implies"}`
	}
	under := []string{implies("go"), implies("sql")}
	return []brokenRows{
		{
			check:  check,
			held:   storeRows{"tags": {tag("code", "layer", "1"), tag("go", "part", "1"), tag("sql", "part", "2")}, "tag_relations": under},
			broken: storeRows{"tags": {tag("code", "layer", "1"), tag("go", "part", "1"), tag("sql", "part", "1")}, "tag_relations": under},
		},
		{
			check:  check,
			held:   storeRows{"tags": {tag("code", "layer", "1"), tag("ops", "layer", "2")}},
			broken: storeRows{"tags": {tag("code", "layer", "1"), tag("ops", "layer", "1")}},
		},
	}
}

// concernCases break a concern's one part: none, two, and one its id does not
// begin with.
func concernCases() []brokenRows {
	const check = "a concern implies one part, the one its id begins with"
	tag := func(id, dimension string) string {
		return `{"tag_id":"` + id + `","dimension_id":"` + dimension + `","description":"x"}`
	}
	implies := func(part string) string {
		return `{"tag_id":"go.errors","related_tag_id":"` + part + `","relation":"implies"}`
	}
	tags := []string{tag("go", "part"), tag("sql", "part"), tag("go.errors", "concern")}
	var out []brokenRows
	for _, broken := range [][]string{{}, {implies("go"), implies("sql")}, {implies("sql")}} {
		rows := storeRows{"tags": tags}
		if len(broken) > 0 {
			rows["tag_relations"] = broken
		}
		held := storeRows{"tags": tags, "tag_relations": {implies("go")}}
		out = append(out, brokenRows{check: check, held: held, broken: rows})
	}
	return out
}
