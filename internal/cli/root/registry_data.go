package root

import "github.com/birdtable/gragas/internal/cli/kit"

// commands is the registry of gragas: its commands, each family once, in the
// order of their rows. The rows are those the command packages declare, held
// to the rules of NewRegistry, so a row that breaks one fails the tests.
//
// Summaries and examples are printed text, so they follow the docs rules:
// British English, no semicolon, no code identifier.
func commands() kit.Registry {
	var packages []kit.Command
	for _, b := range built() {
		packages = append(packages, b.Row)
	}
	return kit.Assemble(nil, packages)
}
