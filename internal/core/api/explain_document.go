package coreapi

import (
	"github.com/birdtable/gragas/internal/model"
)

// ExplainDoc is an explanation as the document under --json.
type ExplainDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.Explained
}

// ExplainDocument is e as the document.
func ExplainDocument(e model.Explained) ExplainDoc {
	if e.Rules == nil {
		e.Rules = []model.ExplainedRule{}
	}
	return ExplainDoc{Schema: ExplainSchema, Contract: model.ContractVersion, Command: "explain", Word: string(model.Done), Explained: e}
}

// ResolveDoc is a resolved chain as the document under --json.
type ResolveDoc struct {
	Schema   int                   `json:"schema"`
	Contract string                `json:"contract"`
	Command  string                `json:"command"`
	Word     string                `json:"word"`
	Dir      string                `json:"dir"`
	Layers   []string              `json:"layers"`
	Entries  []model.ResolvedEntry `json:"entries"`
}

// ResolveDocument is r as the document.
func ResolveDocument(r model.ResolveReport) ResolveDoc {
	d := ResolveDoc{Schema: ResolveSchema, Contract: model.ContractVersion, Command: "resolve", Word: string(model.Done), Dir: r.Dir,
		Layers: append([]string{}, r.Resolved.Layers...), Entries: append([]model.ResolvedEntry{}, r.Resolved.Entries...)}
	return d
}
