package coreapi_test

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func TestACheckOfAFolderWritesNothing(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	w.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "task", "gate"))))
	held := map[string]string{
		".git":              "gitdir: elsewhere\n",
		".gragas/pin.json":  onePin(`"name":"example","source":"`+bookFrom+`","version":"1.1.0"`, `"part:go"`),
		".gragas/lock.json": lockOfRelease("1.1.0", digest.Prefixed([]byte("bundle")), digest.Prefixed([]byte("tree"))),
	}
	// a query reads the project by the locked release, which is published
	w.SeedRelease(bookFrom, "v1.1.0", map[string]string{format.RulebookFile: "{}"})
	root := w.Seed("/proj", held)
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: "/tried",
		Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
		Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Unreleased == nil || got.Unreleased.Folder != "/tried" {
		t.Errorf("the check's unreleased_rulebook = %+v, want the folder", got.Unreleased)
	}
	// what the first line says: the project's folder, and a pin with a version
	if u := got.Unreleased; u == nil || u.Project != string(root) || u.FolderPin {
		t.Errorf("the check's first line is of %+v, want the project %s and no folder pin", u, root)
	}
	for _, f := range got.Findings {
		if f.Kind == model.GateUpgradeOwed || f.Kind == model.GateInstalledFileDiffers || f.Kind == model.GatePackageNotTaken {
			t.Errorf("a folder run compares with the release: %+v", f)
		}
	}
	t.Logf("not checked:\n%s\nfindings: %+v", placeRows(got), got.Findings)
	answer, err := coreapi.QueryProject(t.Context(), w.Ports(), string(root), pinFile, model.QueryAsk{}, ask)
	// this cache does not hold the release the project is read by
	if err == nil || !strings.Contains(err.Error(), "rulebook not fetched: release 1.1.0") || answer.Unreleased == nil {
		t.Errorf("a query of a folder: %+v, %v, want the release said as not fetched", answer, err)
	}
	status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(root), pinFile, coreapi.StatusAsk{Unreleased: "/tried",
		Engine: "v1.0.0", Files: ask.Files, Releases: ask.Releases, Readers: ask.Readers, Contracts: w.Ports().Schema})
	if status.Unreleased == nil {
		t.Error("the status says no folder was read")
	}
	t.Logf("status: %+v, %v", status, err)
	explained, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{"go.errors.1"}, ask)
	if err != nil || explained.Unreleased == nil {
		t.Errorf("explain of a folder's rule: %+v, %v", explained, err)
	}
	// CI is refused by each of the four, before the folder is asked: it is not
	// there, so a run that opened it would say so instead
	inCI := ask
	inCI.CI, inCI.Unreleased = true, "/absent"
	_, checkErr := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, inCI)
	_, explainErr := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{"go.errors.1"}, inCI)
	_, queryErr := coreapi.QueryProject(t.Context(), w.Ports(), string(root), pinFile, model.QueryAsk{}, inCI)
	_, statusErr := coreapi.StatusAt(t.Context(), w.Ports(), string(root), pinFile, coreapi.StatusAsk{Unreleased: "/absent", CI: true,
		Engine: "v1.0.0", Files: ask.Files, Releases: ask.Releases, Readers: ask.Readers, Contracts: w.Ports().Schema})
	for command, err := range map[string]error{"check": checkErr, "explain": explainErr, "query": queryErr, "status": statusErr} {
		if err == nil || !strings.Contains(err.Error(), "a CI run is not judged by one") {
			t.Errorf("%s in CI: err = %v, want the refusal", command, err)
		}
	}
	after := heldFiles(t, w, root)
	for name := range after {
		if _, was := held[name]; !was {
			t.Errorf("the run made %s", name)
		}
	}
	for name, text := range held {
		if after[name] != text && name != ".git" {
			t.Errorf("the run changed %s", name)
		}
	}
}

// TestATriedFolderShowsWhatItsNewRuleFinds: the project pins a release that
// lacks a rule and breaks it. A check against the release does not name the
// rule; a check of the folder, the same rulebook with that rule, names it with
// the file and ends on the finding.
//
// Risk: an author releases a rule believing a project keeps it. Planted: the
// rule taken out of the folder.
func TestATriedFolderShowsWhatItsNewRuleFinds(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	w.SeedAssets(realContractSchemas(t))
	readStandIns(w)
	w.Seed(releasesCache, nil)
	// the release's one rule is one gragas checks itself, so no plugin is asked
	doc := releasedBook(t)
	parentless(&doc)
	at := slices.IndexFunc(doc.Rules, func(r model.Rule) bool { return r.ID == "go.errors.1" })
	b := doc.Rules[at].Bindings[0]
	b.Tool, b.Key, b.Rung = "gragas", "link", 0
	for i := range doc.Rules {
		doc.Rules[i].Bindings = nil
	}
	doc.Rules[at].Bindings, doc.Rules[at].Scope, doc.Rules[at].Exemptions = []model.Binding{b}, nil, nil
	doc.Identity.Version = "1.0.0"
	bundle := releaseJSON(bookText(t, doc))
	release := map[string]string{format.RulebookFile: bundle}
	w.SeedRelease(bookFrom, "v1.0.0", release)
	w.CommitTip(bookFrom, "README.md", "a rulebook\n")
	if _, err := releasedRoot(t.Context(), w.Ports().Medium, bookFrom, "v1.0.0"); err != nil {
		t.Fatal(err)
	}
	w.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "gragas", "link"), rule("go.errors.2", "active", "gragas", "names"))))
	files := map[string]string{
		".git":              "gitdir: elsewhere\n",
		".gragas/pin.json":  onePin(`"name":"example","source":"`+bookFrom+`","version":"1.0.0"`, `"part:go"`),
		".gragas/lock.json": lockOfRelease("1.0.0", digest.Prefixed([]byte(bundle)), porttest.TreeSum(release)),
		"z.md":              "about zorbquux\n",
	}
	root := w.Seed("/proj", files)
	w.SeedRepo(root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: files}}})
	w.SeedOutside("/names", "zorbquux\n")
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", NamesFile: "/names",
		OpenHistory: func() (port.History, error) { return w.Ports().History, nil },
		Files:       coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
		Releases:    coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
		Readers:     coreapi.Readers{Words: coreapi.ShippedWords()}}
	check := func(folder string) model.ProjectCheck {
		asked := ask
		asked.Unreleased = folder
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, asked)
		if err != nil {
			t.Fatalf("check of %q: %v", folder, err)
		}
		return got
	}

	released := check("")
	if said := fmt.Sprint(released.Findings); strings.Contains(said, "go.errors.2") {
		t.Errorf("the check against the release names the new rule: %s", said)
	}
	got := check("/tried")
	named := slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
		return f.Kind == model.GateNames && f.Entity == "z.md:1" && strings.Contains(f.Msg, "go.errors.2")
	})
	if !named || got.Word() != model.Findings {
		t.Errorf("the check of the folder ends %q with %+v, want findings, with go.errors.2 at z.md:1\nreleased: %q\n%s", got.Word(), got.Findings, released.Word(), placeRows(got))
	}
}

// TestAFolderRunOpensOnlyThePinsPlugins: the folder ships a plugin under the
// name the lock has, and one the lock lacks. The pinned release's is opened
// where this machine approved it, and nothing of the folder's ever. The
// approval and the plugin are stand-ins.
//
// Risk: a folder somebody handed over decides what runs. Planted: the folder
// given to the bundles as the pin's source.
func TestAFolderRunOpensOnlyThePinsPlugins(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	module := ships["plugins/zed/1.0.0/plugin.wasm"]
	for name, c := range map[string]struct{ approved, changed, opens bool }{
		"approved": {approved: true, opens: true}, "not approved": {}, "the copy changed by one byte": {approved: true, changed: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := packageProjectWith(t, ships, zedRow(sum))
			e.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
			tried := projBook(goRules(rule("go.errors.1", "active", "task", "gate")))
			maps.Copy(tried, map[string]string{
				"plugins/zed/1.0.0/plugin.json": ships["plugins/zed/1.0.0/plugin.json"], "plugins/zed/1.0.0/plugin.wasm": "the folder's",
				"plugins/other/1.0.0/plugin.wasm": "the folder's",
				".gragas/lock.json":               lockOfRelease("9.0.0", digest.Prefixed([]byte("its own")), digest.Prefixed([]byte("its own"))),
			})
			e.Seed("/tried", tried)
			if c.approved {
				e.SeedApproval(model.Approval{Digest: model.Digest(sum), Ref: "zed@1.0.0"})
			}
			held := e.fetchCopy(t)
			if c.changed {
				copied := maps.Clone(e.book)
				copied["plugins/zed/1.0.0/plugin.wasm"] += "x"
				e.Seed(string(held), copied)
			}
			servedBy(e.World, e.root, "zed", "1.0.0", "zed")
			p := e.Ports()
			p.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
				Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
				Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
			})
			opens := &bundleOpens{Plugins: p.Plugins, trust: p.Trust}
			p.Plugins = coreapi.LockedPlugins{Plugins: opens, Bundles: p.Bundles, Trust: p.Trust}
			ask := e.ask
			ask.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: e.root}
			before, beforeErr := coreapi.ExplainProject(t.Context(), p, string(e.root), pinFile, []string{"go.errors.1"}, ask)
			opens.opened = nil
			ask.Unreleased = "/tried"

			_, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask)
			t.Logf("the check: %v, opened %q", err, opens.opened)
			if c.opens && (err != nil || len(opens.opened) == 0) {
				t.Errorf("the pin's approved plugin was not opened: %v", err)
			}
			if !c.opens && len(opens.opened) != 0 {
				t.Errorf("opened %d plugins, want none", len(opens.opened))
			}
			for _, got := range opens.opened {
				if got != module {
					t.Errorf("opened %q, want the pinned release's module", got)
				}
			}
			if _, err := coreapi.ExplainProject(t.Context(), p, string(e.root), pinFile, []string{"go.errors.1"}, ask); err != nil {
				t.Fatalf("explain of the folder: %v", err)
			}
			ask.Unreleased = ""
			after, afterErr := coreapi.ExplainProject(t.Context(), p, string(e.root), pinFile, []string{"go.errors.1"}, ask)
			if fmt.Sprint(afterErr) != fmt.Sprint(beforeErr) || !reflect.DeepEqual(after, before) {
				t.Errorf("a plain explain after a folder run: %+v, %v, want %+v, %v", after, afterErr, before, beforeErr)
			}
			t.Logf("plain explain: %+v, %v", after, afterErr)
		})
	}
}

// sumsOnly is a remote that sums a directory, and ends the test on any call
// that would ask a remote.
type sumsOnly struct {
	port.Remote
	sums port.Remote
}

func (r sumsOnly) SumFiles(ctx context.Context, dir model.Root) (model.TreeSum, error) {
	return r.sums.SumFiles(ctx, dir)
}

// TestAFolderRunAsksNoRemoteForAParent: the folder extends a rulebook the cache
// lacks. Check, explain and status ask no remote for it, or for anything else.
//
// Risk: a folder somebody handed over names what is fetched. Planted: the
// parent of the folder fetched as the pin's is.
func TestAFolderRunAsksNoRemoteForAParent(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	e := packageProjectWith(t, ships, zedRow(sum))
	e.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	e.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "task", "gate")), func(b *model.Book) {
		b.Identity.Kind = model.KindOverlay
		b.Identity.Extends = &model.Extends{Rulebook: "base", Version: "2.1.0", Source: "https://example.invalid/base",
			ContentHash: model.Digest(porttest.TreeSum(map[string]string{"a": "parent"}))}
	}))
	e.fetchCopy(t)
	// the parent is published and the cache lacks it
	e.SeedRelease("https://example.invalid/base", "v2.1.0", map[string]string{format.RulebookFile: "{}"})
	p := e.Ports()
	// a call of any of its methods ends the test
	p.Remote = struct{ port.Remote }{}
	ask := e.ask
	ask.Unreleased = "/tried"
	ask.Releases.Fetch = false

	got, checkErr := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask)
	explained, explainErr := coreapi.ExplainProject(t.Context(), p, string(e.root), pinFile, []string{"go.errors.1"}, ask)
	status, statusErr := coreapi.StatusAt(t.Context(), p, string(e.root), pinFile, coreapi.StatusAsk{Unreleased: "/tried",
		Engine: "v1.0.0", Files: ask.Files, Releases: ask.Releases, Readers: ask.Readers, Contracts: p.Schema})
	const unread = "its release could not be read here"
	if checkErr != nil || !strings.Contains(placeRows(got), unread) {
		t.Errorf("check: %v\n%s\nwant the parent said as not read", checkErr, placeRows(got))
	}
	if statusErr != nil || !strings.Contains(fmt.Sprint(status.NotChecked), unread) {
		t.Errorf("status: %v, %v, want the parent said as not read", statusErr, status.NotChecked)
	}
	if explainErr == nil || !strings.Contains(explainErr.Error(), "the parent base 2.1.0 is not in the releases cache") {
		t.Errorf("explain: %v, want the parent said as not in the cache", explainErr)
	}
	t.Logf("explain: %v %+v", explainErr, explained)
	// a query reads the project by the pinned release, so its cached copy is
	// summed: a read of this machine, and no other call is let through
	summing := p
	summing.Remote = sumsOnly{sums: e.Ports().Remote}
	settings := model.SettingNames()
	e.SeedStore(porttest.StoreSeed{Others: emptyTables, Selects: map[string]model.StoreRows{
		"SELECT " + strings.Join(settings, ", ") + " FROM rulebook": {Columns: settings},
		"select 1": {Columns: []string{"1"}, Rows: [][]any{{int64(1)}}},
		// the stand-in store derives no row from the folder's files
		"SELECT other_rulebook FROM rulebook_extends UNION ALL SELECT other_rulebook FROM rulebook_imports ORDER BY 1": {
			Columns: []string{"other_rulebook"}, Rows: [][]any{{"base"}}},
	}})
	summing.Store = e.Ports().Store
	narrowed := ask // query looks for the manifests that narrow the pin
	narrowed.Files.Manifest = ".gragas/manifest.json"
	answer, queryErr := coreapi.QueryProject(t.Context(), summing, string(e.root), pinFile, model.QueryAsk{SQL: "select 1"}, narrowed)
	if queryErr == nil || !strings.Contains(queryErr.Error(), "takes rules from base") {
		t.Errorf("query: %+v, %v, want the overlay refused with its parent not composed", answer, queryErr)
	}
}

// TestAFolderOnlyPluginIsSaidNotToBeInTheLock: a rule of the folder binds a
// tool that only a plugin of the folder reads. It is not opened, its row says
// the lock names no plugin for the tool, and no line to approve it is given.
//
// Risk: the folder's plugin runs, or the run asks a person to approve it.
// Planted: the row of a release's run kept.
func TestAFolderOnlyPluginIsSaidNotToBeInTheLock(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	e := packageProjectWith(t, ships, zedRow(sum))
	e.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	tried := projBook(goRules(rule("go.errors.1", "active", "other-lint", "k")))
	tried["plugins/other/1.0.0/plugin.json"] = strings.ReplaceAll(ships["plugins/zed/1.0.0/plugin.json"], "zed", "other")
	tried["plugins/other/1.0.0/plugin.wasm"] = "the folder's"
	e.Seed("/tried", tried)
	e.SeedApproval(model.Approval{Digest: model.Digest(sum), Ref: "zed@1.0.0"})
	e.fetchCopy(t)
	servedBy(e.World, e.root, "zed", "1.0.0", "zed")
	p := e.Ports()
	p.Bundles = coreapi.NewPinnedBundles(coreapi.PinnedSource{
		Own: &porttest.Bundles{}, Ports: p, Readers: func() (port.Readers, error) { return port.Readers{Medium: p.Medium, Remote: p.Remote}, nil },
		Cache: releasesCache, PinFile: pinFile, Lock: project.LockPath,
	})
	opens := &bundleOpens{Plugins: p.Plugins, trust: p.Trust}
	p.Plugins = coreapi.LockedPlugins{Plugins: opens, Bundles: p.Bundles, Trust: p.Trust}
	ask := e.ask
	ask.Plugins = coreapi.AuditPlugins{Plugins: p.Plugins, Bundles: p.Bundles, Root: e.root}
	ask.Unreleased = "/tried"

	got, err := coreapi.CheckProjectAt(t.Context(), p, string(e.root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	for _, module := range opens.opened {
		if module != ships["plugins/zed/1.0.0/plugin.wasm"] {
			t.Errorf("opened %q, want the pinned release's module", module)
		}
	}
	rows := placeRows(got)
	if !strings.Contains(rows, "other-lint: no plugin the project's lock names reads this tool") {
		t.Errorf("the rows do not say the lock names no plugin for the tool:\n%s", rows)
	}
	said := rows + fmt.Sprint(got.Findings)
	if strings.Contains(said, "plugin approve") || strings.Contains(said, "plugin add") {
		t.Errorf("the run says how to install or approve a plugin:\n%s", said)
	}
}

// TestAFolderRunsRefusalNamesTheFolder: each refusal of the rulebook a run read
// names the folder that was tried.
//
// Risk: a person mends the pinned rulebook, which the run never read.
// Planted: the words of a release's run kept.
func TestAFolderRunsRefusalNamesTheFolder(t *testing.T) {
	t.Parallel()
	one := rule("go.errors.1", "active", "task", "gate")
	for name, c := range map[string]struct {
		rules []model.Rule
		want  string
		yaml  bool
	}{
		"a finding":    {rules: goRules(one, one), want: "finding(s)"},
		"kept as YAML": {yaml: true, want: "write it as tables"},
		"no rule":      {want: "holds no rule"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ships, sum := shippedZed()
			e := packageProjectWith(t, ships, zedRow(sum))
			e.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
			files := projBook(c.rules)
			if c.yaml {
				files = map[string]string{"rulebook.yaml": "format: 3\n"}
			}
			e.Seed("/tried", files)
			e.fetchCopy(t)
			ask := e.ask
			ask.Unreleased = "/tried"
			_, err := coreapi.CheckProjectAt(t.Context(), e.Ports(), string(e.root), pinFile, ask)
			if err == nil {
				t.Fatal("the run is not refused")
			}
			said := err.Error()
			if !strings.Contains(said, "the rulebook folder /tried") || !strings.Contains(said, c.want) || strings.Contains(said, "the pin names") {
				t.Errorf("refused with %q, want the tried folder named and %q", said, c.want)
			}
		})
	}
}

// TestAFolderRunsAnswerSaysTheFolder: a query that answers over a folder kept
// as tables holds unreleased_rulebook in its document.
//
// Risk: a gate takes the answer for a release's. Planted: the field left out
// of an answer.
func TestAFolderRunsAnswerSaysTheFolder(t *testing.T) {
	t.Parallel()
	ships, sum := shippedZed()
	e := packageProjectWith(t, ships, zedRow(sum))
	e.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	root := e.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "task", "gate"))))
	e.fetchCopy(t)
	book := keptAsTables(t, e.World, root)
	mark, err := json.Marshal(map[string]any{"contract": 3, "name": book.Identity.Name, "version": book.Identity.Version})
	if err != nil {
		t.Fatal(err)
	}
	settings := model.SettingNames()
	seed := porttest.StoreSeed{Others: emptyTables, Selects: map[string]model.StoreRows{
		"SELECT " + strings.Join(settings, ", ") + " FROM rulebook": {Columns: settings},
		"select 1": {Columns: []string{"1"}, Rows: [][]any{{int64(1)}}},
	}}
	seed.HoldBook(string(mark)+"\n", format.LoadQueries(), book)
	e.SeedStore(seed)
	ask := e.ask
	ask.Files.Manifest = ".gragas/manifest.json"
	ask.Unreleased = "/tried"

	got, err := coreapi.QueryProject(t.Context(), e.Ports(), string(e.root), pinFile, model.QueryAsk{SQL: "select 1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if u := coreapi.QueryDocument(got).Unreleased; u == nil || u.Folder != "/tried" || len(got.Rows.Rows) != 1 {
		t.Errorf("unreleased_rulebook = %+v, rows %v, want the folder on an answer of one row", u, got.Rows.Rows)
	}
	// the facts' project was read by the pin's release, and the answer is not of it
	if u := got.Unreleased; got.LockedRead != "1.0.0" || got.Release != "" || u == nil || u.FolderPin || u.Project != string(e.root) {
		t.Errorf("locked read %q, release %q, unreleased %+v, want 1.0.0, none and no folder pin", got.LockedRead, got.Release, u)
	}
}

// TestAFolderPinsTriedQueryNamesNoRelease: a query that answers with
// --try-rulebook in a project whose pin names a folder names no release, which
// is what its listing takes for having read none.
//
// Risk: the listing says a release was held to the lock, and none was.
func TestAFolderPinsTriedQueryNamesNoRelease(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	held := projBook(goRules(rule("go.errors.1", "active", "task", "gate")))
	tried := w.Seed("/tried", held)
	root := w.Seed("/proj", map[string]string{
		".git":             "gitdir: elsewhere\n",
		".gragas/pin.json": onePin(`"name":"example","source":"book"`, `"part:go"`),
		// the folder the pin names, where a check looks for plugins
		"book/" + format.RulebookFile: held[format.RulebookFile],
	})
	book := keptAsTables(t, w, tried)
	mark, err := json.Marshal(map[string]any{"contract": 3, "name": book.Identity.Name, "version": book.Identity.Version})
	if err != nil {
		t.Fatal(err)
	}
	settings := model.SettingNames()
	seed := porttest.StoreSeed{Others: emptyTables, Selects: map[string]model.StoreRows{
		"SELECT " + strings.Join(settings, ", ") + " FROM rulebook": {Columns: settings},
		"select 1": {Columns: []string{"1"}, Rows: [][]any{{int64(1)}}},
	}}
	seed.HoldBook(string(mark)+"\n", format.LoadQueries(), book)
	w.SeedStore(seed)
	w.SeedRepo(root, porttest.Repo{}) // the check reads the history of the project
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: "/tried",
		Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json", Manifest: ".gragas/manifest.json"},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
		Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
	got, err := coreapi.QueryProject(t.Context(), w.Ports(), string(root), pinFile, model.QueryAsk{SQL: "select 1"}, ask)
	if err != nil {
		t.Fatal(err)
	}
	if got.Unreleased == nil || got.Release != "" || len(got.Rows.Rows) != 1 {
		t.Errorf("unreleased = %+v, release %q, rows %v, want the folder, no release and one row", got.Unreleased, got.Release, got.Rows.Rows)
	}
	if u := got.Unreleased; got.LockedRead != "" || u == nil || !u.FolderPin || u.Project != string(root) {
		t.Errorf("locked read %q, unreleased %+v, want none read and a folder pin", got.LockedRead, u)
	}
	checked, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	if u := checked.Unreleased; u == nil || !u.FolderPin || u.Project != string(root) {
		t.Errorf("the check's first line is of %+v, want the project %s and a folder pin", u, root)
	}
}

// TestAFolderRunsCheckOffersNoPluginToAdd: a check of a folder reads only the
// plugins the lock names, so a baseline file of a tool that has none is said as
// not counted, with no line that adds one.
//
// Risk: the run tells a person to change the lock for a folder that is tried.
func TestAFolderRunsCheckOffersNoPluginToAdd(t *testing.T) {
	t.Parallel()
	w := tableWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json", "v3/sources.schema.json")
	w.Seed("/tried", projBook(goRules(rule("go.errors.1", "active", "task", "lint"))))
	root := w.Seed("/proj", map[string]string{
		".git":              "gitdir: elsewhere\n",
		".gragas/pin.json":  onePin(`"name":"example","source":"`+bookFrom+`","version":"1.1.0"`, `"part:go"`),
		".gragas/lock.json": lockOfRelease("1.1.0", digest.Prefixed([]byte("bundle")), digest.Prefixed([]byte("tree"))),
		baselinesFile:       baselinesOf(baselineRow("b-1", 5, "2027-06-01") + "    tool_file: " + toolFile + "\n"),
		toolFile:            toolFileText,
		"Taskfile.yml":      taskfileWith,
	})
	ports := w.Ports()
	ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: "/tried",
		Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json", Baselines: baselinesFile},
		Releases: coreapi.Releases{Cache: releasesCache, Contracts: ports.Schema},
		Readers:  coreapi.Readers{Words: coreapi.ShippedWords()},
		Plugins: coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
			Root: root, Command: "check", Engine: "v1.0.0", Tree: ports.Tree, Writer: ports.Writer}}
	got, err := coreapi.CheckProjectAt(t.Context(), ports, string(root), pinFile, ask)
	if err != nil {
		t.Fatal(err)
	}
	all := fmt.Sprintf("%+v", got)
	if !strings.Contains(all, "its baseline file cannot be counted") || strings.Contains(all, "plugin add") {
		t.Errorf("want the file said as not counted and no line that adds a plugin, got:\n%s", all)
	}
}
