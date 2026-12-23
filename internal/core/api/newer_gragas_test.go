package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// asksFor is a release of table files whose rulebook row holds row beside its
// name and version, and more files.
func asksFor(version, row string, more map[string]string) map[string]string {
	files := map[string]string{release.RulebookTable: `{` + row + `,"name":"fixture-parent","version":"` + version + `"}` + "\n"}
	maps.Copy(files, more)
	return files
}

// builtAs is what a run ends on, said whole, and its word.
func builtAs(out coreapi.Outcome) (model.Word, string) {
	if out.Refusal == nil {
		return out.Word, ""
	}
	return out.Word, out.Refusal.Observed() + "\n" + out.Refusal.Hint()
}

// asksInit is init over release 0.9.0 of files by the build engine: what it
// ends on, the plan it made and what it left in the project.
func asksInit(t *testing.T, files map[string]string, store porttest.StoreSeed, engine string, apply bool) (word model.Word, said string, pl model.Plan, left int) {
	t.Helper()
	w, root, f := projectInitWorldOf(t, files, "")
	w.SeedStore(store)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	l := coreapi.Lines{Command: "gragas init --kind project", Applies: "gragas init --kind project --apply", Who: "gragas init"}
	c, err := coreapi.InitProject(w.Ports(), root, f, l, "run-1", engine)
	if err != nil {
		t.Fatalf("InitProject: %v", err)
	}
	var out coreapi.Outcome
	if apply {
		out = c.Apply(t.Context(), "")
	} else {
		out, _ = c.Preview(t.Context())
	}
	runs, err := w.Ports().FileJournal.Runs(root)
	if err != nil {
		t.Fatal(err)
	}
	word, said = builtAs(out)
	return word, said, out.Plan, len(heldFiles(t, w, root)) + len(runs)
}

// newerReleases are releases that ask for gragas 0.5.0, each with something in
// it that an older build does not know.
func newerReleases(version string) map[string]map[string]string {
	return map[string]map[string]string{
		"a column of the row":   asksFor(version, `"contract":2,"min_engine":"0.5.0","made_up":true`, nil),
		"a table":               asksFor(version, `"contract":2,"min_engine":"0.5.0"`, map[string]string{"made_ups.jsonl": "{}\n"}),
		"the contract's number": asksFor(version, `"contract":99,"min_engine":"0.5.0"`, nil),
	}
}

// TestInitAsksForTheGragasAReleaseNeeds: a release whose rulebook row asks for a
// newer gragas ends init not ready, dry and with --apply, naming both versions
// and the one to install, whatever else in the release this build does not know;
// no table is loaded and nothing is written.
//
// Risk: a project follows a release its gragas cannot read, or a person is told
// of an unknown field and not of the gragas to install.
func TestInitAsksForTheGragasAReleaseNeeds(t *testing.T) {
	t.Parallel()
	for name, files := range newerReleases("0.9.0") {
		for _, apply := range []bool{false, true} {
			word, said, _, left := asksInit(t, files, porttest.StoreSeed{Fails: errNoStore}, "v0.4.0", apply)
			if word != model.NotReady || !strings.Contains(said, "this gragas is 0.4.0, below the 0.5.0 the release asks for") || !strings.HasSuffix(said, "\ninstall gragas 0.5.0 or later") {
				t.Errorf("%s, --apply %v: ends %q, saying\n%s", name, apply, word, said)
			}
			if left != 0 {
				t.Errorf("%s, --apply %v: %d files and runs are left in the project", name, apply, left)
			}
		}
	}
}

// TestUpgradeAsksForTheGragasAReleaseNeeds: the same of an upgrade to such a
// release: the pin, the lock and every other file stay as they were.
//
// Risk: as of init.
func TestUpgradeAsksForTheGragasAReleaseNeeds(t *testing.T) {
	t.Parallel()
	for name, files := range newerReleases("1.2.0") {
		for _, run := range []string{"dry-run", "run-1"} {
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", git: true, run: run,
				ask: func(a *coreapi.ProjectAsk) { a.Engine = "v0.4.0" }}
			w := upWorld(t, u)
			w.SeedAnnotatedRelease(upFrom, "v1.2.0", "fixture-parent", files)
			w.SeedStore(porttest.StoreSeed{Fails: errNoStore})
			before := heldFiles(t, w, model.Root(upRepo))
			_, r, err := upgradeIn(t, w, u)
			if err != nil || r == nil {
				t.Errorf("%s, %s: ends %v, %v, want it not ready", name, run, r, err)
				continue
			}
			if r.Word() != model.NotReady || !strings.Contains(r.Observed(), "release 1.2.0 of fixture-parent: this gragas is 0.4.0, below the 0.5.0 the release asks for") ||
				!strings.HasPrefix(r.Hint(), "install gragas 0.5.0 or later") {
				t.Errorf("%s, %s: ends %q, saying\n%s\n%s", name, run, r.Word(), r.Observed(), r.Hint())
			}
			if after := heldFiles(t, w, model.Root(upRepo)); !maps.Equal(after, before) {
				t.Errorf("%s, %s: the project now holds %v", name, run, after)
			}
			if runs, err := w.Ports().FileJournal.Runs(model.Root(upRepo)); err != nil || len(runs) != 0 {
				t.Errorf("%s, %s: the journal holds %v, %v", name, run, runs, err)
			}
		}
	}
}

// onePart answers a query of the tables of release version, which hold one
// part, base, of the layer core.
func onePart(version string) func(string) model.StoreRows {
	return func(query string) model.StoreRows {
		rows := emptyTables(query)
		switch _, from, _ := strings.Cut(query, " FROM "); strings.Fields(from)[0] {
		case "rulebook":
			for _, row := range rows.Rows {
				row[1], row[2] = "fixture-parent", version
			}
		case "dimensions":
			rows.Rows = [][]any{{"layer", "The layers.", nil}, {"part", "The parts.", nil}}
		case "tags":
			rows.Rows = [][]any{{"core", "layer", "The core.", "Core"}, {"base", "part", "The base.", "Base"}}
		case "tag_relations":
			rows.Rows = [][]any{{"base", "core"}}
		}
		return rows
	}
}

// TestInitHoldsAMinimumItCanJudge: a build at the minimum and a release that
// asks for none make a plan that says nothing of it; a build with no release
// number, and a minimum that is no version, make one that says the minimum was
// not checked.
//
// Risk: a build is refused for a minimum it meets, or one that was not judged
// is taken as none.
func TestInitHoldsAMinimumItCanJudge(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ asks, engine, says string }{
		"at the minimum":        {`"0.5.0"`, "v0.5.0", ""},
		"past it":               {`"0.5.0"`, "v0.6.0", ""},
		"none asked for":        {`null`, "v0.4.0", ""},
		"no release number":     {`"0.5.0"`, "(devel)", `this build is "(devel)", which names no release`},
		"a number":              {`5`, "v0.4.0", `the release asks for "5", which is not a version`},
		"a list":                {`["0.5.0"]`, "v0.4.0", "which is not a version"},
		"a text of nothing":     {`""`, "v0.4.0", "which is not a version"},
		"a text, no version":    {`"soon"`, "v0.4.0", `the release asks for "soon", which is not a version`},
		"an address in its row": {`"https://someone:made-up@host.example"`, "v0.4.0", "which is not a version"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := asksFor("0.9.0", `"contract":2,"min_engine":`+c.asks, nil)
			word, said, pl, _ := asksInit(t, files, porttest.StoreSeed{Others: onePart("0.9.0")}, c.engine, false)
			if len(pl.Sections) == 0 {
				t.Fatalf("ends %q with no plan, saying\n%s", word, said)
			}
			at := slices.IndexFunc(pl.Sections[0].Lines, func(l string) bool { return strings.HasPrefix(l, project.NotCheckedEngine) })
			switch {
			case c.says == "" && at >= 0:
				t.Errorf("the plan says %q, want nothing of the minimum", pl.Sections[0].Lines[at])
			case c.says != "" && (at < 0 || !strings.Contains(pl.Sections[0].Lines[at], c.says)):
				t.Errorf("the plan says %q, want %q in a line of it", pl.Sections[0].Lines, c.says)
			case at >= 0 && strings.Contains(pl.Sections[0].Lines[at], "made-up"):
				t.Errorf("the plan shows a login: %q", pl.Sections[0].Lines[at])
			}
		})
	}
}

// TestUpgradeSaysAMinimumItCouldNotHold: the plan of an upgrade by a build with
// no release number says that the minimum was not checked.
//
// Risk: a minimum that was not judged is taken as none.
func TestUpgradeSaysAMinimumItCouldNotHold(t *testing.T) {
	t.Parallel()
	u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", git: true, ask: func(a *coreapi.ProjectAsk) { a.Engine = "(devel)" }}
	w := upWorld(t, u)
	w.SeedAnnotatedRelease(upFrom, "v1.2.0", "fixture-parent", asksFor("1.2.0", `"contract":2,"min_engine":"0.5.0"`, nil))
	w.SeedStore(porttest.StoreSeed{Others: onePart("1.2.0")})
	out, ok := planned(t, w, u).Preview(t.Context())
	if !ok {
		t.Fatalf("no plan: %+v", out)
	}
	if lines := changesOf(t, out.Plan); !slices.Contains(lines, project.NotCheckedEngine+`: this build is "(devel)", which names no release`) {
		t.Errorf("the plan says %q, want the minimum named as not checked", lines)
	}
}

// TestAReleaseThatDiffersFromItsHashNamesNoGragasToInstall: the minimum is read
// from a release that is the one its hash names, and from no other.
//
// Risk: a changed release sends a person to install what it names.
func TestAReleaseThatDiffersFromItsHashNamesNoGragasToInstall(t *testing.T) {
	t.Parallel()
	w, root, f := projectInitWorldOf(t, asksFor("0.9.0", `"contract":2,"min_engine":"0.5.0"`, nil), "")
	f.ContentHash = "t2:" + strings.Repeat("0", 64)
	f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
	c, err := coreapi.InitProject(w.Ports(), root, f, coreapi.Lines{Command: "gragas init", Applies: "gragas init --apply", Who: "gragas init"}, "run-1", "v0.4.0")
	if err != nil {
		t.Fatal(err)
	}
	if word, said := builtAs(c.Apply(t.Context(), "")); word != model.Refused || strings.Contains(said, "0.5.0") {
		t.Errorf("ends %q, want it refused for its hash alone, saying\n%s", word, said)
	}
}
