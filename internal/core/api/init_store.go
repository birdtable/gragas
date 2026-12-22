package coreapi

import (
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/go-files/jsonl"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// The rows init writes, each named as the columns of its table. A column left
// out is null.
type (
	initRulebookRow struct {
		Contract              int      `json:"contract"`
		Kind                  string   `json:"kind"`
		Name                  string   `json:"name"`
		Version               string   `json:"version"`
		Language              string   `json:"language"`
		RuleFileDimensions    []string `json:"rule_file_dimensions"`
		DocsURL               *string  `json:"docs_url"`
		StatementWords        int      `json:"statement_words"`
		ReasoningWords        int      `json:"reasoning_words"`
		Contribution          string   `json:"contribution"`
		CheckerSecondReviewer bool     `json:"checker_second_reviewer"`
		CheckerProof          *string  `json:"checker_proof"`
		DecisionRequired      bool     `json:"decision_required"`
		TrialReleases         int      `json:"trial_releases"`
		ReviewDays            int      `json:"review_days"`
		MinEngine             string   `json:"min_engine"`
		LicenceRules          string   `json:"licence_rules"`
		LicenceCheckerCode    *string  `json:"licence_checker_code"`
		LicencePresets        *string  `json:"licence_presets"`
	}
	initOwnerRow struct {
		OwnerID           string `json:"owner_id"`
		CheckerPublishers bool   `json:"checker_publishers"`
	}
	initExtendsRow struct {
		OtherRulebook string  `json:"other_rulebook"`
		Version       string  `json:"version"`
		Source        *string `json:"source"`
		ContentHash   string  `json:"content_hash"`
	}
	initImportRow struct {
		OtherRulebook string   `json:"other_rulebook"`
		Version       string   `json:"version"`
		Source        *string  `json:"source"`
		ContentHash   string   `json:"content_hash"`
		Takes         []string `json:"takes"`
	}
	initDimensionRow struct {
		DimensionID string `json:"dimension_id"`
		Description string `json:"description"`
		WhenMissing string `json:"when_missing"`
	}
	initTagRow struct {
		TagID       string `json:"tag_id"`
		DimensionID string `json:"dimension_id"`
		Description string `json:"description"`
		Position    int    `json:"position"`
	}
	initRelationRow struct {
		TagID        string `json:"tag_id"`
		RelatedTagID string `json:"related_tag_id"`
		Relation     string `json:"relation"`
	}
)

// initTables are the table files of a rulebook the form makes, with no rule
// yet: who it is, and its first layer and part as tags. The same form gives the
// same bytes. It reads nothing and decides nothing of what is already in the
// folder.
func initTables(f model.InitForm) ([]model.Target, error) {
	if p := format.InitProblem(f); p != "" {
		return nil, errors.New(p)
	}
	tables := initRows(f)
	var out []model.Target
	for _, name := range format.InitFiles() {
		var data []byte
		for _, row := range tables[name] {
			line, err := jsonl.Marshal(row)
			if err != nil {
				return nil, fmt.Errorf("write a row of %s: %w", name, err)
			}
			data = append(data, line...)
		}
		if data != nil {
			out = append(out, model.Target{Path: name, Data: data})
		}
	}
	return out, nil
}

// initRows are the rows of each table file of the form.
func initRows(f model.InitForm) map[string][]any {
	g := f.Governance
	rows := map[string][]any{
		"rulebook.jsonl": {initRulebookRow{
			Contract: contract.Current().Major, Kind: string(f.Kind), Name: f.Name, Version: f.Version, Language: f.Language,
			RuleFileDimensions: []string{"layer", "part", "concern"}, DocsURL: orNull(f.DocsURL),
			Contribution: string(g.Contribution), CheckerSecondReviewer: g.CheckerSecondReviewer, CheckerProof: orNull(string(g.CheckerProof)),
			DecisionRequired: g.DecisionRequired, TrialReleases: g.TrialReleases, ReviewDays: g.ReviewDays,
			MinEngine:    model.DocumentsEngine,
			LicenceRules: f.Licences.Rules, LicenceCheckerCode: orNull(f.Licences.CheckerCode), LicencePresets: orNull(f.Licences.Presets),
		}},
		"dimensions.jsonl": {
			initDimensionRow{"layer", "the layer of the rulebook a package draws on", "nothing"},
			initDimensionRow{"part", "a part of a layer", "nothing"},
			initDimensionRow{"concern", "what a part's rules are about", "nothing"},
			initDimensionRow{"kind", "what kind of package it is", "nothing"},
		},
		"tags.jsonl": {
			initTagRow{f.Layer.Slug, "layer", f.Layer.Name, 1},
			initTagRow{f.Part.Slug, "part", f.Part.Name, 1},
		},
		"tag_relations.jsonl": {initRelationRow{f.Part.Slug, f.Layer.Slug, "implies"}},
	}
	for _, o := range slices.Compact(slices.Sorted(slices.Values(f.Owners))) {
		rows["rulebook_owners.jsonl"] = append(rows["rulebook_owners.jsonl"], initOwnerRow{OwnerID: o})
	}
	if e := f.Extends; e != nil {
		rows["rulebook_extends.jsonl"] = []any{initExtendsRow{e.Rulebook, e.Version, orNull(e.Source), string(e.ContentHash)}}
	}
	for _, i := range f.Imports {
		takes := make([]string, 0, len(i.Parts))
		for _, p := range i.Parts {
			takes = append(takes, "part:"+p)
		}
		rows["rulebook_imports.jsonl"] = append(rows["rulebook_imports.jsonl"], initImportRow{i.Rulebook, i.Version, orNull(i.Source), string(i.ContentHash), takes})
	}
	return rows
}

// orNull is s, or null for none.
func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
