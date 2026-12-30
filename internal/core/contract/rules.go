package contract

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/canon"

	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// ruleWord is a word of the list as the document writes it, its spaces "_".
func ruleWord(s string) string { return strings.ReplaceAll(s, " ", "_") }

// ruleLine is a difference's members but its kind, which the schema gives each
// of the two lists a type of its own for.
type ruleLine struct {
	path                             mc.Text
	reason, owner, approvedBy, until mc.TextOrEmpty
}

func lineOf(d model.RuleDifference) ruleLine {
	return ruleLine{mc.Text(d.Path), mc.TextOrEmpty(d.Reason), mc.TextOrEmpty(d.Owner), mc.TextOrEmpty(d.ApprovedBy), mc.TextOrEmpty(d.Until)}
}

// EncodeRules is the canonical bytes of the document check --list answers
// with: the rules of the pinned release, since the ref where one is named.
// Every list is there, empty where it holds nothing.
func EncodeRules(rulebook, version string, since *model.ListedSince, rows []model.ListedRule) ([]byte, error) {
	doc := mc.RulesDocument{
		Pin:   mc.RulesDocumentPin{Rulebook: mc.Text(rulebook), Version: mc.TextOrEmpty(version)},
		Rules: []mc.RulesDocumentRules{},
	}
	if since != nil {
		doc.Since = &mc.RulesDocumentSince{Ref: mc.Text(since.Ref), Commit: mc.Text(since.Commit)}
	}
	for _, r := range rows {
		row := mc.RulesDocumentRules{
			Rule: mc.ID(r.Rule), From: mc.Text(r.From), Strength: mc.Strength(r.Strength), Status: mc.Status(r.Status),
			Partial: r.Partial, Why: mc.TextOrEmpty(r.Why), NoTool: mc.TextOrEmpty(r.NoTool),
			Differences: []mc.RulesDocumentRulesDifferences{},
		}
		if r.State != "" {
			state := mc.RulesDocumentRulesState(ruleWord(string(r.State)))
			row.State = &state
		}
		for _, d := range r.Differences {
			at := lineOf(d)
			row.Differences = append(row.Differences, mc.RulesDocumentRulesDifferences{
				Kind: mc.RulesDocumentRulesDifferencesKind(d.Kind), Path: at.path, Reason: at.reason, Owner: at.owner, ApprovedBy: at.approvedBy, Until: at.until,
			})
		}
		if w := r.Was; w != nil {
			was := &mc.RulesDocumentRulesWas{
				Taken: mc.RulesDocumentRulesWasTaken(ruleWord(w.Taken)), Strength: mc.Strength(w.Strength),
				Status: mc.Status(w.Status), Differences: []mc.RulesDocumentRulesWasDifferences{},
			}
			for _, d := range w.Differences {
				at := lineOf(d)
				was.Differences = append(was.Differences, mc.RulesDocumentRulesWasDifferences{
					Kind: mc.RulesDocumentRulesWasDifferencesKind(d.Kind), Path: at.path, Reason: at.reason, Owner: at.owner, ApprovedBy: at.approvedBy, Until: at.until,
				})
			}
			row.Was = was
		}
		doc.Rules = append(doc.Rules, row)
	}
	out, err := Encode(Rules, doc)
	if err == nil && since != nil {
		out, err = withNullWas(out)
	}
	if err != nil {
		return nil, fmt.Errorf("encode the listed rules: %w", err)
	}
	return out, nil
}

// withNullWas writes "was": null on each row of a list since a ref that has
// none, a new rule. The generated types leave an absent member and a null one
// apart only on reading.
func withNullWas(doc []byte) ([]byte, error) {
	v, err := canon.Decode(doc)
	if err != nil {
		return nil, fmt.Errorf("read the list again: %w", err)
	}
	top, ok := v.(canon.Object)
	if !ok {
		return nil, fmt.Errorf("read the list again: %T is no object", v)
	}
	rows, ok := top["rules"].(canon.Array)
	if !ok {
		return nil, fmt.Errorf("read the list again: %T is no list", top["rules"])
	}
	for _, row := range rows {
		if o, ok := row.(canon.Object); ok && o["was"] == nil {
			o["was"] = canon.Null{}
		}
	}
	out, err := canon.Encode(top, canon.Document)
	if err != nil {
		return nil, fmt.Errorf("write the list again: %w", err)
	}
	return out, nil
}
