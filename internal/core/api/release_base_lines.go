package coreapi

// The rule lines of a base as a release over it writes them: the rules the
// rulebook's lines leave out are gone, a changed value and a level are written
// in, and each line says the rulebook its rule was written in. A release over
// a base is a whole rulebook, so no reader applies the lines again.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// overBaseLines is the rule file name of the base, holding data, as the
// release over it writes it: kept are the base's rules that stay, as
// project.OverBase gave them, and diffs what it said of them. "" data and no
// error: no rule of the file stays.
func overBaseLines(name string, data []byte, base string, kept []model.Rule, diffs []project.BaseDifference) ([]byte, error) {
	var out bytes.Buffer
	for i, line := range fileLines(data) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		v, err := canon.Decode(line)
		obj, ok := v.(canon.Object)
		if err != nil || !ok {
			return nil, fmt.Errorf("%s line %d of the base %s is no JSON object: %w", name, i+1, base, err)
		}
		at := slices.IndexFunc(kept, func(r model.Rule) bool { return obj["id"] == canon.String(r.ID) })
		if at < 0 {
			continue
		}
		if obj["from"] == nil {
			obj["from"] = canon.String(base)
		}
		unlink(obj, kept)
		if level := kept[at].Level; level != "" {
			obj["level"] = canon.String(level)
		}
		if err := changedEntries(obj, kept[at].ID, diffs); err != nil {
			return nil, fmt.Errorf("%s line %d of the base %s: %w", name, i+1, base, err)
		}
		written, err := canon.Encode(obj, canon.Line)
		if err != nil {
			return nil, fmt.Errorf("%s line %d of the base %s: %w", name, i+1, base, err)
		}
		written = append(bytes.TrimRight(written, "\n"), '\n')
		if formed, _ := lineForm(name, written); formed != nil {
			written = formed
		}
		out.Write(written)
	}
	return out.Bytes(), nil
}

// changedEntries writes into the bindings of obj, the line of the rule id, the
// values diffs gives it, as changeBindings sets them on the rule.
func changedEntries(obj canon.Object, id model.RuleID, diffs []project.BaseDifference) error {
	bindings, ok := obj["bindings"].(canon.Array)
	if !ok {
		return nil
	}
	for _, d := range diffs {
		if d.Rule != id || d.Kind != project.DiffValue {
			continue
		}
		raw, err := json.Marshal(d.Is)
		if err != nil {
			return fmt.Errorf("the changed value of %s: %w", d.Key, err)
		}
		is, err := canon.Decode(raw)
		if err != nil {
			return fmt.Errorf("the changed value of %s: %w", d.Key, err)
		}
		for _, v := range bindings {
			b, ok := v.(canon.Object)
			if !ok || b["tool"] != canon.String(d.Tool) || b["entry"] != canon.String(d.Key) ||
				b["severity"] == canon.String(model.SeverityOff) || b["rung"] == canon.Int(model.MaxRung) {
				continue
			}
			_, isObject := is.(canon.Object)
			switch {
			case b["value"] != nil:
				b["value"] = is
			case isObject && b["options"] != nil:
				b["options"] = is
			}
		}
	}
	return nil
}

// ownOverBase refuses a rule of own, the rulebook's, under an id or an alias
// that a rule of base, the whole base, has or had.
func ownOverBase(own, base []model.Rule) error {
	for _, r := range own {
		if slices.ContainsFunc(base, func(b model.Rule) bool { return project.LineNames(b, string(r.ID), "") }) {
			return fmt.Errorf("the rulebook holds the rule %s, and its base has a rule under that id: give the rulebook's own rule another id", model.Shown(string(r.ID)))
		}
	}
	return nil
}

// overLayers holds own, the rulebook's rules, and the rules of the base called
// name, whose release holds book, to what a release over it needs.
func overLayers(own []model.Rule, name string, book model.Book) error {
	if err := ownOverBase(own, book.Rules); err != nil {
		return err
	}
	return fromLayers(book.Rules, name, book.Identity.Bases)
}

// fromLayers refuses a rule of rules, those of the base called base, that says
// it is from a rulebook that is neither that base nor one of below, the layers
// it lists: upgrade tells rules apart by where they are from.
func fromLayers(rules []model.Rule, base string, below []model.Base) error {
	for _, r := range rules {
		if r.From != "" && r.From != base && !slices.ContainsFunc(below, func(b model.Base) bool { return b.Name == r.From }) {
			return fmt.Errorf("the rule %s of the base says it is from %s, which is neither the base nor a layer it lists: the base's release is wrong, so take one that is not",
				model.Shown(string(r.ID)), model.Shown(r.From))
		}
	}
	return nil
}

// unlink takes out of obj, a rule line of the base, each link to a rule that is
// not among kept, so the release holds no link to nothing.
func unlink(obj canon.Object, kept []model.Rule) {
	if v, ok := obj["replaced_by"].(canon.String); ok && !keptName(kept, model.RuleID(v)) {
		delete(obj, "replaced_by")
	}
	links, ok := obj["relations"].(canon.Object)
	if !ok {
		return
	}
	for of, v := range links {
		ids, ok := v.(canon.Array)
		if !ok {
			continue
		}
		left := slices.DeleteFunc(slices.Clone(ids), func(id canon.Value) bool {
			name, ok := id.(canon.String)
			return ok && !keptName(kept, model.RuleID(name))
		})
		if len(left) == 0 {
			delete(links, of)
		} else {
			links[of] = left
		}
	}
	if len(links) == 0 {
		delete(obj, "relations")
	}
}

// keptName is whether name is the id or an alias of a rule of kept.
func keptName(kept []model.Rule, name model.RuleID) bool {
	return slices.ContainsFunc(kept, func(r model.Rule) bool { return r.ID == name || slices.Contains(r.Aliases, name) })
}
