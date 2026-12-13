package main

import (
	"io/fs"

	"github.com/birdtable/gragas/internal/dev/gate"
)

// holdPathMatchers holds the path matchers of the pinned rulebook's rules to
// the one meaning of a glob (gate.PathMatchers). A book that is not read, or
// whose rule files are not, is already a finding of holdExemptions, so this
// adds none for it.
func holdPathMatchers(book fs.FS, bookErr error) []string {
	if bookErr != nil || book == nil {
		return nil
	}
	rules, err := gate.ReadRules(book)
	if err != nil {
		return nil
	}
	return gate.PathMatchers(rules)
}
