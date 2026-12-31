package coreapi

import "github.com/birdtable/gragas/internal/model"

// VerifyDoc is the document verify --json answers with.
type VerifyDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.Verify
}

// VerifyDocument is v as the document.
func VerifyDocument(v model.Verify) VerifyDoc {
	return VerifyDoc{Schema: VerifySchema, Contract: model.ContractVersion, Command: "verify", Word: string(v.Word()), Verify: v}
}
