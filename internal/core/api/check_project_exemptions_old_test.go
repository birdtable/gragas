package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestExemptionsInYAMLExcuseNothingAndAreAFinding: gate/exemptions.yaml is not
// read. Alone it is one finding that names it and says what to write where, and
// the finding its live row names stands; beside gate/exemptions.json it is that
// finding still, and the rows of the JSON file alone are read.
//
// Risk: a project keeps its rows in a file nobody reads, and check is silent
// about why its rules fail, or takes the rows of a file it does not judge.
// Planted: no look at the old name loses the finding, and the old file read
// where there is no JSON one excuses go.errors.1.
func TestExemptionsInYAMLExcuseNothingAndAreAFinding(t *testing.T) {
	t.Parallel()
	const old = "gate/exemptions.yaml"
	expired := strings.Replace(exemptYAML, "2027-03-31", "2026-01-01", 1)
	for name, c := range map[string]struct {
		files                    map[string]string
		unread, exempt, exempted int
	}{
		"alone":                          {files: map[string]string{old: exemptYAML}, unread: 1},
		"alone, with an expired row":     {files: map[string]string{old: expired}, unread: 1},
		"alone, written as JSON":         {files: map[string]string{old: jsonLine(exemptYAML)}, unread: 1},
		"alone, and not YAML":            {files: map[string]string{old: "exemptions: [\n"}, unread: 1},
		"beside a JSON file with it":     {files: map[string]string{old: expired, "gate/exemptions.json": jsonLine(exemptYAML)}, unread: 1, exempt: 1},
		"beside a JSON file with no row": {files: map[string]string{old: exemptYAML, "gate/exemptions.json": jsonLine("exemptions: []\n")}, unread: 1},
		"beside an expired JSON row":     {files: map[string]string{old: exemptYAML, "gate/exemptions.json": jsonLine(expired)}, unread: 1, exempted: 1},
		"a JSON file alone":              {files: map[string]string{"gate/exemptions.json": jsonLine(exemptYAML)}, exempt: 1},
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
			if len(unread) != c.unread || len(got.Exempt) != c.exempt || len(ofKind(got, model.GateToolConfig)) != 1-c.exempt || len(ofKind(got, model.GateExemption)) != c.exempted {
				t.Fatalf("findings %+v, exempt %q; want %d of the old file, %d row that excuses the rule and %d judged expired", got.Findings, got.Exempt, c.unread, c.exempt, c.exempted)
			}
			for _, f := range unread {
				if f.File != old || f.Msg != old+" is not read, so its rows excuse nothing" ||
					!strings.Contains(f.Fix, "gate/exemptions.json") || !strings.Contains(f.Fix, "delete "+old) {
					t.Errorf("finding %+v; want it at %s with what to write and what to delete", f, old)
				}
			}
		})
	}
}
