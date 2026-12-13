package coreapi_test

import (
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const termsFile = "format: 3\nterms:\n  - slug: wrap\n    definition: Add what was being done to an error.\n  - slug: spare\n    definition: Nothing uses it.\n    literal: spare-part\n"

const termRules = `format: 3
part: go
concern: errors
rules:
  - id: go.errors.1
    statement: Wrap an error with {wrap}.
    strength: must
    status: proposed
    origin: authored
`

func termWorld(t *testing.T) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(append(allSchemas(), "v3/terms.schema.json")...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	root := w.Seed("repo", map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": termRules, "book/terms.yaml": termsFile,
	})
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func retireWhy() model.Why {
	return model.Why{New: &model.NewDecision{Title: "Nothing uses it", Text: "No rule says it any more."}}
}
