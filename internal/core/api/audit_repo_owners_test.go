package coreapi_test

import (
	"strings"
	"testing"
)

// registry is a gate/shared.json, written here as YAML, of three rows: table-goldens, a banned row
// that bans a call; later-row, one whose ban is not rendered yet; and
// imports-only, one that bans an import and no call.
const registry = `shared:
  - capability: table-goldens
    owner: internal/core/contract
    primitives:
      - call: os.ReadFile
    status: local
  - capability: later-row
    owner: internal/core/later
    primitives:
      - call: os.WriteFile
    status: later
  - capability: imports-only
    owner: internal/core/imports
    primitives:
      - import: encoding/json
    status: local
`

// ownerEx is the lint config's exclusion that lets pkg make the calls of row.
func ownerEx(pkg, row string) string {
	return "    - path: '(^|/)" + strings.ReplaceAll(pkg, ".", `\.`) + `/[^/]+\.go$'` + "\n      linters: [forbidigo]\n      text: 'arch\\.shared\\.8: " + row + " belongs to '\n"
}

const lintHead = "linters:\n  exclusions:\n    rules:\n"

// TestTheCountLeavesOutOnlyTheOwnersExclusionsOfTheRegistrysRows: the base
// holds one plain exclusion; the head adds, to that and the registry, one
// exclusion. The control is the owner exclusion of a row the registry holds,
// at the row's owner, which is no finding; each plant is red: a plain
// exclusion, the owner's form at a package that is not the owner, the form for
// a row the registry does not hold, the form for a row whose ban is not
// rendered, and the form for a row that bans no call.
// Risk: the ratchet counts the registry's own grants as debt, or a hand-written
// copy of their form passes it.
func TestTheCountLeavesOutOnlyTheOwnersExclusionsOfTheRegistrysRows(t *testing.T) {
	t.Parallel()
	plain := "    - path: third_party\n      linters: [errcheck]\n"
	base := map[string]string{adoptPin: "x", ".golangci.yml": lintHead + plain}
	run := func(added string) []string {
		head := map[string]string{adoptPin: "x", "gate/shared.json": jsonLine(registry), ".golangci.yml": lintHead + plain + added}
		var out []string
		for _, f := range debt(adoptAudit(t, base, head)) {
			out = append(out, f.Missing)
		}
		return out
	}
	if got := run(ownerEx("internal/core/contract", "table-goldens")); len(got) != 0 {
		t.Errorf("control: findings %v for the owner's exclusion", got)
	}
	for name, added := range map[string]string{
		"a non-owner exclusion":            "    - path: vendor\n      linters: [errcheck]\n",
		"an owner-form at another package": ownerEx("internal/core/other", "table-goldens"),
		"an owner-form for no row":         ownerEx("internal/core/contract", "no-such-row"),
		"an owner-form for a later row":    ownerEx("internal/core/later", "later-row"),
		"an owner-form for no call":        ownerEx("internal/core/imports", "imports-only"),
	} {
		if got := run(added); len(got) != 1 {
			t.Errorf("%s: findings %v, want the one new exclusion", name, got)
		}
	}
}
