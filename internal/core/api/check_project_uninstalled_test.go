package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestCheckNamesTheMustRulesOfAToolWhosePackagesAreNotInstalled: a tool's
// config is read by its plugin, and the packages it loads are in no folder of
// the project. The row has the cause whose next step is to install them, and
// names each must rule of the tool, but no should rule and none that a row of
// the exemptions file clears.
// Risk: a CI job that runs check before its install step is told to look at its
// tools, and not which rules went unjudged.
func TestCheckNamesTheMustRulesOfAToolWhosePackagesAreNotInstalled(t *testing.T) {
	t.Parallel()
	const waiver = `{"exemptions": [{"rule": "go.errors.1", "reason": "moving", "exit": "installed", "owner": "a", "expires": "2027-01-01"}]}` + "\n"
	for _, c := range []struct {
		name, waived, ends string
		held               bool
		cause              model.GateCause
	}{
		{name: "not installed", ends: "; install the project's packages; not judged: go.errors.1", cause: model.CauseBuild},
		{name: "its rule is cleared", waived: waiver, ends: "; install the project's packages", cause: model.CauseBuild},
		{name: "installed, and the link fails", held: true, ends: "file does not exist", cause: model.CauseTool},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.json": "{}\n"}
			if c.held {
				files["node_modules/a/i.js"] = ""
			}
			if c.waived != "" {
				files["gate/exemptions.json"] = c.waived
			}
			book := releaseBook(testedIdentity("0.1.0"), "k")
			should := changed(rule("go.errors.2", "active", "lint-a", "k"), func(r *model.Rule) { r.Strength = model.Should })
			withRules(book, goRules(rule("go.errors.1", "active", "lint-a", "k"), should))
			w, l, a := releaseWorldOn(t, book, "2.5.0", "v1.0.0", files)
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
			a.Plugins.Sandbox, a.Plugins.Tree = unlinked{&scriptedSandbox{level: model.Sandboxed}}, w.Ports().Tree
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			row, _ := rowOf(got, "lint-a")
			if got.Word() != model.NotReady || row.Cause != c.cause || !strings.HasSuffix(row.Msg, c.ends) {
				t.Errorf("check ends %q with the row %+v; all rows %+v", got.Word(), row, got.NotChecked)
			}
		})
	}
}
