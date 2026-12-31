package porttest

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// BookFiles is book as the files of a rulebook kept as tables, each by its path
// under the rulebook's folder. A rule lies in the file of the layer, part and
// concern its id names. A book that says no kind or language is a base rulebook
// in en, and a rule that says no tags has those its id and scope give. What the
// tables cannot hold (a rule's owner, anchors, tested kits,
// committed generated files) is left out.
func BookFiles(book model.Book) map[string]string {
	w := tableWriter{}
	structure := book.Structure
	vocabulary := book.Vocabulary
	if len(vocabulary.Tags) == 0 {
		vocabulary = vocabularyOf(structure, vocabulary)
	}
	if len(vocabulary.RuleFileDimensions) == 0 {
		vocabulary.RuleFileDimensions = []string{"layer", "part", "concern"}
	}
	w.words(vocabulary)
	w.entities(book)
	tools := map[string]bool{}
	for _, tool := range book.Identity.HandWrittenPresets {
		tools[tool] = true
	}
	for tool := range book.ToolParts {
		uses(tools, tool)
	}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			uses(tools, b.Tool)
		}
		w.rule(r, layerOf(vocabulary, part(r.ID)))
	}
	for _, tool := range slices.Sorted(maps.Keys(tools)) {
		row := map[string]any{"tool_id": tool, "description": tool, "hand_written_presets": tools[tool]}
		if parts := book.ToolParts[tool]; len(parts) > 0 {
			row["parts"] = parts
		}
		w.add("tools.jsonl", row)
	}
	out := map[string]string{"rulebook.json": identityFile(book.Identity, vocabulary.RuleFileDimensions)}
	maps.Copy(out, w)
	return out
}

// uses notes tool in tools, leaving what is already said of it.
func uses(tools map[string]bool, tool string) {
	if _, noted := tools[tool]; !noted {
		tools[tool] = false
	}
}

// tableWriter is the table files written so far, by path.
type tableWriter map[string]string

// add writes row as a line of the file at path, without the cells that say
// nothing.
func (w tableWriter) add(path string, row map[string]any) {
	maps.DeleteFunc(row, func(_ string, v any) bool { return v == nil || v == "" })
	w[path] += written(row) + "\n"
}

func written(v any) string {
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		// a fixture that cannot be written is a line the load refuses
		return "unencodable: " + err.Error()
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// fields is v as the object its JSON names give.
func fields(v any) map[string]any {
	var out map[string]any
	d := json.NewDecoder(strings.NewReader(written(v)))
	d.UseNumber()
	if err := d.Decode(&out); err != nil {
		return map[string]any{"unencodable": err.Error()}
	}
	return out
}

func part(id model.RuleID) string {
	name, _, _ := strings.Cut(string(id), ".")
	return name
}

// tagIDs are the ids of tags written dimension:id, as an exemption holds them.
func tagIDs(tags []string) []string {
	var ids []string
	for _, t := range tags {
		_, id, _ := strings.Cut(t, ":")
		ids = append(ids, id)
	}
	return ids
}

func layerOf(v model.Vocabulary, part string) string {
	for _, t := range v.Tags {
		if t.ID == part && t.Dimension == "part" && len(t.Implies) > 0 {
			return t.Implies[0]
		}
	}
	return part
}

func (w tableWriter) words(v model.Vocabulary) {
	for _, d := range v.Dimensions {
		w.add("dimensions.jsonl", map[string]any{"dimension_id": d.ID, "description": d.Description, "when_missing": d.WhenMissing})
	}
	for i, t := range v.Tags {
		w.add("tags.jsonl", map[string]any{"tag_id": t.ID, "dimension_id": t.Dimension, "description": t.Description, "name": t.Name, "position": i + 1})
		for _, to := range t.Implies {
			w.add("tag_relations.jsonl", map[string]any{"tag_id": t.ID, "relation": "implies", "related_tag_id": to})
		}
	}
	for _, p := range v.Places {
		w.add("places.jsonl", map[string]any{"place_id": p.ID, "shape": p.Shape, "line": p.Line, "example": p.Example, "exempts": p.Exempts, "one": p.One, "own_groups": p.OwnGroups})
	}
}

func (w tableWriter) entities(book model.Book) {
	for _, x := range book.Terms {
		w.add("terms.jsonl", map[string]any{"term_id": x.Slug, "definition": x.Definition, "literal": x.Literal, "status": string(x.Status)})
	}
	for _, s := range book.Sources {
		w.add("sources.jsonl", map[string]any{"source_id": s.Slug, "kind": string(s.Kind), "title": s.Title, "locator": s.Locator, "attribution": s.Attribution, "verified": s.Verified})
	}
	for i, d := range book.Decisions {
		cites := model.Cites{}
		if d.Cites != nil {
			cites = *d.Cites
		}
		w.add("decisions.jsonl", map[string]any{"decision_id": d.Slug, "position": i + 1, "title": d.Title, "text": d.Text, "who": d.Who, "decided_on": d.Date,
			"supersedes": d.Supersedes, "superseded_by": d.SupersededBy, "rejected": orNone(d.Rejected), "cited_sources": orNone(cites.Sources),
			"cited_rules": orNone(cites.Rules), "cited_bindings": orNone(cites.Bindings)})
	}
}

// orNone is list, empty and not null where there is none.
func orNone[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// scope writes one scope over tags and globs, a globs' tag being its own, and
// answers its id.
func (w tableWriter) scope(id string, tags, globs []string) string {
	w.add("scopes.jsonl", map[string]any{"scope_id": id, "description": id})
	if len(globs) > 0 {
		if !strings.Contains(w["dimensions.jsonl"], `"dimension_id":"path"`) {
			w.add("dimensions.jsonl", map[string]any{"dimension_id": "path", "description": "path", "when_missing": "nothing"})
		}
		tag := id + "-paths"
		w.add("tags.jsonl", map[string]any{"tag_id": tag, "dimension_id": "path", "description": tag})
		for _, g := range globs {
			w.add("tag_matchers.jsonl", map[string]any{"tag_id": tag, "matcher_kind": "path", "pattern": g})
		}
		tags = append(slices.Clone(tags), tag)
	}
	for _, tag := range tags {
		w.add("scope_tags.jsonl", map[string]any{"scope_id": id, "tag_id": tag, "is_excluded": false})
	}
	return id
}

func kindTags(kinds []string) []string {
	var out []string
	for _, k := range kinds {
		out = append(out, model.KindDimension+"."+k)
	}
	return out
}

func (w tableWriter) rule(r model.Rule, layer string) {
	line := fields(r)
	for _, gone := range []string{"scope", "owner"} {
		delete(line, gone)
	}
	var tags []string
	for _, t := range r.Tags {
		tags = append(tags, t.Tag)
	}
	concern := "general"
	if steps := strings.Split(string(r.ID), "."); len(steps) > 2 {
		concern = steps[1]
	}
	if len(tags) == 0 {
		tags = []string{part(r.ID), part(r.ID) + "." + concern}
		if s := r.Scope; s != nil {
			tags = append(tags, kindTags(s.Kinds)...)
		}
	}
	line["tags"] = tags
	if r.From != "" {
		line["from"] = r.From
	}
	if r.Level != "" {
		line["level"] = r.Level
	}
	if s := r.Scope; s != nil {
		line["scopes"] = []string{w.scope(string(r.ID)+"-scope", append(slices.Clone(s.Parts), kindTags(s.Kinds)...), s.Paths)}
	}
	var exemptions []any
	for i, x := range r.Exemptions {
		id := string(r.ID) + "-x" + string(rune('a'+i))
		exemptions = append(exemptions, map[string]any{"scope": w.scope(id, append(kindTags(x.Kinds), tagIDs(x.Tags)...), x.Paths), "reason": x.Reason})
	}
	if exemptions != nil {
		line["exemptions"] = exemptions
	}
	var bindings []any
	for _, b := range r.Bindings {
		cells := fields(b)
		cells["entry"] = cells["key"]
		delete(cells, "key")
		bindings = append(bindings, cells)
	}
	if bindings != nil {
		line["bindings"] = bindings
	}
	w.add(layer+"/"+part(r.ID)+"/rules/"+concern+".jsonl", line)
}

// identityFile is rulebook.json as id says it.
func identityFile(id model.RulebookIdentity, ruleFiles []string) string {
	g := id.Governance
	file := map[string]any{"contract": model.FormatVersion, "name": id.Name, "version": id.Version, "kind": cmp.Or(string(id.Kind), "base"),
		"language": cmp.Or(id.Language, "en"), "docs_url": id.DocsURL, "explorer_url": id.ExplorerURL, "docs_profile": id.DocsProfile,
		"contribution": string(g.Contribution), "checker_second_reviewer": g.CheckerSecondReviewer, "checker_proof": string(g.CheckerProof),
		"decision_required": g.DecisionRequired, "trial_releases": g.TrialReleases, "review_days": g.ReviewDays,
		"licence_rules": id.Licences.Rules, "licence_checker_code": id.Licences.CheckerCode, "licence_presets": id.Licences.Presets,
		"rule_file_dimensions": ruleFiles}
	if id.Private {
		file["private"] = true
	}
	if len(id.Require) > 0 {
		file["require"] = id.Require
	}
	if len(id.Lock) > 0 {
		file["lock"] = id.Lock
	}
	if len(id.Allow) > 0 {
		file["allow"] = id.Allow
	}
	if id.PresetsInTree != nil {
		file["presets_in_tree"] = *id.PresetsInTree
	}
	var words, reasoning int
	if b := id.Budgets; b != nil {
		words, reasoning = b.StatementWords, b.ReasoningWords
	}
	file["statement_words"], file["reasoning_words"] = words, reasoning
	if s := id.Settings; s != nil && s.AgentsMaxFileBytes != 0 {
		file["agents_max_file_bytes"] = s.AgentsMaxFileBytes
	}
	var owners []any
	for _, o := range id.Owners {
		owners = append(owners, map[string]any{"owner_id": o, "checker_publishers": slices.Contains(g.CheckerPublishers, o)})
	}
	if b := id.Base; b != nil {
		file["base"] = map[string]any{"name": b.Name, "version": b.Version, "source": b.Source, "fingerprint": string(b.Fingerprint), "publishers": orNone(b.Publishers)}
	}
	if len(id.Bases) > 0 {
		file["bases"] = belowRows(id.Bases)
	}
	file["owners"] = orNone(owners)
	if t := id.Tested; t != nil {
		file["min_engine"] = t.MinEngine
		var tools []any
		for _, v := range t.Tools {
			tools = append(tools, map[string]any{"tool_id": v.Name, "version": v.Version})
		}
		file["tested_tools"], file["tested_plugins"], file["tested_adapters"] = orNone(tools), orNone(t.Plugins), orNone(t.Adapters)
	}
	maps.DeleteFunc(file, func(_ string, v any) bool { return v == "" })
	return written(file) + "\n"
}

// belowRows are the layers below a release made on a base, as rulebook.json
// says them.
func belowRows(bases []model.Base) []any {
	var below []any
	for _, b := range bases {
		row := map[string]any{"name": b.Name, "version": b.Version, "fingerprint": string(b.Fingerprint)}
		if len(b.Lock) > 0 {
			row["lock"] = b.Lock
		}
		if len(b.Allow) > 0 {
			row["allow"] = b.Allow
		}
		if len(b.Require) > 0 {
			row["require"], row["require_rules"] = b.Require, b.RequireRules
		}
		below = append(below, row)
	}
	return below
}
