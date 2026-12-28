package coreapi_test

import "strings"

// followGates adds the gates part to the book of projectOf, so that a pin that
// follows it loads: a finding of a rule of gates is listed for such a pin alone.
func followGates(w projWorld, goFile string) {
	structure := strings.Replace(projStructure, "kinds: []\n", `  - slug: org
    name: Organisation
    parts:
      - slug: gates
        name: Gates
        concerns:
          - slug: hooks
            name: Hooks
kinds: []
`, 1)
	w.Seed("book", map[string]string{
		"rulebook.yaml": bookIdentity, "structure.yaml": structure, "sources.yaml": projSources,
		"language/go/rules/errors.yaml": goFile,
		"language/ts/rules/style.yaml":  "format: 3\npart: ts\nconcern: style\nrules: []\n",
		"org/gates/rules/hooks.yaml":    "format: 3\npart: gates\nconcern: hooks\nrules: []\n",
	})
}
