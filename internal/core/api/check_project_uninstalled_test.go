package coreapi_test

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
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

// linkedWhere is a sandbox that links the dependency folders under dir alone.
type linkedWhere struct {
	*scriptedSandbox
	dir string
}

func (l linkedWhere) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	sc, err := l.scriptedSandbox.Prepare(ctx, p)
	if err == nil && !strings.Contains(p.Resolve.Dir, l.dir) {
		return model.Scratch{}, fmt.Errorf("refused: the folder %s to link: %w", p.Resolve.Dir, fs.ErrNotExist)
	}
	return sc, err
}

// TestAPackageNotInstalledNamesItsOwnRulesAndWhere: of two packages with a
// config each, one has its packages installed. The row of the other names the
// must rules its config is held to, and that config, since the first package's
// config was judged under the same rule.
// Planted failures: the row names a rule of the first package alone, or names
// a rule judged there with no word of where it was not.
// Risk: a rule that was judged is said to be not judged.
func TestAPackageNotInstalledNamesItsOwnRulesAndWhere(t *testing.T) {
	t.Parallel()
	files := map[string]string{"packages/a/a.json": "{}\n", "packages/b/a.json": "{}\n", "packages/a/node_modules/a/i.js": "",
		"packages/a/.gragas/manifest.json": jsonLine("format: 1\nparts: [go, ts]\n"),
		"packages/b/.gragas/manifest.json": jsonLine("format: 1\nparts: [go]\n")}
	book := releaseBook(testedIdentity("0.1.0"), "k")
	withRules(book, goRules(rule("go.errors.1", "active", "lint-a", "k"), rule("ts.style.1", "active", "lint-a", "k")))
	w, l, a := releaseWorldOn(t, book, "2.5.0", "v1.0.0", files)
	l.Folder, l.Pin.Tags = "", model.DeclaredTags([]string{"go", "ts"}, nil)
	a.OpenHistory = tracked(t, w, l, files).OpenHistory
	a.Files.Manifest = ".gragas/manifest.json"
	p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true}}}, nil
	}
	a.Plugins.Sandbox, a.Plugins.Tree = linkedWhere{&scriptedSandbox{level: model.Sandboxed}, "packages/a"}, w.Ports().Tree
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	rows := rowSaying(got, "packages not installed")
	if got.Word() != model.NotReady || len(rows) != 1 || !strings.HasSuffix(rows[0].Msg, "; install the project's packages in packages/b; not judged by the config at packages/b: go.errors.1") {
		t.Errorf("check ends %q with the rows %+v; all rows %+v", got.Word(), rows, got.NotChecked)
	}
}

// TestAToolReadByItsPluginsOwnConfigNamesTheRulesNotInstalled: a tool that no
// readers row reads is read by the config its plugin names, and its row has the
// same cause and names the same rules.
// Planted failure: the plugin's own read says the reason alone.
func TestAToolReadByItsPluginsOwnConfigNamesTheRulesNotInstalled(t *testing.T) {
	t.Parallel()
	w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
	p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.Facts.ConfigLoadsCode, p.Facts.ResolveFrom = new(true), new("node_modules")
	p.Facts.Config = &plugin.ToolConfig{Files: []string{"a.json"}, Beside: []string{}}
	l.Folder, a.Readers.Rows = "", nil
	a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "a.json": "{}\n"}).OpenHistory
	a.Plugins.Sandbox, a.Plugins.Tree = unlinked{&scriptedSandbox{level: model.Sandboxed}}, w.Ports().Tree
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	rows := rowSaying(got, "packages not installed")
	if got.Word() != model.NotReady || len(rows) != 1 || rows[0].Cause != model.CauseBuild || !strings.HasSuffix(rows[0].Msg, "; install the project's packages; not judged: go.errors.1") {
		t.Errorf("check ends %q with the rows %+v; all rows %+v", got.Word(), rows, got.NotChecked)
	}
}

// TestALineNotComparedForPackagesNotInstalledNamesTheRules: a tool whose own
// config is compared with the release's file by what each prints, in a project
// with none of the packages it loads. The row of the comparison has the cause
// whose next step is to install them and names the tool's must rules, but no
// should rule. The audit's row, which says the same, stands beside it only
// where the plugin says what the audit is to read.
// Planted failure: the row says the reason alone.
// Risk: a CI job that runs check before its install step reads that lines went
// unjudged, and neither which rules nor what to do.
func TestALineNotComparedForPackagesNotInstalledNamesTheRules(t *testing.T) {
	t.Parallel()
	const named = "; install the project's packages; not judged: go.errors.9"
	for _, c := range []struct {
		name, ends     string
		should, unread bool
		beside         bool
	}{
		{name: "the audit reads the tool too", ends: named, beside: true},
		{name: "the audit has no config to read", unread: true, ends: named},
		{name: "a should rule", should: true, unread: true, ends: "; install the project's packages"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, _, _ := folderProject{files: map[string]string{"standin.yml": "a off\n"}, should: c.should, unread: c.unread,
				lacking: unlinked{&scriptedSandbox{level: model.Sandboxed}}}.check(t)
			rows := rowsWith(got, "were not held to release")
			if got.Word() != model.NotReady || len(rows) != 1 || rows[0].Cause != model.CauseBuild || !strings.HasSuffix(rows[0].Msg, c.ends) {
				t.Errorf("check ends %q with the rows %+v; all rows %+v", got.Word(), rows, got.NotChecked)
			}
			beside := slices.ContainsFunc(rowsWith(got, named), func(n model.NotChecked) bool { return strings.Contains(n.Msg, "rules were not checked") })
			if beside != c.beside {
				t.Errorf("the audit's row names the rules: %v, want %v; all rows %+v", beside, c.beside, got.NotChecked)
			}
		})
	}
}

// notLinkedIn is a sandbox that links every dependency folder but those under
// dir.
type notLinkedIn struct {
	*scriptedSandbox
	dir string
}

func (n notLinkedIn) Prepare(ctx context.Context, p model.Prepare) (model.Scratch, error) {
	sc, err := n.scriptedSandbox.Prepare(ctx, p)
	if err == nil && strings.Contains(p.Resolve.Dir, n.dir) {
		return model.Scratch{}, fmt.Errorf("refused: the folder %s to link: %w", p.Resolve.Dir, fs.ErrNotExist)
	}
	return sc, err
}

// TestTheRowOfOneFolderNotComparedNamesThatFoldersRules: of two packages with a
// config each, and each with a must rule the other lacks, one has no packages
// installed. The row of its comparison names the must rules its config is held
// to, and that config, as the audit's does.
// Planted failure: the row names every must rule of the tool.
// Risk: a rule that was judged in the one package it holds in is said to be not
// judged.
func TestTheRowOfOneFolderNotComparedNamesThatFoldersRules(t *testing.T) {
	t.Parallel()
	for lacking, ends := range map[string]string{
		"packages/a": "; install the project's packages in packages/a; not judged by the config at packages/a: ts.style.1",
		"packages/b": "; install the project's packages in packages/b; not judged by the config at packages/b: go.errors.9",
	} {
		t.Run(lacking, func(t *testing.T) {
			t.Parallel()
			got, asked, _ := folderProject{files: map[string]string{"packages/a/standin.yml": "a on\n", "packages/b/standin.yml": "a on\n"},
				packages: []string{"packages/a", "packages/b"}, second: "packages/a",
				lacking: notLinkedIn{&scriptedSandbox{level: model.Sandboxed}, lacking}}.check(t)
			rows := rowsWith(got, "were not held to release")
			if got.Word() != model.NotReady || len(asked) != 1 || len(rows) != 1 || rows[0].Cause != model.CauseBuild || !strings.HasSuffix(rows[0].Msg, ends) {
				t.Errorf("check ends %q after %d comparisons with the rows %+v; all rows %+v", got.Word(), len(asked), rows, got.NotChecked)
			}
		})
	}
}
