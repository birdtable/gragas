package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheCheckClearsAFindingOfAFileByARowThatCoversIt holds the lookup the
// whole check gives the config readers.
//
// Risk: a row for one folder clears a finding outside it.
func TestTheCheckClearsAFindingOfAFileByARowThatCoversIt(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path    string
		cleared bool
	}{
		"a row of a folder":           {path: "    path: tools\n"},
		"the file's own row":          {path: "    path: Taskfile.yml\n", cleared: true},
		"a row with no path":          {cleared: true},
		"a row of the project":        {path: "    path: .\n", cleared: true},
		"a row of the project, slash": {path: "    path: ./\n", cleared: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := "exemptions:\n  - rule: go.errors.1\n" + c.path + "    expires: \"2099-01-01\"\n"
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, rowsFile: jsonLine(row)}, "go")
			got, err := checkIn(t, w, l, asked())
			if err != nil {
				t.Fatal(err)
			}
			left := len(ofKind(got, model.GateToolConfig)) == 1
			if left == c.cleared || (len(got.Exempt) == 1) != c.cleared {
				t.Errorf("left %v, exempt %q: %+v", left, got.Exempt, got.Findings)
			}
		})
	}
}

// TestTheCheckSaysARowWhosePathIsNoText: its owner sees why the finding is back.
func TestTheCheckSaysARowWhosePathIsNoText(t *testing.T) {
	t.Parallel()
	row := "exemptions:\n  - {id: a, rule: go.errors.1, path: [tools], expires: \"2099-01-01\"}\n"
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate")), map[string]string{"Taskfile.yml": taskfileWith, rowsFile: jsonLine(row)}, "go")
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	said := ofKind(got, model.GateExemption)
	if len(said) != 1 || !strings.Contains(said[0].Msg, "a: its path is not text, so the row clears nothing") || len(ofKind(got, model.GateToolConfig)) != 1 {
		t.Errorf("findings = %+v", got.Findings)
	}
}

// TestTheCheckClearsATierFindingByARowThatCoversTheTaskfile holds the lookup
// the whole check gives the tier contract.
//
// Planted: the rows looked up with no file, the folder's row clears it.
func TestTheCheckClearsATierFindingByARowThatCoversTheTaskfile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path    string
		cleared bool
	}{
		"a row of a folder":    {path: "    path: tools\n"},
		"the file's own row":   {path: "    path: Taskfile.yml\n", cleared: true},
		"a row of the project": {cleared: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			row := "exemptions:\n  - rule: gates.command.1\n" + c.path + "    expires: \"2099-01-01\"\n"
			files := map[string]string{"go.mod": "module example.org/p\n", ".gragas/systems": "linux/amd64 darwin/arm64\n",
				"Taskfile.yml": taskfileWith, rowsFile: jsonLine(row)}
			got := heldUnderTiers(t, files, "gates.command.2")
			left := slices.ContainsFunc(ofKind(got, model.GateTierContract), func(f model.GateFinding) bool { return strings.HasPrefix(f.Msg, "gates.command.1 ") })
			cleared := strings.Contains(strings.Join(got.Exempt, "\n"), "gates.command.1")
			if left == c.cleared || cleared != c.cleared {
				t.Errorf("left %v, exempt %q: %+v", left, got.Exempt, got.Findings)
			}
		})
	}
}

// TestTheCheckClearsAPluginsFindingByARowThatCoversItsConfig holds the lookup
// the whole check gives the judging of a plugin's own tool.
//
// Planted: the rows looked up with no file, the folder's row clears it.
func TestTheCheckClearsAPluginsFindingByARowThatCoversItsConfig(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		path    string
		cleared bool
	}{
		"a row of a folder":    {path: "    path: tools\n"},
		"the file's own row":   {path: "    path: a.json\n", cleared: true},
		"a row of the project": {cleared: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rows := "exemptions:\n"
			for _, id := range []string{"std.errors.1", "std.errors.2", "std.errors.3", "std.errors.4"} {
				rows += "  - rule: " + id + "\n" + c.path + "    expires: \"2099-01-01\"\n"
			}
			files := map[string]string{"a.json": "{}\n", rowsFile: jsonLine(rows)}
			got := checkedWithPlaceOver(t, "", files, func(p *porttest.StandinPlugin, _ *coreapi.ProjectAsk) {
				p.Facts.Extends = false
				// the release's preset holds the key on, the project's config off
				p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
					on := in.Config[0].Path == "standin.conf"
					return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "deny", On: on}}}, nil
				}
			})
			left := len(ofKind(got, model.GateToolConfig))
			if (left == 0) != c.cleared || (len(got.Exempt) > 0) != c.cleared {
				t.Errorf("left %d, exempt %q: %+v %+v", left, got.Exempt, got.Findings, got.NotChecked)
			}
		})
	}
}

// TestARowWithNoPathClearsNoFileOfARuleJudgedFileByFile: the operating-system
// files, the Node versions and the race read are cleared by a row that names a
// path, "." for the whole project.
//
// Planted: one lookup for every reader, so a row with no path clears them.
func TestARowWithNoPathClearsNoFileOfARuleJudgedFileByFile(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		rule, key, path string
		cleared         bool
	}{
		"os files, no path":          {rule: "go.errors.7", key: "os-files"},
		"os files, the project":      {rule: "go.errors.7", key: "os-files", path: "    path: .\n", cleared: true},
		"node, no path":              {rule: "go.errors.8", key: "node-major"},
		"node, the project":          {rule: "go.errors.8", key: "node-major", path: "    path: .\n", cleared: true},
		"race, no path":              {rule: "go.errors.9", key: "go-race"},
		"race, the project, slashed": {rule: "go.errors.9", key: "go-race", path: "    path: ./\n", cleared: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{
				"go.mod": "module example.org/p\n", "Taskfile.yml": taskfileWith, ".golangci.yml": "version: \"2\"\n",
				"x_linux.go": "package p\n\nfunc f() { go f() }\n",
				"api/.nvmrc": "22\n", "web/Dockerfile": "FROM node:20\n",
				rowsFile: jsonLine("exemptions:\n  - rule: " + c.rule + "\n" + c.path + "    expires: \"2099-01-01\"\n"),
			}
			w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "gate"), rule(c.rule, "active", "gragas", c.key)), files, "go")
			a := tracked(t, w, l, files)
			if c.key == "os-files" {
				a.Readers.Rows = append(a.Readers.Rows, coreapi.Reader{Tool: "gragas", Files: []string{".golangci.yml"}, Kind: "os-files"})
			}
			// The race read is judged only under a tier table.
			a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			left := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool { return strings.HasPrefix(f.Msg, c.rule+" ") })
			if left == c.cleared {
				t.Errorf("left %v: %+v\nexempt %q\nnot checked %+v", left, got.Findings, got.Exempt, got.NotChecked)
			}
		})
	}
}
