package coreapi_test

import (
	"maps"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// pairWorld is ruleWorld's book with more files seeded beside it, such as the
// examples a pair is made from.
func pairWorld(t *testing.T, more map[string]string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas(allSchemas()...)
	w.Instant(time.Date(2026, 11, 8, 10, 0, 0, 0, time.UTC))
	files := map[string]string{
		"book/rulebook.yaml": bookIdentity, "book/structure.yaml": ruleStructure,
		"book/language/go/rules/errors.yaml": bookRules, "book/language/go/guide.md": ruleGuide,
	}
	maps.Copy(files, more)
	root := w.Seed("repo", files)
	w.SeedRepo(root, porttest.Repo{Who: &model.Identity{Name: "Ada", Email: "ada@example.org"}})
	return w, root
}

func pairReq() model.AddPair {
	return model.AddPair{ID: "go.errors.1", Target: "config", Good: "ex/good.json", Bad: "ex/bad.json"}
}

// examples are the files a pair is made from, at the root.
func examples() map[string]string {
	return map[string]string{"ex/good.json": "{\"wrap\": true}\n", "ex/bad.json": "{\"wrap\": false}\n", "ex/bad.yaml": "wrap: false\n"}
}
