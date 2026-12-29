package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestASharedRegistryInYAMLGivesNoOwnerAndIsAFinding: gate/shared.yaml is not
// read. check names it once and says what to write where, beside
// gate/shared.json too, and audit counts the owner's exclusion of its row as
// any other. Risk: a project's registry is passed over and nobody says why
// its owners' exclusions are debt. Planted: no look at the old name loses the
// finding.
func TestASharedRegistryInYAMLGivesNoOwnerAndIsAFinding(t *testing.T) {
	t.Parallel()
	const old = "gate/shared.yaml"
	plain := "    - path: third_party\n      linters: [errcheck]\n"
	for name, c := range map[string]struct {
		files        map[string]string
		unread, debt int
	}{
		"alone":                  {files: map[string]string{old: registry}, unread: 1, debt: 1},
		"alone, written as JSON": {files: map[string]string{old: jsonLine(registry)}, unread: 1, debt: 1},
		"alone, and not YAML":    {files: map[string]string{old: "shared: [\n"}, unread: 1, debt: 1},
		"beside the JSON file":   {files: map[string]string{old: registry, "gate/shared.json": jsonLine(registry)}, unread: 1},
		"the JSON file alone":    {files: map[string]string{"gate/shared.json": jsonLine(registry)}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"Taskfile.yml": taskfileWith}
			maps.Copy(files, c.files)
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), files, "go")
			got, err := checkIn(t, w, l, asked())
			if err != nil {
				t.Fatal(err)
			}
			unread := ofKind(got, model.GateUnreadRecord)
			if len(unread) != c.unread {
				t.Fatalf("findings %+v; want %d of the old file", got.Findings, c.unread)
			}
			for _, f := range unread {
				if f.File != old || !strings.HasPrefix(f.Msg, old+" is not read, ") ||
					!strings.Contains(f.Fix, "gate/shared.json") || !strings.Contains(f.Fix, "delete "+old) {
					t.Errorf("finding %+v; want it at %s with what to write and what to delete", f, old)
				}
			}
			head := map[string]string{adoptPin: "x", ".golangci.yml": lintHead + plain + ownerEx("internal/core/contract", "table-goldens")}
			maps.Copy(head, c.files)
			base := map[string]string{adoptPin: "x", ".golangci.yml": lintHead + plain}
			if found := debt(adoptAudit(t, base, head)); len(found) != c.debt {
				t.Errorf("audit counts %+v, want %d new exclusion", found, c.debt)
			}
		})
	}
}
