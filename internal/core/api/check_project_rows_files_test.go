package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// rowsNaming is an exemptions file with one row of rule to each path.
func rowsNaming(rule string, paths ...string) string {
	out := "exemptions:\n"
	for i, p := range paths {
		out += "  - {id: r" + string(rune('a'+i)) + ", rule: " + rule + ", path: " + p + `, expires: "2099-01-01"}` + "\n"
	}
	return jsonLine(out)
}

// TestTheCheckClearsARuleFilesEntryByRowsThatCoverIt: an entry kept in a rule
// file is cleared, finding and word alike, by rows that cover every file that
// holds it.
//
// Planted: the word looked up by the config's file, the finding by the last
// file alone.
func TestTheCheckClearsARuleFilesEntryByRowsThatCoverIt(t *testing.T) {
	t.Parallel()
	off := strings.Replace(asSet, "warning", "off", 1)
	one := map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": off}
	two := map[string]string{"sgconfig.yml": sgconfig, "rules/a.yml": asSet, "rules/b.yml": asSet}
	for name, c := range map[string]struct {
		files   map[string]string
		paths   []string
		cleared bool
	}{
		"the config's row":          {one, []string{"sgconfig.yml"}, false},
		"the rule file's row":       {one, []string{"rules/a.yml"}, true},
		"one of two files":          {two, []string{"rules/b.yml"}, false},
		"both of two files":         {two, []string{"rules/a.yml", "rules/b.yml"}, true},
		"the folder of both of two": {two, []string{"rules"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{rowsFile: rowsNaming("go.errors.1", c.paths...)}
			maps.Copy(files, c.files)
			got := astGrepCheckOf(t, goRules(evalRule()), files)
			findings, _ := astGrepSays(got)
			if (len(findings) == 0) != c.cleared {
				t.Errorf("findings = %q", findings)
			}
			if got.Holds == nil {
				t.Fatalf("no record: %+v", got.NotChecked)
			}
			waived := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool {
				return o.Rule == "go.errors.1" && strings.HasPrefix(o.Why, "waived until ")
			})
			if waived != c.cleared {
				t.Errorf("open = %+v", got.Holds.Open)
			}
		})
	}
}

// TestTheCheckClearsAPackagesFindingByARowThatCoversItsFile: a row names a file
// from the repository's root, whatever folder the config is judged in.
//
// Planted: the rows looked up with the name below the package's folder.
func TestTheCheckClearsAPackagesFindingByARowThatCoversItsFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path    string
		cleared bool
	}{
		"the root file's name":    {"Taskfile.yml", false},
		"the package file's path": {"pkg-a/Taskfile.yml", true},
		"the package's folder":    {"pkg-a", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l := kindsProject(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{
				"Taskfile.yml":                "version: '3'\ntasks:\n  gate: {cmds: [echo]}\n",
				"pkg-a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n"),
				"pkg-a/Taskfile.yml":          "version: '3'\ntasks:\n  lint: {cmds: [echo]}\n",
				rowsFile:                      rowsNaming("go.errors.1", c.path),
			})
			got, err := checkIn(t, w, l, packages())
			if err != nil {
				t.Fatal(err)
			}
			if left := len(ofKind(got, model.GateToolConfig)) == 1; left == c.cleared || (len(got.Exempt) == 1) != c.cleared {
				t.Errorf("left %v, exempt %q: %+v", left, got.Exempt, got.Findings)
			}
		})
	}
}
