package coreapi

import (
	"slices"
	"testing"

	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// TestApprovalSaysAConfigTakenFromTheRepositorysRoot: the screen, --json and an
// upgrade take these lines. Risk: a person approves a look outside the
// project's folder that nothing showed them.
func TestApprovalSaysAConfigTakenFromTheRepositorysRoot(t *testing.T) {
	t.Parallel()
	const line = "in a project in a folder of its repository, those names are looked for at the repository's root too, and no file there is read"
	yes := true
	for says, c := range map[bool]*modelplugin.ToolConfig{
		true:  {Files: []string{"standin.yml"}, AtRepository: &yes},
		false: {Files: []string{"standin.yml"}},
	} {
		got := configReads(c, func(s string) string { return s })
		if slices.Contains(got, line) != says {
			t.Errorf("at_repository %t: the config reads say %q", says, got)
		}
	}
}
