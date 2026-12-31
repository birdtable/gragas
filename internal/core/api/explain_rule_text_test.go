package coreapi_test

import (
	"context"
	"errors"
	"github.com/birdtable/gragas/internal/core/format"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// The rule of these tests no tool holds, and its one pair's files.
const (
	untooled = "go.errors.3"
	goodFile = "pairs/go.errors.3/1/good.go"
	badFile  = "pairs/go.errors.3/1/bad.go"
	// explainSource is where the release is fetched from.
	explainSource = "https://git.example/rulebook"
)

// countedMedium counts what reaches the source of a release.
type countedMedium struct {
	port.Medium
	fetched *int
}

func (m countedMedium) Release(ctx context.Context, from, version string) (model.Placed, error) {
	*m.fetched++
	return m.Medium.Release(ctx, from, version)
}

// explained is a project pinned to a release, on the disk: its pin and its
// lock, with the release at its source and nothing in the releases cache.
type explained struct {
	*porttest.World
	root    model.Root
	release map[string]string // the release's files
	files   map[string]string // the project's
	ask     coreapi.ProjectAsk
	fetched int
}

// explainWorld is an explained whose release holds the rule untooled, with its
// reasoning and its pair and no binding, and is a package that a plugin locates
// in node_modules. extra are more files of the project.
func explainWorld(t *testing.T, extra map[string]string) *explained {
	t.Helper()
	return explainWorldOf(t, func(map[string]string) {}, extra)
}

// explainWorldOf is explainWorld with the release edited before it is published.
func explainWorldOf(t *testing.T, edit func(release map[string]string), extra ...map[string]string) *explained {
	t.Helper()
	return explainWorldOfBook(t, func(*model.Book) {}, edit, extra...)
}

// explainWorldOfBook is explainWorldOf with the release's book edited too.
func explainWorldOfBook(t *testing.T, ofBook func(*model.Book), edit func(release map[string]string), extra ...map[string]string) *explained {
	t.Helper()
	doc := releasedBook(t)
	doc.Exclusions = nil
	for i := range doc.Rules {
		if doc.Rules[i].Origin == model.Imported {
			doc.Rules[i].Origin = model.Authored
		}
		if doc.Rules[i].ID == untooled {
			doc.Rules[i].Reasoning = &model.Reasoning{Definition: "A lost error is found late.", Pros: []string{"The cause is kept."}}
			doc.Rules[i].Bindings = nil
		}
	}
	ofBook(&doc)
	data := bookText(t, doc)
	e := &explained{World: porttest.NewWorld(t), release: map[string]string{
		format.RulebookFile: releaseJSON(data), "package.json": "{\"name\":\"@example/rulebook\",\"version\":\"0.9.0\"}\n",
		goodFile: "if err != nil {\n\treturn err\n}\n", badFile: "_ = err\n",
	}}
	edit(e.release)
	e.SeedSchemas("v3/identity.schema.json")
	assets := map[string]string{}
	for name, body := range filesBelow(t, bundleSchemas) {
		assets[path.Join(contract.SchemaDir, "v3", name)] = body
	}
	readStandIns(e.World)
	e.SeedAssets(assets)
	e.Seed(releasesCache, nil)
	e.SeedRelease(explainSource, parentTag, e.release)

	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go"}, []string{"service"}), Format: 1})
	if err != nil {
		t.Fatal(err)
	}
	lock := model.LockRecord{Rulebooks: []model.LockRulebook{{Release: "example", Version: "0.9.0", Fingerprint: porttest.TreeSum(e.release), Files: []model.LockFile{}, Plugins: []model.LockPlugin{}}}, Tools: []model.LockFile{}}
	for _, p := range slices.Sorted(maps.Keys(e.release)) {
		lock.Head().Files = append(lock.First().Files, model.LockFile{Path: p, Digest: digest.Prefixed([]byte(e.release[p]))})
	}
	locked, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	e.files = map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": string(pin), ".gragas/lock.json": string(locked)}
	for _, more := range extra {
		maps.Copy(e.files, more)
	}
	e.root = e.Seed("/proj", e.files)
	from := "node_modules"
	pl := servedBy(e.World, e.root, "b-lint", "1.0.0", "lint-b")
	pl.Facts.ResolveFrom = &from
	pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	e.ask = coreapi.ProjectAsk{Releases: coreapi.Releases{Cache: releasesCache, Contracts: e.Ports().Schema}, Files: coreapi.ProjectNames{Lock: ".gragas/lock.json", Manifest: ".gragas/manifest.json"},
		Plugins: coreapi.AuditPlugins{Plugins: e.Ports().Plugins, Root: e.root, Command: "explain", Engine: "v0.0.0-test"},
		Readers: coreapi.Readers{Words: coreapi.ShippedWords()}}
	return e
}

// explain runs explain of asked from the folder here below the project's root,
// and fails the test on a run that changes a file of the project.
func (e *explained) explain(t *testing.T, here string, asked ...string) (model.ProjectExplained, error) {
	t.Helper()
	p := e.Ports()
	p.Medium = countedMedium{p.Medium, &e.fetched}
	got, err := coreapi.ExplainProject(t.Context(), p, path.Join(string(e.root), here), ".gragas/pin.json", asked, e.ask)
	for f, want := range e.files {
		if data, ok := e.File(e.root, f); !ok || data != want {
			t.Errorf("%s = %q, %v after explain; want it as it was", f, data, ok)
		}
	}
	return got, err
}

// pairShown is the pair of what explain says of untooled.
func pairShown(t *testing.T, e *explained, here string) model.RulePair {
	t.Helper()
	got, err := e.explain(t, here, untooled)
	if err != nil {
		t.Fatalf("ExplainProject = %v, want the rule", err)
	}
	if got.Says == nil || got.Says.Pair == nil {
		t.Fatalf("says = %+v, want a pair", got.Says)
	}
	return *got.Says.Pair
}

// TestExplainOfARuleNoToolEnforcesShowsItsStatementItsReasoningAndOnePair:
// explain of the id of a rule with no binding is no refusal and no bare "0
// entries": it holds the release's statement and reasoning, no tool, and the
// pair's two files as committed, with no file of the project changed.
//
// Risk: the rules a person or an agent alone can keep are the ones the tool
// says nothing of. Planted: the ruleText call taken out of ExplainProject says
// nothing of the rule.
func TestExplainOfARuleNoToolEnforcesShowsItsStatementItsReasoningAndOnePair(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	got, err := e.explain(t, "", untooled)
	if err != nil {
		t.Fatalf("ExplainProject = %v, want the rule", err)
	}
	if got.Subject != model.SubjectRule || len(got.Observations) != 0 || got.Says == nil {
		t.Fatalf("explained = %+v, want a rule, no entry and what the release says of it", got)
	}
	s := got.Says
	if s.Rule != untooled || s.Statement == "" || s.Reasoning == nil || s.Reasoning.Definition != "A lost error is found late." || len(s.HeldBy) != 0 {
		t.Errorf("says = %+v, want the statement, the reasoning and no tool", s)
	}
	want := model.RulePair{Number: 1, Good: model.PairText{File: goodFile, Text: e.release[goodFile]}, Bad: model.PairText{File: badFile, Text: e.release[badFile]}}
	if s.Pair == nil || *s.Pair != want || s.NoPair != "" {
		t.Errorf("pair = %+v (%q), want %+v", s.Pair, s.NoPair, want)
	}
	if got, err := e.explain(t, "", "a/x.go"); err != nil || got.Says != nil {
		t.Errorf("explain of a path = %+v, %v; want no rule's text", got.Says, err)
	}
}

// TestExplainReadsTheInstalledBuildOnlyWhenItsFilesMatch: the pair is read
// from the installed build, the nearest above the working folder, when each
// file of it is the lock's; one file edited, gone or led out of the project,
// whichever file it is, and a build at another version, give the pair of the
// copy in the releases cache, and never the build's.
//
// Risk: an installed file edited by hand, or by a package's install step, puts
// its words before an agent as the pinned rulebook's. Planted: the
// heldInstalled test taken out of pairPlace reads each of those builds.
func TestExplainReadsTheInstalledBuildOnlyWhenItsFilesMatch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		edit      func(build map[string]string)
		plant     func(e *explained)
		at, here  string
		installed bool
	}{
		"every file the lock's":  {installed: true},
		"a file no lock names":   {edit: func(b map[string]string) { b["README.md"] = "added\n" }, installed: true},
		"below, build at root":   {here: "apps/web", installed: true},
		"in the working folder":  {at: "apps/web/", here: "apps/web", installed: true},
		"below the working one":  {at: "apps/web/"},
		"the pair edited":        {edit: func(b map[string]string) { b[goodFile] = "edited\n" }},
		"another file edited":    {edit: func(b map[string]string) { b[format.RulebookFile] += "\n" }},
		"another file gone":      {edit: func(b map[string]string) { delete(b, format.RulebookFile) }},
		"a version of its own":   {edit: func(b map[string]string) { b["package.json"] = strings.Replace(b["package.json"], "0.9.0", "0.9.1", 1) }},
		"the pair led out of it": {edit: func(b map[string]string) { delete(b, goodFile) }, plant: func(e *explained) { e.Link(e.root, installedAt+"/"+goodFile, "../../../../../../../elsewhere.go") }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			build := maps.Clone(explainWorld(t, nil).release)
			if c.edit != nil {
				c.edit(build)
			}
			files := below(c.at+installedAt, build)
			files["apps/web/x.go"] = "package web\n"
			e := explainWorld(t, files)
			if c.plant != nil {
				c.plant(e)
			}
			got := pairShown(t, e, c.here)
			want := ""
			if c.installed {
				want = c.at + installedAt
			}
			if got.Installed != want {
				t.Errorf("the pair was read from %q, want %q", got.Installed, want)
			}
			if got.Good.Text != e.release[goodFile] || got.Bad.Text != e.release[badFile] {
				t.Errorf("pair = %+v, want the release's own files", got)
			}
		})
	}
}

// TestExplainFetchesThePinnedReleaseForARuleAloneAndOnlyOnce: with no copy in
// the releases cache a rule's id fetches the pinned release, and a second
// explain reads the copy; a path and a tool entry fetch nothing and are not
// ready, naming the fetch. A release whose tree is not the lock's fingerprint
// is refused at the pin and no copy is kept, and a fetch that fails is not
// ready with the cause.
//
// Risk: a reading command that reaches the network for whatever is typed, or
// takes a release the lock does not hold. Planted: the ruleIDForm test taken out
// of readForRule fetches for the path.
func TestExplainFetchesThePinnedReleaseForARuleAloneAndOnlyOnce(t *testing.T) {
	t.Parallel()
	notFetched := func(t *testing.T, err error, says ...string) {
		t.Helper()
		if !errors.Is(err, coreapi.ErrNotReady) {
			t.Fatalf("ExplainProject = %v, want not ready", err)
		}
		for _, s := range says {
			if !strings.Contains(err.Error(), s) {
				t.Errorf("ExplainProject = %v, want it to say %q", err, s)
			}
		}
	}
	t.Run("a rule", func(t *testing.T) {
		t.Parallel()
		e := explainWorld(t, nil)
		for range 2 {
			pairShown(t, e, "")
		}
		if e.fetched != 1 {
			t.Errorf("%d fetches, want one", e.fetched)
		}
	})
	for _, asked := range [][]string{{"a/x.go"}, {"x.go"}, {"v1.2.3"}, {"go/errors.x.1"}, {"golangci-lint", "errorlint"}, {untooled, "errorlint"}} {
		t.Run(strings.Join(asked, " "), func(t *testing.T) {
			t.Parallel()
			e := explainWorld(t, nil)
			_, err := e.explain(t, "", asked...)
			notFetched(t, err)
			if next := coreapi.ProjectNext(err, "", nil); next != project.FetchLine {
				t.Errorf("next = %q, want %q", next, project.FetchLine)
			}
			if e.fetched != 0 {
				t.Errorf("%d fetches, want none", e.fetched)
			}
		})
	}
	t.Run("another tree than the lock's", func(t *testing.T) {
		t.Parallel()
		e := explainWorld(t, nil)
		moved := maps.Clone(e.release)
		moved[goodFile] = "moved\n"
		e.SeedRelease(explainSource, parentTag, moved)
		_, err := e.explain(t, "", untooled)
		notFetched(t, err, porttest.TreeSum(moved), porttest.TreeSum(e.release))
		if next := coreapi.ProjectNext(err, "gragas version", nil); !strings.Contains(next, ".gragas/pin.json") {
			t.Errorf("next = %q, want the pin's line", next)
		}
		if _, err := e.Ports().Medium.Held(t.Context(), explainSource, "0.9.0"); !errors.Is(err, port.ErrNotFetched) {
			t.Errorf("Held = %v, want the refused copy removed", err)
		}
	})
	t.Run("a source without the tag", func(t *testing.T) {
		t.Parallel()
		e := explainWorld(t, nil)
		p := e.Ports()
		p.Medium = brokenMedium{p.Medium}
		_, err := coreapi.ExplainProject(t.Context(), p, string(e.root), ".gragas/pin.json", []string{untooled}, e.ask)
		notFetched(t, err, "could not be fetched", "the host is away")
		if next := coreapi.ProjectNext(err, "", nil); next != project.FetchLine {
			t.Errorf("next = %q, want %q", next, project.FetchLine)
		}
	})
}

// brokenMedium reaches no source.
type brokenMedium struct{ port.Medium }

func (brokenMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, errors.New("the host is away")
}

// TestExplainSaysWhyARuleHasNoExample: a rule that lists no pair, a pair file
// the release does not hold, and one that is not text are each said, and the
// rule is still answered.
//
// Risk: an example left out with no word reads as a rule that needs none.
func TestExplainSaysWhyARuleHasNoExample(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		asked string
		edit  func(files map[string]string)
		says  string
	}{
		"no pair":       {"go.layout.2", func(map[string]string) {}, "holds no example pair"},
		"no bad side":   {untooled, func(f map[string]string) { delete(f, badFile) }, "0 files of its bad side"},
		"two bad sides": {untooled, func(f map[string]string) { f["pairs/go.errors.3/1/bad.ts"] = "x\n" }, "2 files of its bad side"},
		"a side of folders": {untooled, func(f map[string]string) {
			delete(f, badFile)
			f["pairs/go.errors.3/1/bad/a.go"] = "x\n"
		}, "bad side as a folder of files"},
		"a side not text": {untooled, func(f map[string]string) { f[goodFile] = "\xff\xfe" }, "not UTF-8 text"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := explainWorldOf(t, c.edit)
			got, err := e.explain(t, "", c.asked)
			if err != nil {
				t.Fatal(err)
			}
			if got.Says == nil || got.Says.Pair != nil || !strings.Contains(got.Says.NoPair, c.says) || got.Says.Statement == "" {
				t.Errorf("says = %+v, want the statement, no pair and %q", got.Says, c.says)
			}
		})
	}
}

// swappedTree gives the pair's good file of an installed build as the release's
// once, and as another file at each later read.
type swappedTree struct {
	port.Tree
	reads *int
}

func (s swappedTree) ReadWithin(root model.Root, p string, most int64, names port.Names) ([]byte, error) {
	data, err := s.Tree.ReadWithin(root, p, most, names)
	if p == installedAt+"/"+goodFile {
		if *s.reads++; *s.reads > 1 {
			return []byte("swapped\n"), err
		}
	}
	return data, err
}

// TestExplainNeverShowsAPairFileChangedAfterTheBuildWasHeld: a file that is the
// lock's when the build is held and another one when it is read for the answer
// is not shown, and the answer says so.
//
// Risk: a file swapped between the two reads is shown as the pinned one.
// Planted: the digest test taken out of example shows the swapped file.
func TestExplainNeverShowsAPairFileChangedAfterTheBuildWasHeld(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, below(installedAt, explainWorld(t, nil).release))
	p, reads := e.Ports(), 0
	p.Tree = swappedTree{p.Tree, &reads}
	got, err := coreapi.ExplainProject(t.Context(), p, string(e.root), ".gragas/pin.json", []string{untooled}, e.ask)
	if err != nil {
		t.Fatal(err)
	}
	if reads != 2 || got.Says == nil || got.Says.Pair != nil || !strings.Contains(got.Says.NoPair, goodFile+" is not the file the lock holds") {
		t.Errorf("%d reads, says = %+v; want two reads and the swapped file named, not shown", reads, got.Says)
	}
}

// TestExplainGivesNoWordWhereTheReleaseShipsNoRuleFile: of a tool that keeps
// each rule in a file of its own, a release that ships none leaves no entry to
// be said absent, and why is said.
// Risk: explain calls every rule of a project that has them all missing.
func TestExplainGivesNoWordWhereTheReleaseShipsNoRuleFile(t *testing.T) {
	t.Parallel()
	e := explainWorld(t, nil)
	for _, r := range releasedBook(t).Rules {
		for _, b := range r.Bindings {
			p := porttest.NewStandinPlugin()
			p.Facts.Tool, p.Facts.Targets = b.Tool, []plugin.Target{plugin.TargetSource, plugin.TargetConfig, plugin.TargetDependency}
			p.Facts.Config = &plugin.ToolConfig{Files: []string{"sgconfig.yml"}, Beside: []string{}, RuleFiles: &plugin.ConfigRules{Dirs: "ruleDirs", Ext: []string{".yml"}, As: "rules.yml"}}
			e.PluginsOf().Install(string(e.root), model.PluginRef{Name: b.Tool, Version: "1.0.0"}, p)
		}
	}
	e.ask.Plugins = coreapi.AuditPlugins{Plugins: e.Ports().Plugins, Root: e.root}
	got, err := e.explain(t, "", "go.layout.2")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Observations) == 0 {
		t.Fatalf("no observations: %+v", got)
	}
	for _, o := range got.Observations {
		if o.Word != "" || !strings.Contains(o.Reason, "the release holds no file") {
			t.Errorf("%s %s: %q (%s), want no word and why", o.Tool, o.Key, o.Word, o.Reason)
		}
	}
}
