package coreapi

import (
	"errors"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

func tabled() plugin.Tool {
	line, from := "runner node_modules/{build}/checks/start.x --table {table}", "node_modules"
	return plugin.Tool{
		Tool: "lint", ResolveFrom: &from,
		Locate: &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}},
		Wiring: &plugin.Wiring{RunLine: &line},
	}
}

func publishedAs(name string) func(plugin.LocateNpm) (string, error) {
	return func(l plugin.LocateNpm) (string, error) {
		return plugins.PackageNameIn([]byte(`{"name":"`+name+`","version":"1.0.0"}`), l)
	}
}

// TestARunLineIsFilledWithThePackageAndTheTable: {build} is the release's
// package and {table} the digest its list gives checkers.jsonl. Planted
// failure: a word left as written, or the digest of another file.
func TestARunLineIsFilledWithThePackageAndTheTable(t *testing.T) {
	t.Parallel()
	held := &release.Fetched{List: release.List{Files: []release.Entry{{Path: "book.json", Digest: "11"}, {Path: checkersTable, Digest: "22"}}}}
	from := releaseAt{held: held}.words()
	from.Package = publishedAs("@example/rules")
	line, why, err := filledRunLine("lint", tabled(), from)
	want := "runner node_modules/@example/rules/checks/start.x --table sha256:22"
	if line != want || why != "" || err != nil {
		t.Errorf("%q, %q, %v; want %q", line, why, err, want)
	}
}

// TestNoRunLineWithoutTheReleasesTable: a line that cannot be filled is no
// line, and says why. Planted failure: a filler word in its place.
func TestNoRunLineWithoutTheReleasesTable(t *testing.T) {
	t.Parallel()
	unlisted := releaseAt{held: &release.Fetched{}}.words()
	unlisted.Package = publishedAs("rules")
	for name, from := range map[string]runWords{
		"a list with no table": unlisted,
		"no verified copy":     {Package: publishedAs("rules")},
		"no release":           {Table: "sha256:22"},
		"no name":              {Table: "sha256:22", Package: publishedAs("")},
	} {
		line, why, err := filledRunLine("lint", tabled(), from)
		if line != "" || !strings.HasPrefix(why, "no run line: ") || err != nil {
			t.Errorf("%s: %q, %q, %v", name, line, why, err)
		}
	}
}

// TestAFilledWordHoldsNoShell: a package name a shell would read as more than a
// folder makes no line. Planted failure: the name filled unread.
func TestAFilledWordHoldsNoShell(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"a b", "a;b", "$(b)", "..", "a/../b", "a|b", "a&b"} {
		line, why, err := filledRunLine("lint", tabled(), runWords{Table: "sha256:22", Package: publishedAs(name)})
		if line != "" || why == "" || err != nil {
			t.Errorf("%q: %q, %q, %v", name, line, why, err)
		}
	}
}

// TestCheckLooksForTheFilledRunLine: the step check looks for is the line with
// the release's words, and with no table it says why it did not look. Planted
// failure: the line looked for as written.
func TestCheckLooksForTheFilledRunLine(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	const step = "runner node_modules/@example/rules/checks/start.x --table sha256:22"
	repo := fstest.MapFS{flow: &fstest.MapFile{Data: []byte("on: [push]\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - run: " + step + "\n")}}
	check := func(from runWords) model.ProjectCheck {
		c := ciTools{
			book:      model.Book{Rules: []model.Rule{{ID: "a.b.1", Strength: model.Must, Status: model.Active}}},
			inPlay:    []audit.Binding{{Rule: "a.b.1", Tool: "lint"}},
			manifests: map[string]plugin.Tool{"lint": tabled()},
			waived:    func(string) (string, bool) { return "", false },
			today:     "2026-12-24",
			words:     from,
		}
		in := wiredProject{l: project.Loaded{}, repo: repo, ask: ProjectAsk{
			Readers:     Readers{Words: ShippedWords()},
			Tiers:       TierTable{table: audit.Tiers{Wired: map[string][]string{string(model.WiringCI): {flow}}}},
			OpenHistory: func() (port.History, error) { return filesListed{files: repo}, nil },
		}}
		return c.check(t.Context(), in, func(s string) string { return s }, model.ProjectCheck{})
	}
	if got := check(runWords{Table: "sha256:22", Package: publishedAs("@example/rules")}); len(got.Wiring) != 1 || !got.Wiring[0].Present || len(got.Findings) != 0 {
		t.Errorf("the filled step: %+v", got)
	}
	if got := check(runWords{Package: publishedAs("@example/rules")}); len(got.NotChecked) != 1 || !strings.Contains(got.NotChecked[0].Msg, "no run line: ") {
		t.Errorf("no table: %+v", got)
	}
}

// TestATabledLineIsHeldToThePluginsSetting: a line with {table} that leaves out
// the plugin's setting is no command for CI. Planted failure: the line taken
// without the words.
func TestATabledLineIsHeldToThePluginsSetting(t *testing.T) {
	t.Parallel()
	m := tabled()
	m.Setting = &plugin.Setting{Argv: &plugin.SettingArgv{File: "c.json", Argv: []string{"--config", "{file}"}}}
	from := runWords{Table: "sha256:22", Package: publishedAs("@example/rules")}
	if got, why := commandInCI("lint", m, from, strings.Clone); got != "" || why == "" {
		t.Errorf("without the words: %q, %q; want no command and why", got, why)
	}
	line := *m.Wiring.RunLine + " --config .gragas/presets/lint/c.json"
	m.Wiring = &plugin.Wiring{RunLine: &line}
	want := "runner node_modules/@example/rules/checks/start.x --table sha256:22 --config .gragas/presets/lint/c.json"
	if got, why := commandInCI("lint", m, from, strings.Clone); got != want || why != "" {
		t.Errorf("with the words: %q, %q; want %q", got, why, want)
	}
}

// TestANameIsHiddenBeforeItIsEscaped: the reason a line cannot be filled is
// masked before it is escaped. The list finds a name as written and escaped
// once, and no further. Planted failure: the escape made first.
func TestANameIsHiddenBeforeItIsEscaped(t *testing.T) {
	t.Parallel()
	mask := strings.NewReplacer(`team\\hidden`, "***", `team\hidden`, "***").Replace
	unfillable := tabled()
	line := *unfillable.Wiring.RunLine + ` team\hidden {other}`
	unfillable.Wiring = &plugin.Wiring{RunLine: &line}
	for name, c := range map[string]struct {
		m    plugin.Tool
		read func(plugin.LocateNpm) (string, error)
	}{
		"the package's error": {tabled(), func(plugin.LocateNpm) (string, error) { return "", errors.New(`team\hidden: not read`) }},
		"the line's error":    {unfillable, publishedAs("rules")},
	} {
		got, why := commandInCI("lint", c.m, runWords{Table: "sha256:22", Package: c.read}, mask)
		if got != "" || !strings.Contains(why, "***") || strings.Contains(why, "hidden") {
			t.Errorf("%s: %q, %q; want no command, and why with the name hidden", name, got, why)
		}
	}
}
