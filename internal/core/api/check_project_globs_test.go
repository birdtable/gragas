package coreapi_test

import (
	"slices"
	"testing"
)

// Planted failure: a package's own config is asked to hold a rule whose globs
// leave it no file, or an exemption's globs take every file of it.
func TestCheckProjectAsksNoConfigForARuleThatReachesNoFileOfIt(t *testing.T) {
	t.Parallel()
	const without, with = "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n", "version: '3'\ntasks:\n  gate: {cmds: [echo]}\n"
	for name, scope := range map[string]string{
		"a scope by paths":     "    scope:\n      paths: [\"services/**\"]\n",
		"an exemption by path": "    exemptions:\n      - paths: [\"web/**\", \"Taskfile.yml\", \".gragas/**\"]\n        reason: Not held there.\n",
	} {
		w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")+scope), map[string]string{
			"Taskfile.yml":                       without,
			"web/.gragas/manifest.json":          jsonLine("format: 1\nparts: [go]\n"),
			"web/Taskfile.yml":                   without,
			"services/api/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
			"services/api/Taskfile.yml":          with,
		})
		got, err := checkIn(t, w, l, packages())
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if fixes := fixesOf(got); !slices.Equal(fixes, []string(nil)) {
			t.Errorf("%s: fixes = %q, want none", name, fixes)
		}
	}
}
