package coreapi

// The documents of explain and tools in a project under --json.

import "github.com/birdtable/gragas/internal/model"

// ProjectExplainDoc is a project's explain as the document under --json.
type ProjectExplainDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.ProjectExplained
}

// ProjectExplainDocument is e as the document.
func ProjectExplainDocument(e model.ProjectExplained) ProjectExplainDoc {
	if e.Observations == nil {
		e.Observations = []model.ObservedEntry{}
	}
	if e.Rules == nil {
		e.Rules = []model.PathRule{}
	}
	return ProjectExplainDoc{Schema: ExplainProjectSchema, Contract: model.ContractVersion, Command: "explain", Word: string(model.Done), ProjectExplained: e}
}

// ProjectToolsDoc is a project's tools as the document under --json.
type ProjectToolsDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.ProjectTools
}

// ProjectToolsDocument is t as the document.
func ProjectToolsDocument(t model.ProjectTools) ProjectToolsDoc {
	if t.Tools == nil {
		t.Tools = []model.ProjectTool{}
	}
	return ProjectToolsDoc{Schema: ToolsProjectSchema, Contract: model.ContractVersion, Command: "tools", Word: string(model.Done), ProjectTools: t}
}
