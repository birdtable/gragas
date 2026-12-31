package coreapi_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// severalSetUp is the project of two rulebooks set up, and its files.
func severalSetUp(t *testing.T, w *porttest.World, root model.Root, f coreapi.ProjectInit) map[string]string {
	t.Helper()
	if done := newProjectInit(t, w, root, f, true).Apply(t.Context(), ""); done.Word != model.Done {
		t.Fatalf("init ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
	}
	files := gitDir()
	for _, path := range []string{".gragas/pin.json", ".gragas/lock.json", ".gragas/history.jsonl"} {
		files[path] = mustFile(t, w, root, path)
	}
	w.SeedRepo(root, porttest.Repo{})
	w.SeedOutside("/names", "zorbquux\n")
	return files
}

// secondOwnsTheSetting is twoRulebooks with the second's rule of errorlint its
// own, saying something else and setting the same value.
func secondOwnsTheSetting(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	return twoRulebooksOf(t, func(_ int, tree map[string]string) map[string]string { return tree }, func(b *model.Book) {
		b.Rules[3].Statement += " Apart."
	})
}

// severalAsk is what check of a project of several is asked.
func severalAsk(w *porttest.World) coreapi.ProjectAsk {
	a := asked()
	a.Readers = coreapi.Readers{Words: coreapi.ShippedWords()}
	a.Files.Lock = ".gragas/lock.json"
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema}
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	return a
}

// TestCheckHoldsTheWaitingRowsOfEachRulebookToTheBase: a row of the lock that
// holds a rule of a later rulebook off is a finding where no run of gragas
// wrote it: the rulebook added or moved since the merge base, or unchanged.
// Risk: a rule is turned off by a row written by hand beside the move.
func TestCheckHoldsTheWaitingRowsOfEachRulebookToTheBase(t *testing.T) {
	t.Parallel()
	const none = "no run of gragas writes one for a rulebook added or moved since the merge base"
	const moved = "a rule written with no rulebook's name"
	for name, c := range map[string]struct {
		base func(l *model.LockRecord)
		says string
		bare bool // no wait written by hand
		// unread: the base names a release this machine does not hold, so
		// the row is held to nothing and check says so
		unread bool
	}{
		"a second added": {base: func(l *model.LockRecord) {
			l.Rulebooks = l.Rulebooks[:1]
			l.Rulebooks[0].Source = "" // a lock of one rulebook names no source
		}, says: none},
		"a second moved, unread":    {base: func(l *model.LockRecord) { l.Rulebooks[1].Version = "0.9.0" }, unread: true},
		"a second unchanged":        {base: func(*model.LockRecord) {}, says: "the lock at the merge base, of the same release, does not"},
		"the two changed places":    {base: func(l *model.LockRecord) { slices.Reverse(l.Rulebooks) }, says: moved, bare: true},
		"changed places and a wait": {base: func(l *model.LockRecord) { slices.Reverse(l.Rulebooks) }, says: moved},
		"the first one gone": {base: func(l *model.LockRecord) {
			l.Rulebooks = []model.LockRulebook{{Release: "gone", Version: "1.0.0"}, l.Rulebooks[0]}
			l.Rulebooks[0].Fingerprint = l.Rulebooks[1].Fingerprint
		}, says: moved, bare: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := secondOwnsTheSetting(t)
			f.Parts = []string{"base", "std"}
			files := severalSetUp(t, w, root, f)
			lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(files[".gragas/lock.json"]))
			if err != nil {
				t.Fatal(err)
			}
			base := lock
			base.Rulebooks = slices.Clone(lock.Rulebooks)
			c.base(&base)
			rule := followedBook(t).Rules[3]
			b := rule.Bindings[0]
			lock.Waits = []model.LockWait{{Rule: "second:" + rule.ID, Tool: b.Tool, Target: b.Target, Key: b.Key,
				Waiting: model.LockSetting{Severity: model.SeverityError, Value: b.Value}, Held: &model.LockSetting{Severity: model.SeverityOff}, Since: "2026-01-01"}}
			if c.bare {
				lock.Waits = nil
			}
			now, err := project.WriteLockRecord(lock)
			if err != nil {
				t.Fatal(err)
			}
			atBase, err := project.WriteLockRecord(base)
			if err != nil {
				t.Fatal(err)
			}
			files[".gragas/lock.json"] = string(now)
			w.Seed(string(root), files)
			w.SeedRepo(root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{".gragas/lock.json": string(atBase)}}}})
			a := severalAsk(w)
			a.BaseRef = "origin/main"
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			if c.unread {
				if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool {
					return strings.Contains(n.Msg, "rows of the rules that wait hold was not held")
				}) {
					t.Errorf("not checked: %+v", got.NotChecked)
				}
				return
			}
			if found := ofKind(got, model.GateLockChanged); !slices.ContainsFunc(found, func(f model.GateFinding) bool { return strings.Contains(f.Msg, c.says) }) {
				t.Errorf("findings %+v, want one that says %q; not checked: %+v", found, c.says, got.NotChecked)
			}
		})
	}
}

// TestThePublishersOfEachRulebookAreHeldToItsOwnEntry: check and status hold
// each release's checks to the publishers its entry names, and init given a
// publisher alone writes it to the entry whose release has the check.
// Risk: a right yes reads as missing, or one rulebook's yes hides that
// another's was never given.
func TestThePublishersOfEachRulebookAreHeldToItsOwnEntry(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		first, second string // the publisher of each release's check
		taken         bool   // the second entry loses its yes
		yes           string
		refused       string
	}{
		"each yes in its entry":        {first: "@oak", second: "birch"},
		"a later yes missing":          {first: "@oak", second: "@oak", taken: true, yes: "@oak"},
		"a later publisher missing":    {first: "@oak", second: "birch", taken: true, yes: "birch"},
		"a publisher of neither check": {first: "@oak", second: "birch", taken: true, yes: "@yew", refused: "no check of a release named is by @yew"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			checks := []bookCheck{{name: "no-loops", publisher: c.first, text: "a"}, {name: "no-dots", publisher: c.second, text: "b"}}
			w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string { return withChecks(t, tree, checks[i]) })
			f.Publishers = slices.Compact([]string{c.first, c.second})
			files := severalSetUp(t, w, root, f)
			if c.taken {
				pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
				if err != nil {
					t.Fatal(err)
				}
				pin.More[0].Publishers = nil
				text, err := project.RewritePin([]byte(files[".gragas/pin.json"]), pin)
				if err != nil {
					t.Fatal(err)
				}
				files[".gragas/pin.json"] = string(text)
				w.Seed(string(root), files)
			}
			a := severalAsk(w)
			look := func() (found, warned []string) {
				got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
				if err != nil {
					t.Fatal(err)
				}
				for _, f := range ofKind(got, model.GateCheckPublisher) {
					found = append(found, f.Msg)
				}
				status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", coreapi.StatusAsk{Engine: "v1.0.0",
					Files: a.Files, Readers: a.Readers, Releases: a.Releases, Contracts: w.Ports().Schema})
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range status.Warnings {
					if s.Kind == model.WarnPublisher {
						warned = append(warned, s.Msg)
					}
				}
				return found, warned
			}
			found, warned := look()
			if !c.taken {
				if len(found)+len(warned) != 0 {
					t.Errorf("check finds %q and status warns %q; want neither", found, warned)
				}
				// a yes given twice ends as with one rulebook
				if out := yesIn(w, root, 1, "/names", c.second).Apply(t.Context(), ""); out.Word != model.Done {
					t.Errorf("the yes given twice ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
				}
				return
			}
			want := "of second has the check no-dots by " + c.second
			if len(found) != 1 || !strings.Contains(found[0], want) || len(warned) != 1 || !strings.Contains(warned[0], want) {
				t.Errorf("check finds %q and status warns %q; want one each saying %q", found, warned, want)
			}
			out := yesIn(w, root, 1, "/names", c.yes).Apply(t.Context(), "")
			if c.refused != "" {
				if out.Word != model.Refused || !strings.Contains(said(out.Refusal), c.refused) {
					t.Errorf("the yes ends %s: %s; want refused with %q", out.Word, said(out.Refusal), c.refused)
				}
				return
			}
			if out.Word != model.Done {
				t.Fatalf("the yes ends %s: %+v, %v", out.Word, out.Refusal, out.Cause)
			}
			if found, warned := look(); len(found)+len(warned) != 0 {
				t.Errorf("after the yes check finds %q and status warns %q", found, warned)
			}
		})
	}
}

// TestCheckHoldsEachRulebooksInstalledBuildToItsOwnEntry: a file changed in
// the installed package of a later rulebook is a finding, as one of the
// first's is. Risk: a rule file of a later rulebook is edited by hand and the
// check passes.
func TestCheckHoldsEachRulebooksInstalledBuildToItsOwnEntry(t *testing.T) {
	t.Parallel()
	pkg := []string{"@example/rulebook", "@example/second"}
	manifest := func(i int) string {
		return "{\"name\":\"" + pkg[i] + "\",\"version\":\"" + []string{"0.9.0", "1.0.0"}[i] + "\"}\n"
	}
	var books [2]string
	w, root, f := twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		books[i] = tree["rulebook.json"]
		tree["package.json"] = manifest(i)
		return tree
	})
	files := severalSetUp(t, w, root, f)
	for i, name := range pkg {
		files["node_modules/"+name+"/package.json"] = manifest(i)
		files["node_modules/"+name+"/rulebook.json"] = books[i]
	}
	a := severalAsk(w)
	ports := w.Ports()
	a.Plugins = coreapi.AuditPlugins{Plugins: ports.Plugins, Steps: ports.Steps, Sandbox: ports.Sandbox, FileJournal: ports.FileJournal, Clock: ports.Clock,
		Root: root, Command: "check", Engine: "v0.0.0-test"}
	from := "node_modules"
	pl := servedBy(w, root, "b-lint", "1.0.0", "lint-b")
	pl.Facts.ResolveFrom = &from
	pl.Facts.Locate = &plugin.Locate{Npm: &plugin.LocateNpm{Manifest: "package.json", Name: "/name", Version: "/version"}}
	check := func() []model.GateFinding {
		t.Helper()
		w.Seed("repo", files)
		got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
		if err != nil {
			t.Fatal(err)
		}
		return ofKind(got, model.GateInstalledFileDiffers)
	}
	if got := check(); len(got) != 0 {
		t.Fatalf("findings = %+v, want none of two clean installs", got)
	}
	for i, name := range pkg {
		changed := "node_modules/" + name + "/package.json"
		files[changed] = " " + manifest(i)
		if got := check(); len(got) != 1 || got[0].File != changed {
			t.Errorf("findings = %+v, want one at %s", got, changed)
		}
		files[changed] = manifest(i)
	}
}

// TestEveryRulebookOfAPinIsHeldToItsListAndLock: a later rulebook's release
// that its source withdraws, a rulebook its list archives and a lock behind
// its pin are each said by check and by status, naming the rulebook. Risk:
// only the first rulebook's list and lock are read.
func TestEveryRulebookOfAPinIsHeldToItsListAndLock(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		list          string
		behind        bool
		kind          model.GateKind
		warns         model.StatusWarningKind
		found, warned string
	}{
		"withdrawn": {list: listOf100, kind: model.GateWithdrawn, warns: model.WarnWithdrawn,
			found: "the rulebook second: ", warned: "the rulebook second: release 1.0.0 is withdrawn"},
		"archived": {list: "format: 1\nwithdrawn: []\narchived:\n  successor: https://example.com/next.git\n  date: 2026-11-21\n",
			kind: model.GateArchived, found: "second"},
		"past its lock": {behind: true, kind: model.GateUpgradeOwed,
			found: "the rulebook second: the lock holds release 1.0.0"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooks(t)
			files := severalSetUp(t, w, root, f)
			if c.list != "" {
				w.CommitTip(secondFrom, "withdrawn.json", jsonLine(c.list))
			}
			if c.behind {
				pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
				if err != nil {
					t.Fatal(err)
				}
				pin.More[0].Version = "1.1.0"
				text, err := project.RewritePin([]byte(files[".gragas/pin.json"]), pin)
				if err != nil {
					t.Fatal(err)
				}
				files[".gragas/pin.json"] = string(text)
			}
			w.Seed("repo", files)
			a := severalAsk(w)
			a.Files.State, a.WithdrawnDays = stateFile, 7
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			if found := ofKind(got, c.kind); len(found) != 1 || !strings.Contains(found[0].Msg, c.found) {
				t.Errorf("findings = %+v, want one saying %q", found, c.found)
			}
			if c.warned == "" {
				return
			}
			status, err := coreapi.StatusAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", coreapi.StatusAsk{Engine: "v1.0.0",
				Files: a.Files, Readers: a.Readers, Releases: a.Releases, Contracts: w.Ports().Schema, WithdrawnDays: 7})
			if err != nil {
				t.Fatal(err)
			}
			var warned []string
			for _, s := range status.Warnings {
				if s.Kind == c.warns {
					warned = append(warned, s.Msg)
				}
			}
			if len(warned) != 1 || !strings.Contains(warned[0], c.warned) {
				t.Errorf("status warns %q, want one saying %q", warned, c.warned)
			}
		})
	}
}

// TestCheckHoldsEachRulebooksCopyAndTagToItsOwnLockEntry: a later rulebook's
// tag that names another commit is a row of check naming the rulebook, and a
// lock that holds another digest for a file of its release than the copy has
// is not ready. Risk: only the first rulebook's copy and tag are held to the
// lock.
func TestCheckHoldsEachRulebooksCopyAndTagToItsOwnLockEntry(t *testing.T) {
	t.Parallel()
	for name, edited := range map[string]bool{"a moved tag": false, "a file the lock holds otherwise": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooks(t)
			files := severalSetUp(t, w, root, f)
			now := strings.Repeat("c", 40)
			if edited {
				files[".gragas/lock.json"] = lockWith(t, files[".gragas/lock.json"], func(l *model.LockRecord) {
					l.Rulebooks[1].Files[0].Digest = digest.Prefixed([]byte("{}\n"))
				})
			} else {
				w.SeedTag(secondFrom, "v1.0.0", now, porttest.TagMessage("second", "1.0.0", f.More[0].ContentHash))
			}
			w.Seed("repo", files)
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", severalAsk(w))
			if edited {
				want := "the cached release 1.0.0 of second is not held to the lock"
				if !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), want) {
					t.Fatalf("err = %v, want not ready saying %q", err, want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := "warning: the rulebook second: the tag for 1.0.0 moved"
			if rows := notCheckedWith(got, want); len(rows) != 1 || !strings.Contains(rows[0].Msg, now) {
				t.Errorf("not checked = %+v, want one row saying %q and %s", got.NotChecked, want, now)
			}
		})
	}
}

// TestAFolderIsNotTriedOverSeveralRulebooks: --try-rulebook over a pin of
// several is refused by every command that takes it, naming the rulebooks.
// Risk: the folder stands for the first and the others are read beside it, or
// not at all.
func TestAFolderIsNotTriedOverSeveralRulebooks(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooks(t)
	root = w.Seed("proj", severalSetUp(t, w, root, f))
	ask := severalAsk(w)
	ask.Unreleased = "/tried"
	_, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), pinFile, ask)
	var no *project.NotReady
	if !errors.As(err, &no) || !strings.Contains(no.Why, "lists the rulebooks "+f.Rulebook+", second, and --try-rulebook") {
		t.Errorf("a folder tried over two rulebooks: %v", err)
	}
}

// TestSinceNamesTheRulebookWhoseReleaseIsNotHeld: of a ref whose pin names a
// release of a later rulebook that is not in the cache, the refusal names that
// rulebook and version. Risk: the reader is told the first one is missing.
func TestSinceNamesTheRulebookWhoseReleaseIsNotHeld(t *testing.T) {
	t.Parallel()
	w, root, f := secondOwnsTheSetting(t)
	f.Parts = []string{"base", "std"}
	files := severalSetUp(t, w, root, f)
	lock, err := project.ReadLockRecord(".gragas/lock.json", []byte(files[".gragas/lock.json"]))
	if err != nil {
		t.Fatal(err)
	}
	lock.Rulebooks = slices.Clone(lock.Rulebooks)
	lock.Rulebooks[1].Version, lock.Rulebooks[1].Fingerprint = "0.8.0", lock.Rulebooks[0].Fingerprint
	then, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
	if err != nil {
		t.Fatal(err)
	}
	pin.More[0].Version = "0.8.0"
	pinned, err := project.RenderPin(pin)
	if err != nil {
		t.Fatal(err)
	}
	w.Seed(string(root), files)
	w.SeedRepo(root, porttest.Repo{Index: files, Bases: map[[2]string]string{{"old", "old"}: "c0"},
		Heads: map[string]porttest.Rev{"old": {Commit: "c0", Files: map[string]string{".gragas/pin.json": string(pinned), ".gragas/lock.json": string(then)}}}})
	a := severalAsk(w)
	a.Since = "old"
	_, err = coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	if err == nil || !strings.Contains(err.Error(), "release 0.8.0 of second") {
		t.Errorf("err = %v, want the second's release named as not held", err)
	}
}

// twoRulebooksWithATask is secondOwnsTheSetting with std.errors.4 of each
// rulebook held by the task lint, which check reads with no plugin.
func twoRulebooksWithATask(t *testing.T) (*porttest.World, model.Root, coreapi.ProjectInit) {
	t.Helper()
	held := func(b *model.Book) {
		b.Rules = slices.Clone(b.Rules)
		bound := b.Rules[3].Bindings[0]
		bound.Tool, bound.Key = "task", "lint"
		b.Rules[3].Bindings = []model.Binding{bound}
	}
	first := followedBook(t)
	held(&first)
	return twoRulebooksOf(t, func(i int, tree map[string]string) map[string]string {
		if i == 0 {
			tree, _ = parentRelease(bookText(t, first))
		}
		return tree
	}, held, func(b *model.Book) { b.Rules[3].Statement += " Apart." })
}

// TestAPackagesTakeHoldsTheRuleOfTheRulebookItNames: in a project of two
// rulebooks a package's take line written as a bare id holds the first's rule
// in the package, and one written <book>:<id> the second's, while the other
// rulebook's rule of that id stays not taken there, as both stay at the root.
// Where only the second has a take, the first's rules stay taken everywhere.
// Risk: a package's line is dropped, holds the rule of the wrong rulebook, is
// refused, or switches the first rulebook off.
func TestAPackagesTakeHoldsTheRuleOfTheRulebookItNames(t *testing.T) {
	t.Parallel()
	const tasks, without = "Taskfile.yml", "version: '3'\ntasks:\n  other:\n    cmds: ['true']\n"
	for name, c := range map[string]struct {
		rule     string
		firstAll bool     // the first entry has no take
		held     []string // each finding, as its rule and the file of its fix
	}{
		"the first's":  {rule: "std.errors.4", held: []string{"std.errors.4 svc/" + tasks}},
		"the second's": {rule: "second:std.errors.4", held: []string{"second:std.errors.4 svc/" + tasks}},
		"the second's, which alone has a take": {rule: "second:std.errors.4", firstAll: true,
			held: []string{"second:std.errors.4 svc/" + tasks, "std.errors.4 " + tasks, "std.errors.4 svc/" + tasks}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := twoRulebooksWithATask(t)
			f.Parts = []string{"base", "std"}
			files := severalSetUp(t, w, root, f)
			pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
			if err != nil {
				t.Fatal(err)
			}
			// each entry takes another rule, so neither rule of the task is taken
			pin.Take, pin.More[0].Take = []model.Take{{Rule: "std.errors.2"}}, []model.Take{{Rule: "std.errors.2"}}
			if c.firstAll {
				pin.Take = nil
			}
			text, err := project.RewritePin([]byte(files[".gragas/pin.json"]), pin)
			if err != nil {
				t.Fatal(err)
			}
			files[".gragas/pin.json"] = string(text)
			files[tasks], files["svc/"+tasks] = without, without
			files["svc/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [std]\n")
			files["svc/.gragas/pin.json"] = `{"format": 1, "take": [{"rule": "` + c.rule + `"}]}` + "\n"
			w.Seed(string(root), files)
			// check finds a package's folder by git's index
			w.SeedRepo(root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}})
			a := severalAsk(w)
			a.Readers, a.Files.Manifest = readersBoth(), ".gragas/manifest.json"
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
			if err != nil {
				t.Fatal(err)
			}
			var held []string
			for _, f := range ofKind(got, model.GateToolConfig) {
				file := tasks
				if strings.Contains(f.Fix, "svc/"+tasks) {
					file = "svc/" + tasks
				}
				held = append(held, string(f.Rule)+" "+file)
			}
			slices.Sort(held)
			if !slices.Equal(held, c.held) {
				t.Errorf("held = %q, want %q; %+v; not checked: %+v", held, c.held, ofKind(got, model.GateToolConfig), got.NotChecked)
			}
		})
	}
}

// TestAPackagesTakeOfAWrongFormSaysTheRightOne: a package's take line that
// names the first rulebook's rule with the rulebook's name is told the form to
// write, as a skip is. Risk: it is told only that the release holds no such
// rule.
func TestAPackagesTakeOfAWrongFormSaysTheRightOne(t *testing.T) {
	t.Parallel()
	w, root, f := twoRulebooksWithATask(t)
	f.Parts = []string{"base", "std"}
	files := severalSetUp(t, w, root, f)
	pin, err := project.ParsePin(w.Ports().FileNames, ".gragas/pin.json", []byte(files[".gragas/pin.json"]))
	if err != nil {
		t.Fatal(err)
	}
	pin.Take = []model.Take{{Rule: "std.errors.2"}}
	text, err := project.RewritePin([]byte(files[".gragas/pin.json"]), pin)
	if err != nil {
		t.Fatal(err)
	}
	files[".gragas/pin.json"] = string(text)
	files["svc/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [std]\n")
	files["svc/.gragas/pin.json"] = `{"format": 1, "take": [{"rule": "fixture-parent:std.errors.4"}]}` + "\n"
	w.Seed(string(root), files)
	w.SeedRepo(root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "", {"HEAD", "HEAD"}: "head"}})
	a := severalAsk(w)
	a.Readers, a.Files.Manifest = readersBoth(), ".gragas/manifest.json"
	got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatal(err)
	}
	found := ofKind(got, model.GateOrphanedWaiver)
	if len(found) != 1 || found[0].Fix != "write it std.errors.4 in svc/.gragas/pin.json" {
		t.Errorf("orphaned = %+v, want one that says to write it std.errors.4", found)
	}
}
