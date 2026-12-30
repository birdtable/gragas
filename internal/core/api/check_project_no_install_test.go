package coreapi_test

import (
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// TestAReleaseThatIsNotInstalledFailsWithTheCIOptionAlone: the lock's release
// is not in the releases cache. With nothing at the package's place, or no
// place named, a check says that no rule was checked and ends done, and with
// --ci it is not ready and names the fetch; the source is asked for nothing in
// both. A package that is there and is not
// the release is not ready either way, and so is a pin past its lock. Only
// where nothing is there does the not ready say that no rule was checked.
//
// Risk: a CI job with nothing installed is green, or a copy that is not the
// release's passes as one that is only missing.
func TestAReleaseThatIsNotInstalledFailsWithTheCIOptionAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		set    func(t *testing.T, e *packageProject)
		absent bool
	}{
		"nothing at the package's place": {func(*testing.T, *packageProject) {}, true},
		"no place named": {func(t *testing.T, e *packageProject) {
			t.Helper()
			lock := e.files[project.LockPath]
			e.files[project.LockPath] = strings.Replace(lock, `"package":"`+packageIn+`"`, `"package":""`, 1)
			if e.files[project.LockPath] == lock {
				t.Fatal("the lock names no package to take out")
			}
			e.Seed(string(e.root), e.files)
		}, true},
		"a package that is not the release": {func(_ *testing.T, e *packageProject) {
			e.install(map[string]string{"zorbquux.js": "1\n"})
		}, false},
		"a pin past its lock": {func(t *testing.T, e *packageProject) {
			t.Helper()
			e.bump(t)
			e.Seed(string(e.root), e.files)
		}, false},
	} {
		for _, ci := range []bool{false, true} {
			t.Run(name+map[bool]string{true: "/--ci"}[ci], func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				e.ask.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
				c.set(t, e)
				e.ask.NeedInstall = ci
				ran := e.run(t, "check")
				got, err := ran.check, ran.err
				if c.absent && (len(ran.source) != 0 || e.filled(t) != "") {
					t.Errorf("the source was asked %v and the filled copy is %q, want nothing asked and none filled", ran.source, e.filled(t))
				}
				if ci || !c.absent {
					if !errors.Is(err, coreapi.ErrNotReady) || got.NotInstalled != nil || len(got.Findings) != 0 {
						t.Fatalf("got %+v, %v; want not ready and nothing found", got, err)
					}
					if says := strings.Contains(err.Error(), "no rule was checked: "); says != c.absent {
						t.Errorf("it says %q; that no rule was checked is said: %t, want %t", err, says, c.absent)
					}
					if next := coreapi.ProjectNext(err, "gragas check", nil); c.absent && next != project.FetchLine {
						t.Errorf("next = %q, want %q", next, project.FetchLine)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				n := got.NotInstalled
				if got.Word() != model.Done || n == nil || !n.NoRule || n.Next != project.FetchLine || !strings.HasPrefix(n.Said, "no rule was checked") {
					t.Fatalf("ends %q saying %+v, want done, saying first that no rule was checked", got.Word(), n)
				}
				if len(got.Findings) != 1 || got.Findings[0].Kind != model.GateNoBuildInstalled || got.Findings[0].Fails() ||
					!strings.Contains(got.Findings[0].Msg, "is not in the releases cache") {
					t.Errorf("found %+v, want the release not in the cache, listed", got.Findings)
				}
				doc, err := json.Marshal(coreapi.ProjectDocOf(got, got.Word()))
				if err != nil || !strings.Contains(string(doc), `"no_rule_checked":true`) {
					t.Errorf("the document is %s (%v), want it to say no rule was checked", doc, err)
				}
			})
		}
	}
}

// TestACheckOfNoRuleHoldsTheProjectsCIToTheOption: with nothing of the release
// on this machine, a check without --ci ends done only where every CI file was
// read and none calls gragas check without --ci. Else it is not ready: it names
// the file and the line of the call, or what could not be read, and the line to
// write.
//
// Risk: a CI job that has gragas check and fetches nothing is green with no
// rule checked, or a fresh clone of a project whose CI is right cannot pass.
func TestACheckOfNoRuleHoldsTheProjectsCIToTheOption(t *testing.T) {
	t.Parallel()
	const flow = ".github/workflows/ci.yml"
	job := func(steps string) string {
		return "on: pull_request\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n" + steps
	}
	right, plain := job("      - run: gragas check --ci\n"), job("      - run: gragas check\n")
	action := job("      - uses: ./.github/actions/check\n")
	for name, c := range map[string]struct {
		files map[string]string
		stops []string // what the ending says, none where the check ends done
	}{
		"no workflow":                    {nil, nil},
		"the line with --ci":             {map[string]string{flow: right}, nil},
		"no call of check":               {map[string]string{flow: job("      - run: make\n")}, nil},
		"a plain check":                  {map[string]string{flow: plain}, []string{flow + ":6", "write gragas check --ci"}},
		"a plain check beside the line":  {map[string]string{flow: right, ".github/workflows/nightly.yml": plain}, []string{".github/workflows/nightly.yml:6", "write gragas check --ci"}},
		"a workflow that is no mapping":  {map[string]string{flow: "- a\n"}, []string{flow + " cannot be read", "gragas check --ci"}},
		"a workflow past the read cap":   {map[string]string{flow: strings.Repeat("a\n", 5<<20)}, []string{flow + " is larger than the read cap"}},
		"the line beside an unread one":  {map[string]string{flow: right, ".github/workflows/nightly.yml": "- a\n"}, []string{"nightly.yml cannot be read"}},
		"an action gragas does not read": {map[string]string{flow: action}, []string{"the project's own action ./.github/actions/check"}},
		"such an action beside the line": {map[string]string{flow: right, ".github/workflows/other.yml": action}, nil},
		"a CI of another kind":           {map[string]string{".gitlab-ci.yml": "check:\n  script: [gragas check]\n"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			maps.Copy(e.files, c.files)
			e.Seed(string(e.root), e.files)
			e.ask.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
			ran := e.run(t, "check")
			if len(ran.source) != 0 {
				t.Errorf("the source was asked %v, want nothing asked", ran.source)
			}
			if c.stops == nil {
				if n := ran.check.NotInstalled; ran.err != nil || ran.check.Word() != model.Done || n == nil || !n.NoRule {
					t.Fatalf("got %+v, %v; want done, saying that no rule was checked", ran.check, ran.err)
				}
				return
			}
			if !errors.Is(ran.err, coreapi.ErrNotReady) || coreapi.ProjectNext(ran.err, "gragas check", nil) != project.FetchLine {
				t.Fatalf("got %+v, %v; want not ready, naming %s", ran.check, ran.err, project.FetchLine)
			}
			for _, want := range append(c.stops, "no rule was checked", "is not in the releases cache") {
				if !strings.Contains(ran.err.Error(), want) {
					t.Errorf("it says %q, want %q in it", ran.err, want)
				}
			}
		})
	}
}

// TestACheckOfNoRuleIsNotDoneWithoutTheTierTable: the table names the CI files
// to look in, so with one that was refused, or none, a check of no rule is not
// ready and says why, in a project with no CI file too.
//
// Risk: a gragas whose own table cannot be read looks in no file and passes.
func TestACheckOfNoRuleIsNotDoneWithoutTheTierTable(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		tiers coreapi.TierTable
		says  string
	}{
		"refused": {coreapi.TierTable{Refused: "audit/tiers.json: made up"}, "audit/tiers.json: made up"},
		"none":    {coreapi.TierTable{}, "no tier table"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectOf(t)
			e.ask.Tiers = c.tiers
			ran := e.run(t, "check")
			if !errors.Is(ran.err, coreapi.ErrNotReady) || !strings.Contains(ran.err.Error(), c.says) || !strings.Contains(ran.err.Error(), "is not known") {
				t.Fatalf("got %+v, %v; want not ready, saying %q", ran.check, ran.err, c.says)
			}
		})
	}
}

// TestAMissingBuildFailsWithTheCIOptionWhereTheProjectShouldHaveOne: with the
// release fetched, the lock's package not there fails the check with --ci and is
// said first without. So does a tool in play that reads a build, or whose run
// line starts a file of one. A project whose lock names no package, and whose
// tools in play need none, has nothing to mend, and passes either way.
//
// Risk: a CI job whose install step is gone stays green, or a project that
// installs no package can never pass with --ci. Planted: heldInstall that asks
// no run line passes the row of one with --ci.
func TestAMissingBuildFailsWithTheCIOptionWhereTheProjectShouldHaveOne(t *testing.T) {
	t.Parallel()
	for _, ci := range []bool{false, true} {
		e := packageProjectOf(t)
		e.fetchCopy(t)
		e.ask.NeedInstall = ci
		got, err := e.checked(t, packageTree{})
		if err != nil {
			t.Fatal(err)
		}
		f := ofKind(got, model.GatePackageNotThere)
		if len(f) != 1 || f[0].Fails() != ci {
			t.Errorf("--ci %t: found %+v, want the package not there, failing only with --ci", ci, f)
		}
		if n := got.NotInstalled; n == nil || n.NoRule || !strings.HasPrefix(n.Said, "no installed build was held to the lock") {
			t.Errorf("--ci %t: says %+v first, want that no build was held, and not that no rule was checked", ci, n)
		}
	}
	const starts = "a tool in play has a run line that starts a file of the build"
	for name, bound := range map[string]string{"a tool in play reads a build": "lint-b", starts: "lint-a", "none does": "lint-a"} {
		for _, ci := range []bool{false, true} {
			w, l, a := installedWorld(t, true, nil)
			servedAs(w, l.Root, true, false)
			book := releaseBook(testedIdentity("0.1.0"), "k")
			withRules(book, goRules(rule("go.errors.1", "active", bound, "k")))
			if name == starts {
				book["plugins/lint-a/1.0.0/plugin.json"] = coreapi.TabledManifest("lint-a")
				book["plugins/lint-a/1.0.0/"+pluginbundle.ModuleFile] = "module"
			}
			installedRelease(t, w, &l, &a, book)
			a.NeedInstall = ci
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			owed := name != "none does"
			f := ofKind(got, model.GateNoBuildInstalled)
			if len(f) != 1 || f[0].Fails() != (ci && owed) || (got.NotInstalled != nil) != owed {
				t.Errorf("%s, --ci %t: found %+v and says %+v first, want one that fails: %t, said first: %t", name, ci, f, got.NotInstalled, ci && owed, owed)
			}
		}
	}
}
