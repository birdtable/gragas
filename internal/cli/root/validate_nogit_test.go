package root

import (
	"testing"

	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const noGitIdentity = `format: 3
name: example
version: 1.0.0
kind: base
licences:
  rules: CC-BY-4.0
language: en
owners: [team-a]
governance:
  contribution: open
  decision_required: false
  trial_releases: 1
  review_days: 30
committed_generated: [ids.lock]
`

// TestValidateOnABookThatListsCommittedGeneratedReadsNoGit: a book whose
// committed_generated leaves out rules.json is weighed against the tracked
// files at load, and a run with no git has a History that answers so; the
// load holds rules.json as committed and does not reach a nil port. Risk:
// validate, fix, history and the rest panic on such a book.
func TestValidateOnABookThatListsCommittedGeneratedReadsNoGit(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedStore(porttest.StoreSeed{})
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
	w.Seed(".", map[string]string{
		"rulebook.yaml":                 noGitIdentity,
		"structure.yaml":                "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
		"language/go/rules/errors.yaml": "format: 3\npart: go\nconcern: errors\nrules:\n  - id: go.errors.1\n    statement: Wrap an error.\n    strength: must\n    status: proposed\n    origin: authored\n",
	})
	ports := w.Ports()
	ports.History = NoHistory{}
	k := kitSession{&session{p: Process{World: ports, Remote: NoGitRemote, Medium: NoGitMedium}}}
	if _, err := k.Validate(t.Context()); err != nil {
		t.Fatalf("validate: %v", err)
	}
}
