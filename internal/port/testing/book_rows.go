package porttest

import (
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// bookTables is the rows of the queries of a book, by the short names of
// format.LoadQueries, which the caller hands in: a port imports no core.
type bookTables map[string]model.StoreRows

func (t bookTables) add(name string, cells ...any) {
	r := t[name]
	r.Rows = append(r.Rows, cells)
	t[name] = r
}

// empty is every query with its columns and no row.
func emptyBook() bookTables {
	t := bookTables{}
	for name, columns := range map[string]string{
		"rules": "rule_id statement strength status origin replaced_by_rule_id review_by zero_by from_rulebook level", "reasoning": "rule_id definition decision",
		"files": "rule_id n file", "pros": "rule_id n pro", "cons": "rule_id n con", "tags": "rule_id tag_id dimension_id",
		"relations": "rule_id related_rule_id relation", "aliases": "rule_id alias", "sources": "rule_id source_id backs location says", "standing": "rule_id standing",
		"pairs":    "rule_id number target",
		"bindings": "rule_id tool_id target entry entry_value options severity reason misses no_tool fills shown_by rung run_point remedy pair pair_path tightens checker owner n",
		"matchers": "tag_id matcher_kind pattern", "scopes": "rule_id scope_id tag_id dimension_id excluded",
		"exemptions": "rule_id scope_id reason tag_id dimension_id excluded", "terms": "term_id definition literal status",
		"cited": "source_id kind title locator attribution verified", "decisions": "decision_id title text who decided_on supersedes superseded_by",
		"decisionLists": "decision_id list n item",
		"rulebook": "kind name version language min_engine docs_url explorer_url docs_profile contribution checker_proof licence_rules licence_checker_code licence_presets " +
			"statement_words reasoning_words trial_releases review_days agents_max_file_bytes checker_second_reviewer decision_required presets_in_tree private",
		"owners": "owner_id checker_publishers", "base": "other_rulebook version source fingerprint", "publishers": "publisher", "bases": "other_rulebook version fingerprint",
		"base locks": "other_rulebook entry", "base require": "other_rulebook field", "base rules": "other_rulebook rule_id",
		"base allows": "other_rulebook rule_id project reason until_day owner approved_by review_by",
		"testedTools": "tool_id version", "testedPlugins": "name version", "testedAdapters": "name version",
		"require": "n field", "lock": "n entry", "allow": "rule_id project reason until_day owner approved_by review_by",
		"handPresetTool": "tool_id", "toolParts": "tool_id part", "dimensions": "dimension_id description when_missing",
		"signs": "dimension_id tag_id pattern name", "values": "tag_id dimension_id description name", "implies": "tag_id related_tag_id", "ruleFile": "n dimension_id",
		"checkers": checkerColumns,
		"places":   "place_id shape line example exempts one own_groups",
	} {
		t[name] = model.StoreRows{Columns: strings.Fields(columns)}
	}
	return t
}

// BookRows is the rows the store answers for book, by query text. A rule's
// standing and tags are those the rule holds. The layers, parts, concerns and
// kinds come from the book's vocabulary, or from its structure where it has no
// vocabulary.
func BookRows(queries map[string]string, book model.Book) map[string]model.StoreRows {
	t := emptyBook()
	for _, r := range book.Rules {
		t.rule(r)
	}
	t.identity(book)
	t.entities(book)
	t.vocabulary(book)
	out := map[string]model.StoreRows{}
	for name, rows := range t {
		out[queries[name]] = rows
	}
	return out
}

func (t bookTables) rule(r model.Rule) {
	id := string(r.ID)
	t.add("rules", id, r.Statement, string(r.Strength), string(r.Status), string(r.Origin), nullable(string(r.ReplacedBy)), nullable(r.ReviewBy), nullable(r.ZeroBy), nullable(r.From), nullable(string(r.Level)))
	t.add("standing", id, r.Standing)
	for _, a := range slices.Sorted(slices.Values(r.Aliases)) {
		t.add("aliases", id, string(a))
	}
	for i, f := range r.Files {
		t.add("files", id, int64(i+1), f)
	}
	if w := r.Reasoning; w != nil {
		t.add("reasoning", id, nullable(w.Definition), nullable(w.Decision))
		for i, p := range w.Pros {
			t.add("pros", id, int64(i+1), p)
		}
		for i, c := range w.Cons {
			t.add("cons", id, int64(i+1), c)
		}
	}
	for _, tag := range r.Tags {
		t.add("tags", id, tag.Tag, tag.Dimension)
	}
	if rel := r.Relations; rel != nil {
		kinds := map[string][]model.RuleID{"relates": rel.Relates, "conflicts": rel.Conflicts, "depends": rel.Depends, "covers": rel.Covers}
		for _, kind := range slices.Sorted(maps.Keys(kinds)) {
			for _, o := range kinds[kind] {
				t.add("relations", id, string(o), kind)
			}
		}
	}
	for _, c := range r.Sources {
		t.add("sources", id, c.Ref, string(c.Backs), nullable(c.Where), nullable(c.Says))
	}
	for _, p := range r.Pairs {
		t.add("pairs", id, strconv.Itoa(p.Number), string(p.Target))
	}
	for i, b := range r.Bindings {
		// b is a copy: its row is at the place its position gives.
		b.Place = i + 1
		t.add("bindings", BindingCells(id, b)...)
	}
	if s := r.Scope; s != nil {
		t.scope("scopes", id+"-scope", []any{id, id + "-scope"}, s.Parts, s.Paths, s.Kinds)
	}
	for i, x := range r.Exemptions {
		sid := id + "-x" + strconv.Itoa(i)
		t.scope("exemptions", sid, []any{id, sid, x.Reason}, nil, x.Paths, x.Kinds)
	}
}

// scope is the rows of one scope: a tag a part, a kind and a set of globs.
func (t bookTables) scope(name, sid string, head []any, parts, paths, kinds []string) {
	row := func(tag, dimension string) {
		t.add(name, append(slices.Clone(head), tag, dimension, "false")...)
	}
	for _, p := range parts {
		row(p, "part")
	}
	if len(paths) > 0 {
		row(sid+"-paths", "path")
		for _, g := range paths {
			t.add("matchers", sid+"-paths", "path", g)
		}
	}
	for _, k := range kinds {
		row("kind."+k, "kind")
	}
}

// BindingCells is a binding of the rule id as the row of the bindings query.
func BindingCells(id string, b model.Binding) []any {
	asJSON := func(v any) any {
		if v == nil {
			return nil
		}
		data, err := json.Marshal(v)
		if err != nil {
			// a fixture that cannot be written is a cell the load refuses
			return "unencodable: " + err.Error()
		}
		return string(data)
	}
	var options, fills, shownBy, pair, owner any
	if b.Fills != nil {
		fills = asJSON(b.Fills)
	}
	if len(b.ShownBy) > 0 {
		shownBy = asJSON(b.ShownBy)
	}
	if b.Owner != nil {
		owner = asJSON(b.Owner)
	}
	if b.Options != nil {
		options = asJSON(b.Options)
	}
	if b.Pair != 0 {
		pair = strconv.Itoa(b.Pair)
	}
	return []any{id, b.Tool, string(b.Target), b.Key, asJSON(b.Value), options, string(b.Severity), nullable(b.Reason), nullable(b.Misses), nullable(b.NoTool), fills, shownBy,
		strconv.Itoa(int(b.Rung)), string(b.RunPoint), nullable(b.Remedy), pair, nullable(b.PairPath), nullable(string(b.Tightens)), nullable(b.Checker), owner, strconv.Itoa(cmp.Or(b.Place, 1))}
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}
