package coreapi_test

import (
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packageIn is the place in the project the lock of these tests names.
const packageIn = "node_modules/@example/rulebook"

// sourceAsked counts what is asked of a release's source, by the call.
type sourceAsked struct {
	port.Medium
	mu sync.Mutex
	of map[string]int
}

func (s *sourceAsked) count(call string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.of[call]++
}

func (s *sourceAsked) Versions(ctx context.Context, from string) ([]string, []string, error) {
	s.count("versions")
	return s.Medium.Versions(ctx, from)
}

func (s *sourceAsked) Release(ctx context.Context, from, version string) (model.Placed, error) {
	s.count("release")
	return s.Medium.Release(ctx, from, version)
}

func (s *sourceAsked) Tag(ctx context.Context, from, version string) (model.TagInfo, error) {
	s.count("tag")
	return s.Medium.Tag(ctx, from, version)
}

func (s *sourceAsked) Withdrawn(ctx context.Context, from string) (model.TipFile, error) {
	s.count("withdrawn")
	return s.Medium.Withdrawn(ctx, from)
}

// packageProject is a project pinned to release 1.0.0 of bookFrom, whose lock
// names the place packageIn. The releases cache holds no copy of the release
// and the place holds nothing until a test says so.
type packageProject struct {
	projWorld
	ask   coreapi.ProjectAsk
	files map[string]string // the project's
	book  map[string]string // the release's
	// medium, where set, stands before the source of a command run runs
	medium func(port.Medium) port.Medium
	sum    string
}

func packageProjectOf(t *testing.T) *packageProject {
	t.Helper()
	return packageProjectWith(t, nil, []model.LockPlugin{})
}

// packageProjectWith is packageProjectOf over a release that ships the files
// ships too, with rows for its lock's plugins.
func packageProjectWith(t *testing.T, ships map[string]string, rows []model.LockPlugin) *packageProject {
	t.Helper()
	files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
	w, _, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", files)
	w.SeedAssets(realContractSchemas(t))
	w.Seed(releasesCache, nil)
	readStandIns(w.World)
	bundle := boundBundle(t, "1.0.0", "k")
	book := releaseBook(testedIdentity("0.1.0"), "k")
	book[format.RulebookFile] = bundle
	maps.Copy(book, ships)
	w.SeedRelease(bookFrom, "v1.0.0", book)
	w.CommitTip(bookFrom, "README.md", "a rulebook\n")
	sum := porttest.TreeSum(book)
	lock, err := project.WriteLockRecord(model.LockRecord{
		Rulebooks: []model.LockRulebook{{
			Release:     "example",
			Version:     "1.0.0",
			Fingerprint: sum,
			Package:     packageIn,
			Files:       []model.LockFile{{Path: format.RulebookFile, Digest: digest.Prefixed([]byte(bundle))}},
			Plugins:     rows,
		}},
		Tools: []model.LockFile{},
	})
	if err != nil {
		t.Fatal(err)
	}
	files[pinFile] = onePin(`"name":"example","source":"`+bookFrom+`","version":"1.0.0"`, `"part:go"`)
	files[project.LockPath] = string(lock)
	w.Seed(string(w.root), files)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	return &packageProject{projWorld: w, ask: a, files: files, book: book, sum: sum}
}

// install puts the release's files at the place the lock names, with those of
// changed in their place.
func (e *packageProject) install(changed map[string]string) {
	files := maps.Clone(e.files)
	for at, text := range e.book {
		files[path.Join(packageIn, at)] = text
	}
	for at, text := range changed {
		files[path.Join(packageIn, at)] = text
	}
	e.Seed(string(e.root), files)
}

// fetchCopy places the release's fetched copy, and answers its root.
func (e *packageProject) fetchCopy(t *testing.T) model.Root {
	t.Helper()
	root, err := releasedRoot(t.Context(), e.Ports().Medium, bookFrom, "v1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// fillCopy places the release's filled copy, and answers its root.
func (e *packageProject) fillCopy(t *testing.T) model.Root {
	t.Helper()
	root, err := e.Ports().Medium.Fill(t.Context(), e.sum, func(put func(string, []byte) error) error {
		for at, text := range e.book {
			if err := put(at, []byte(text)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// filled is the root of the filled copy, "" while there is none.
func (e *packageProject) filled(t *testing.T) model.Root {
	t.Helper()
	root, err := e.Ports().Medium.Filled(t.Context(), e.sum)
	if err != nil && !errors.Is(err, port.ErrNotFetched) {
		t.Fatal(err)
	}
	return root
}

// alter changes one file of the copy at root.
func (e *packageProject) alter(root model.Root) {
	files := maps.Clone(e.book)
	files["sources.yaml"] += "# changed\n"
	e.Seed(string(root), files)
}

// packageRun is what one command read and asked.
type packageRun struct {
	err    error
	read   map[model.Root]map[string]int
	source map[string]int
	check  model.ProjectCheck
	status model.ProjectStatus
	said   []string // the lines explain and query say beside their answer
}

// bookRead says whether the run read the release's bundle at root.
func (r packageRun) bookRead(root model.Root) bool { return r.read[root][format.RulebookFile] > 0 }

// readingCommands are the commands that read a project's release and fetch none.
func readingCommands() []string { return []string{"explain", "query", "status", "check"} }

// looksFurther says whether command reads the installed package where there is
// no fetched copy.
func looksFurther(command string) bool { return command == "explain" || command == "query" }

// run runs one of readingCommands on the project.
func (e *packageProject) run(t *testing.T, command string) packageRun {
	t.Helper()
	p := e.Ports()
	reads := &fileReads{Tree: p.Tree, of: map[model.Root]map[string]int{}}
	if e.medium != nil {
		p.Medium = e.medium(p.Medium)
	}
	source := &sourceAsked{Medium: p.Medium, of: map[string]int{}}
	p.Tree, p.Medium = reads, source
	out := packageRun{read: reads.of, source: source.of}
	start := string(e.root)
	switch command {
	case "explain":
		got, err := coreapi.ExplainProject(t.Context(), p, start, pinFile, []string{untooled}, e.ask)
		out.said, out.err = []string{got.SourceUnasked}, err
	case "query":
		// the facts of the project are read with the release's own tag tables
		// and its settings, of which this one sets none
		settings := model.SettingNames()
		e.SeedStore(porttest.StoreSeed{Others: emptyTables, Selects: map[string]model.StoreRows{
			"SELECT " + strings.Join(settings, ", ") + " FROM rulebook": {Columns: settings},
			"select 1": {Columns: []string{"1"}, Rows: [][]any{{int64(1)}}},
		}})
		ask := e.ask // query looks for the manifests that narrow the pin
		ask.Files.Manifest = ".gragas/manifest.json"
		got, err := coreapi.QueryProject(t.Context(), p, start, pinFile, model.QueryAsk{SQL: "select 1"}, ask)
		out.said, out.err = coreapi.QueryNotes(got), err
	case "status":
		out.status, out.err = coreapi.StatusAt(t.Context(), p, start, pinFile, coreapi.StatusAsk{Engine: "v1.0.0", Files: e.ask.Files, WithdrawnDays: e.ask.WithdrawnDays, NamesFile: e.ask.NamesFile,
			Readers: e.ask.Readers, Releases: e.ask.Releases, Contracts: p.Schema, OpenHistory: e.ask.OpenHistory})
	case "check":
		out.check, out.err = coreapi.CheckProjectAt(t.Context(), p, start, pinFile, e.ask)
	default:
		t.Fatalf("%q is no command of these tests", command)
	}
	return out
}

// TestEveryReaderLooksInTheOneOrder: explain, query, status and check each
// read the fetched copy where there is one. Where there is none, explain and
// query read the filled one, and fill one from the installed package where
// there is neither. status is not ready then: it opens no package and no filled
// copy, and fills none. So is check, for here no merge base has the release and
// its tag states nothing (TestCheckTakesAPackageSomeoneVouchesFor has the rows
// where one does). A copy found is the only one the release is
// read from, and the package is not opened for it, but by check and status, which
// hold the package beside a fetched copy. With none of the three every command is not
// ready, check with --ci (TestAReleaseThatIsNotInstalledFailsWithTheCIOptionAlone
// has it without), and nothing is fetched, but for explain of a rule's id, which
// fetches the release once (readForRule).
//
// Risk: a project is judged by files that no source was asked for. Planted:
// readersOf answering the looking medium, with heldAtLock giving every command
// the release's own entry, lets status and check through in the second to the
// fourth row; the Filled call taken out of looking.Held opens the
// package in the second row and is not ready in the third.
func TestEveryReaderLooksInTheOneOrder(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                       string
		fetched, filled, installed bool
		readsFetched, opensPackage bool
		notReady                   bool
	}{
		{name: "all three", fetched: true, filled: true, installed: true, readsFetched: true},
		{name: "a filled copy and the package", filled: true, installed: true},
		{name: "a filled copy alone", filled: true},
		{name: "the package alone", installed: true, opensPackage: true},
		{name: "none", notReady: true},
	} {
		for _, command := range readingCommands() {
			t.Run(c.name+"/"+command, func(t *testing.T) {
				t.Parallel()
				control := packageProjectOf(t)
				control.fetchCopy(t)
				want := control.run(t, command)

				e := packageProjectOf(t)
				var fetched model.Root
				if c.fetched {
					fetched = e.fetchCopy(t)
				}
				if c.filled {
					e.fillCopy(t)
				}
				if c.installed {
					e.install(nil)
				}
				had := e.filled(t)
				e.ask.NeedInstall = c.notReady
				got := e.run(t, command)
				fetches := 0
				if c.notReady && command == "explain" {
					fetches = 1
				}
				if n := got.source["release"] + got.source["versions"]; n != fetches {
					t.Errorf("the source was asked for a release %d times, want %d", n, fetches)
				}
				if fetches > 0 {
					if got.err != nil || e.filled(t) != "" {
						t.Errorf("err = %v with the filled copy %q, want the fetched release read and none filled", got.err, e.filled(t))
					}
					return
				}
				if c.notReady || !c.fetched && !looksFurther(command) {
					if !errors.Is(got.err, coreapi.ErrNotReady) || e.filled(t) != had {
						t.Errorf("err = %v with the filled copy %q, want not ready and %q", got.err, e.filled(t), had)
					}
					if got.bookRead(e.root+"/"+packageIn) || had != "" && got.bookRead(had) {
						t.Error("the package or the filled copy was read")
					}
					return
				}
				if errText(got.err) != errText(want.err) {
					t.Errorf("err = %v, want what a fetched copy gives, %v", got.err, want.err)
				}
				if says := strings.Contains(strings.Join(got.said, "\n"), "the source: not asked"); looksFurther(command) && says == c.readsFetched {
					t.Errorf("said %q, want it said of the package alone that the source was not asked", got.said)
				}
				if got.bookRead(fetched) != c.readsFetched {
					t.Errorf("the fetched copy was read: %v, want %v", got.bookRead(fetched), c.readsFetched)
				}
				if got.bookRead(e.filled(t)) == c.readsFetched {
					t.Errorf("the filled copy was read: %v, want %v", got.bookRead(e.filled(t)), !c.readsFetched)
				}
				if opened := got.bookRead(e.root + "/" + packageIn); opened != (c.opensPackage || c.installed && !looksFurther(command)) {
					t.Errorf("the package was opened: %v", opened)
				}
			})
		}
	}
}

// TestNoPluginComesFromTheInstalledPackage: with no fetched copy in the cache, a
// pinned project's plugin is refused as not fetched, whatever the installed
// package ships and though an earlier explain filled a copy from it. With a
// fetched copy the bundle is that copy's, in the same run and in the next. The
// source is asked for nothing.
//
// Risk: a plugin that a pull request committed runs, or is offered for approval,
// by the package's word alone. What a check opens, once the release is vouched
// for, is TestAPackagesPluginOpensInACheckOnlyVouchedForAndApproved's.
func TestNoPluginComesFromTheInstalledPackage(t *testing.T) {
	t.Parallel()
	const module = "plugins/zed/1.0.0/plugin.wasm"
	ships, sum := shippedZed()
	ref := model.PluginRef{Name: "zed", Version: "1.0.0"}
	for _, c := range []struct {
		name            string
		filled, fetched bool
	}{
		{name: "the package alone"},
		{name: "a copy filled before", filled: true},
		{name: "a fetched copy", filled: true, fetched: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectWith(t, ships, zedRow(sum))
			e.install(nil)
			if c.filled {
				e.fillCopy(t)
			}
			if c.fetched {
				e.fetchCopy(t)
			}
			had := e.filled(t)
			p := e.Ports()
			source := &sourceAsked{Medium: p.Medium, of: map[string]int{}}
			bundles := func() *coreapi.PinnedBundles {
				return coreapi.NewPinnedBundles(coreapi.PinnedSource{
					Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: source, Remote: p.Remote}, nil },
					Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
				})
			}
			first := bundles()
			for run, b := range []*coreapi.PinnedBundles{first, first, bundles()} {
				got, err := b.Read(t.Context(), string(e.root), ref)
				if !c.fetched {
					if !errors.Is(err, port.ErrNotFetched) || len(got.Module) != 0 || e.filled(t) != had {
						t.Errorf("read %d = a bundle of %d bytes, %v, with the filled copy %q; want it not fetched and %q", run, len(got.Module), err, e.filled(t), had)
					}
				} else if err != nil || string(got.Module) != ships[module] || string(got.Read) != sum {
					t.Errorf("read %d = %s, %v; want the fetched copy's bundle %s", run, got.Read, err, sum)
				}
			}
			if len(source.of) != 0 {
				t.Errorf("the source was asked %v, want nothing", source.of)
			}
		})
	}
}

// errText is err's text, "" for none.
func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// refusedUntilFetched holds each reading command to refusing a changed copy,
// with the package installed and right, and to leaving the package shut; then
// fetch with --apply to asking the source once and placing its copy, which every
// command reads from then on. again is whether fetch says that it replaced a
// fetched copy.
func (e *packageProject) refusedUntilFetched(t *testing.T, again bool) {
	t.Helper()
	e.install(nil)
	had := e.filled(t)
	for _, command := range readingCommands() {
		got := e.run(t, command)
		if got.err == nil {
			t.Errorf("%s took a changed copy", command)
		}
		if got.bookRead(e.root+"/"+packageIn) || e.filled(t) != had {
			t.Errorf("%s went on to the package past a copy it refused", command)
		}
		if got.source["release"] != 0 {
			t.Errorf("%s fetched the release", command)
		}
	}
	p := e.Ports()
	source := &sourceAsked{Medium: p.Medium, of: map[string]int{}}
	p.Medium = source
	got, err := coreapi.FetchAt(t.Context(), p, string(e.root), pinFile, coreapi.FetchAsk{})
	if err != nil || got.State != model.FetchPlaced || got.Again != again || got.Sum != e.sum {
		t.Fatalf("fetch = %+v, %v; want a copy placed with the pin's hash, again %v", got, err, again)
	}
	if source.of["release"] != 1 {
		t.Errorf("fetch asked the source for the release %d times, want once", source.of["release"])
	}
	placed := e.fetchCopy(t)
	for _, command := range []string{"explain", "status", "check"} {
		if got := e.run(t, command); got.err != nil || !got.bookRead(placed) {
			t.Errorf("%s after the fetch = %v, want it to read the fetched copy", command, got.err)
		}
	}
}

// TestARefusedFetchedCopyIsNotReplacedByThePackage: a fetched copy with one
// file changed is refused by every reading command, though the installed
// package is the release: nothing is filled and the package is not opened.
// Fetch with --apply removes the copy and places the source's.
//
// Risk: a cache that was written to is passed over without a word, and nobody
// learns of it. Planted: looking.Held going on after a copy that was found
// fills one from the package.
func TestARefusedFetchedCopyIsNotReplacedByThePackage(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.alter(e.fetchCopy(t))
	e.refusedUntilFetched(t, true)
}

// TestAChangedFilledCopyIsRefusedAndCanBeMended: the same of a filled copy: its
// folder is named by the fingerprint, and it is held to it all the same. status
// and check do not see it. A fetched copy is found before it.
//
// Risk: a copy is trusted for its folder's name. Planted: the sum of a copy
// marked Filled not compared lets every command through.
func TestAChangedFilledCopyIsRefusedAndCanBeMended(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.alter(e.fillCopy(t))
	e.refusedUntilFetched(t, false)
}

// stateOfBook is a state file with the withdrawn list of bookFrom read on day.
func stateOfBook(day string) string {
	return jsonLine("format: 2\nwithdrawn:\n  - source: " + bookFrom + "\n    read: \"" + day + "\"\n")
}

// TestWithThePackageInstalledNoReleaseIsFetched: no reading command asks the
// source for a release or for its versions. explain and query read the installed
// package and ask for nothing. check and status read the fetched copy and ask
// for the withdrawn list alone, and only while the state file does not speak for this machine: it is
// not there, too old, or tracked by git. A list that names the installed
// release is said by both.
//
// Risk: a package that is there hides that its release was withdrawn, or a
// project that has all it needs still waits for its source.
func TestWithThePackageInstalledNoReleaseIsFetched(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, state     string
		tracked, listed bool
		asks            int // how often check and status each ask for the list
	}{
		{name: "a recent state file", state: stateOfBook("2026-11-21")},
		{name: "no state file", asks: 1},
		{name: "a state file too old", state: stateOfBook("2026-11-01"), asks: 1},
		{name: "a recent state file git tracks", state: stateOfBook("2026-11-21"), tracked: true, asks: 1},
		{name: "a list that names the release", listed: true, asks: 1},
	} {
		for _, command := range readingCommands() {
			t.Run(c.name+"/"+command, func(t *testing.T) {
				t.Parallel()
				e := packageProjectOf(t)
				if c.state != "" {
					e.files[stateFile] = c.state
				}
				index := map[string]string{}
				if c.tracked {
					index[stateFile] = c.state
				}
				tracked(t, e.projWorld, project.Loaded{Root: e.root}, index)
				if c.listed {
					e.CommitTip(bookFrom, release.WithdrawnPath, tipList("1.0.0"))
				}
				e.ask.Files.State, e.ask.WithdrawnDays = stateFile, 7
				e.install(nil)
				reports := !looksFurther(command)
				var fetched model.Root
				if reports {
					fetched = e.fetchCopy(t)
				}
				got := e.run(t, command)
				if reports && !got.bookRead(fetched) || !reports && !got.bookRead(e.filled(t)) {
					t.Fatalf("err = %v, want the release read", got.err)
				}
				want := map[string]int{}
				if reports && c.asks > 0 {
					want["withdrawn"] = c.asks
				}
				if !maps.Equal(got.source, want) {
					t.Errorf("the source was asked %v, want %v", got.source, want)
				}
				if got.err != nil {
					t.Fatal(got.err)
				}
				if !reports {
					return
				}
				says := len(ofKind(got.check, model.GateWithdrawn)) == 1 || slices.ContainsFunc(got.status.Warnings, func(w model.StatusWarning) bool {
					return w.Kind == model.WarnWithdrawn && strings.Contains(w.Msg, "1.0.0")
				})
				if says != c.listed {
					t.Errorf("says the release is withdrawn: %v, want %v", says, c.listed)
				}
			})
		}
	}
}

// TestFetchAsksTheSourceAndNotThePackage: with the package installed and a copy
// filled from it, the plan of fetch says that the release is missing and asks
// nothing. With --apply the source is asked for the release once, the withdrawn
// list is read, the release is said to be withdrawn, and the day is kept.
//
// Risk: a package's word is taken for the source's, and check then passes on
// it. Planted: fetchFrom over the looking medium, used by project.Fetch, holds
// the release and never asks the source.
func TestFetchAsksTheSourceAndNotThePackage(t *testing.T) {
	t.Parallel()
	e := packageProjectOf(t)
	e.CommitTip(bookFrom, release.WithdrawnPath, tipList("1.0.0"))
	e.install(nil)
	e.fillCopy(t)
	p := e.Ports()
	source := &sourceAsked{Medium: p.Medium, of: map[string]int{}}
	p.Medium = source
	ask := coreapi.FetchAsk{State: stateFile, Today: func() string { return "2026-11-22" }, WithdrawnDays: 7}
	plan, err := coreapi.FetchPlanAt(t.Context(), p, string(e.root), pinFile, ask)
	if err != nil || plan.State != model.FetchMissing || len(source.of) != 0 {
		t.Fatalf("the plan = %+v, %v, asking %v; want the release missing and nothing asked", plan, err, source.of)
	}
	got, err := coreapi.FetchAt(t.Context(), p, string(e.root), pinFile, ask)
	if err != nil || got.State != model.FetchPlaced || got.Withdrawn == nil || got.Withdrawn.Release == nil {
		t.Fatalf("fetch = %+v, %v; want the release placed and said to be withdrawn", got, err)
	}
	if want := map[string]int{"release": 1, "withdrawn": 1}; !maps.Equal(source.of, want) {
		t.Errorf("the source was asked %v, want %v", source.of, want)
	}
	kept, _ := e.File(e.root, stateFile)
	held, err := project.ParseState(stateFile, []byte(kept))
	if err != nil || held.For(bookFrom).LastFetch != "2026-11-22" || !slices.Equal(held.Releases(bookFrom), []string{"1.0.0"}) {
		t.Errorf("the state file holds %+v, %v; want the day and release 1.0.0", held, err)
	}
}
