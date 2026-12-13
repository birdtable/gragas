package coreapi_test

import (
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const decisionRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error.
    strength: may
    status: proposed
    origin: authored
    reasoning:
      decision: wrap
  - id: go.errors.2
    statement: Log an error once.
    strength: may
    status: proposed
    origin: authored
`

const decisionLayout = `format: 3
part: go
concern: layout
rules:
  - id: go.layout.1
    statement: Keep a package small.
    strength: may
    status: proposed
    origin: authored
    reasoning:
      decision: wrap
`

const decisionList = `format: 3
decisions:
  - slug: wrap
    title: Wrap
    text: Wrap errors.
    rejected:
      - bare
    who: Ada
    date: "2026-01-01"
`

func decisionWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure, "book/sources.yaml": promoteSources,
		"book/language/go/rules/errors.yaml": decisionRules, "book/language/go/rules/layout.yaml": decisionLayout,
		"book/decisions.yaml": decisionList,
	})
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func supersedeReq() model.SupersedeDecision {
	return model.SupersedeDecision{Old: "wrap", Slug: "wrap-with-context", Title: "Wrap with context",
		Text: "Wrap an error with what was being done.", Rejected: []string{"the bare cause: it loses where it failed"}}
}
