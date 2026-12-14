package audit_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
)

// ownerRow is the exclusion row the count reads of the rendered owner
// exclusion of the row table-goldens, owned by internal/core/contract.
const ownerRow = `{'path': '(^|/)internal/core/contract/[^/]+\\.go$', 'linters': ['forbidigo'], 'text': 'arch\\.shared\\.8: table-goldens belongs to '}`

// TestOnlyTheExactOwnerExclusionOfARowIsLeftOutOfTheCount: the control is the
// row's own owner exclusion, which is left out; each plant is one that is
// not, and stays counted: a plain exclusion, the owner's form at another
// package, the form for a row the registry does not hold, another linter,
// and another message.
// Risk: a hand-written exclusion in the owner's form is free debt.
func TestOnlyTheExactOwnerExclusionOfARowIsLeftOutOfTheCount(t *testing.T) {
	t.Parallel()
	owners := []audit.SharedOwner{{Row: "table-goldens", Package: "internal/core/contract"}}
	row := func(text string) []audit.Counted {
		return []audit.Counted{{Kind: audit.KindExclusion, File: ".golangci.yml", Line: 3, Text: text}}
	}
	if got := audit.WithoutOwners(row(ownerRow), owners); len(got) != 0 {
		t.Errorf("control: the owner exclusion is counted: %v", got)
	}
	for name, text := range map[string]string{
		"a non-owner exclusion":                  `{'path': 'third_party', 'linters': ['errcheck']}`,
		"the owner's form at another package":    `{'path': '(^|/)internal/core/other/[^/]+\\.go$', 'linters': ['forbidigo'], 'text': 'arch\\.shared\\.8: table-goldens belongs to '}`,
		"the form for a row that does not exist": `{'path': '(^|/)internal/core/contract/[^/]+\\.go$', 'linters': ['forbidigo'], 'text': 'arch\\.shared\\.8: no-such-row belongs to '}`,
		"the form for another linter":            `{'path': '(^|/)internal/core/contract/[^/]+\\.go$', 'linters': ['errcheck'], 'text': 'arch\\.shared\\.8: table-goldens belongs to '}`,
		"the form with a wider message":          `{'path': '(^|/)internal/core/contract/[^/]+\\.go$', 'linters': ['forbidigo'], 'text': 'arch\\.shared\\.8: '}`,
	} {
		if got := audit.WithoutOwners(row(text), owners); len(got) != 1 {
			t.Errorf("%s: left out of the count: %v", name, got)
		}
	}
	other := []audit.Counted{{Kind: audit.KindSkip, File: "a_test.go", Line: 1, Text: ownerRow}}
	if got := audit.WithoutOwners(other, owners); len(got) != 1 {
		t.Errorf("a row of another kind with the owner's text is left out: %v", got)
	}
	if got := audit.WithoutOwners(row(ownerRow), nil); len(got) != 1 {
		t.Errorf("with no owner given the exclusion is left out: %v", got)
	}
}
