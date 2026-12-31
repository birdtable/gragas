package root

import (
	"errors"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// folderGone is a tree in which the folder gone does not open, for why.
type folderGone struct {
	port.Tree
	gone string
	why  error
}

func (f folderGone) Open(dir string) (model.Root, error) {
	if dir == f.gone {
		return "", f.why
	}
	return f.Tree.Open(dir)
}

// stepped is an error with a way on of more than one step, each of which holds
// the folder of the test.
type stepped struct{}

func (stepped) Error() string { return "no room at /disk/zorblax for it" }

func (stepped) Steps() []string { return []string{"make room at /disk/zorblax", "run this again"} }

// onceUnread is an owned reader whose read number at fails, and no other.
type onceUnread struct {
	port.Owned
	at   int
	read *int
}

func (o onceUnread) ReadOwned(path string) ([]byte, error) {
	*o.read++
	if *o.read == o.at {
		return nil, errors.New("input/output error")
	}
	return o.Owned.ReadOwned(path)
}

// unreadFrom is an owned reader whose reads fail from number at on.
type unreadFrom struct {
	port.Owned
	at   int
	read *int
}

func (o unreadFrom) ReadOwned(path string) ([]byte, error) {
	*o.read++
	if *o.read >= o.at {
		return nil, errors.New("input/output error")
	}
	return o.Owned.ReadOwned(path)
}

// TestAReleaseThatCannotBeWrittenHidesAListedName: a folder of releases that is
// not there, does not open or is held, a release that is written already and a
// write that fails part way each say their words one by one, so a line of the
// list that is one part of a folder and no more hides it, in the ending and in
// the error under it, and the sentence stands.
//
// Risk: the folder of a private project read from the line a failed run ends
// on. Planted: each ending, and the error, asked for whole.
func TestAReleaseThatCannotBeWrittenHidesAListedName(t *testing.T) {
	t.Parallel()
	const typed = "/out/zorblax"
	for name, c := range map[string]struct {
		args  []string
		plant func(*testing.T, *typedRun)
		code  int
		says  []string
	}{
		"a folder that is not there": {[]string{"--releases", typed}, func(_ *testing.T, r *typedRun) {
			r.p.World.Tree = folderGone{r.p.World.Tree, typed, fs.ErrNotExist}
		}, exit.Refused,
			[]string{"the folder /out/<name> does not exist", "make the folder the releases are written in"}},
		"a folder that does not open": {[]string{"--releases", typed}, func(_ *testing.T, r *typedRun) {
			r.p.World.Tree = folderGone{r.p.World.Tree, typed, fs.ErrPermission}
		}, exit.Failed, []string{"the proof could not be run: open /out/<name>: permission denied"}},
		"a folder another run holds": {[]string{"--releases", typed, "--apply"}, func(_ *testing.T, r *typedRun) {
			r.sc.out.HoldLock(typedRoot, model.RootLock, clock)
		}, exit.Busy, []string{"the folder /out/<name> is busy", "let it finish, then run this again"}},
		"a release that is there": {[]string{"--releases", typed, "--apply"}, func(t *testing.T, r *typedRun) {
			t.Helper()
			if err := r.p.World.Writer.Replace(typedRoot, "1.2.0/a", []byte("a\n")); err != nil {
				t.Fatal(err)
			}
		}, exit.Refused, []string{"the release 1.2.0 is written already in /out/<name>", "a release folder is written once"}},
		"records that cannot be written": {[]string{"--releases", typed, "--apply"}, func(_ *testing.T, r *typedRun) {
			r.sc.out.WriteFails("history.jsonl", stepped{})
		}, exit.Failed, []string{"the folder is written and the records are not: run ", "no room at /disk/<name> for it", "the line to type holds a listed name", "gragas release --help"}},
	} {
		for _, mode := range [][]string{nil, {"--json"}} {
			t.Run(strings.Join(append([]string{name}, mode...), " "), func(t *testing.T) {
				t.Parallel()
				r := releasing(t, typed, append(append([]string{"release"}, c.args...), mode...)...)
				c.plant(t, r)
				names := filepath.Join(testenv.TempDir(t), "names")
				r.sc.out.SeedOutside(names, "^zorblax$\n")
				r.p.Config.NamesFile = names
				code := r.run()
				all := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(r.told() + sayOf(r.journalProcess) + r.out.String())
				if code != c.code || strings.Contains(all, "zorblax") {
					t.Errorf("exit %d, want %d, or the name is said:\n%s", code, c.code, all)
				}
				for _, s := range c.says {
					if !strings.Contains(all, s) {
						t.Errorf("%q is not said:\n%s", s, all)
					}
				}
			})
		}
	}
}

// TestARefusedReleaseHidesAListedChecker: a release refused for a checker's
// code says the checker's name, and one whose checker is on the names list is
// refused for that, with no name said. Risk: a private checker read from the
// refusal.
func TestARefusedReleaseHidesAListedChecker(t *testing.T) {
	t.Parallel()
	const checker = "wrapcheck-plugin"
	for list, says := range map[string]string{"^" + checker + "$\n": "a name on the names list stands in what the release would write", "elsewhere\n": "checker " + checker + ": "} {
		r := releasing(t, "/out/a", "release", "--releases", "/out/a")
		// a tables rulebook ships the built code, so the file is planted there
		r.sc.out.Seed("/built/"+checker, map[string]string{"built.js": "built\n", "a\nb.go": "package a\n"})
		r.sc.out.Seed("/built", map[string]string{checker + "/built.js": "built\n", checker + "/a\nb.go": "package a\n"})
		names := filepath.Join(testenv.TempDir(t), "names")
		r.sc.out.SeedOutside(names, list)
		r.p.Config.NamesFile = names
		code := r.run()
		if told := r.told() + r.out.String(); code != exit.Refused || !strings.Contains(told, says) || strings.Contains(told, checker) != strings.Contains(says, checker) {
			t.Errorf("under %q: exit %d:\n%s", list, code, told)
		}
	}
}

// TestAWaiversLineToTypeIsNotGivenWithANameThatQuotingSplits: a dry run of a
// change whose reason holds a listed name the shell's quoting splits gives no
// line to type and says why. Risk: a line that says the name the plan above it
// hides. Planted: the line alone asked for, and not its words.
func TestAWaiversLineToTypeIsNotGivenWithANameThatQuotingSplits(t *testing.T) {
	t.Parallel()
	for list, given := range map[string]bool{"zor'blax\n": false, "elsewhere\n": true} {
		j := waiveIn(t, "Ask zor'blax first.")
		before := len(j.told())
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, list)
		j.p.Config.NamesFile = names
		code := j.run()
		told := j.told()[before:]
		if code != exit.Declined || strings.Contains(told, "gragas waive std.errors.2") != given || strings.Contains(told, "blax") != given ||
			strings.Contains(told, "holds a name on the names list and is not given") == given {
			t.Errorf("under %q: exit %d, want a line to type: %v, or the reason:\n%s", list, code, given, told)
		}
	}
}

// waiveIn is a dry run of a waiver, with reason, in a project whose release
// was fetched.
func waiveIn(t *testing.T, reason string) *journalProcess {
	t.Helper()
	j, _ := releasedInit(t, nil, "--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0", "--tags", "part:base", "--apply")
	if code := j.run(); code != exit.Done {
		t.Fatalf("init ends %d\n%s", code, j.told())
	}
	j.sc.out.Seed(".", map[string]string{".git": "gitdir: x\n", pinPath: j.file(pinPath), ".gragas/lock.json": j.file(".gragas/lock.json")})
	j.p.Args = []string{"waive", "std.errors.2", "--path", "internal/legacy", "--reason", reason,
		"--waiver-owner", "team-a", "--expiry", "2027-12-31"}
	return j
}

// TestARefusedReleaseHidesItsRulebookFromAWaiver: a waiver over a release whose
// hash is another, and over a copy that changed, says the rulebook's name as
// the names list lets it be said, in why and in the way on.
// Risk: the line under a waiver's plan names a private rulebook. Planted: each
// refusal as it was made.
func TestARefusedReleaseHidesItsRulebookFromAWaiver(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		plant func(*testing.T, *porttest.World)
		says  []string
	}{
		"another hash": {plant: func(_ *testing.T, w *porttest.World) {
			w.SeedTag(lineFrom, "v1.0.0", strings.Repeat("ab", 20), porttest.TagMessage("demo", "1.0.0", "t2:"+strings.Repeat("0", 64)))
		}, says: []string{"ask the maintainer of <name> whether release 1.0.0 was changed"}},
		"a copy that changed": {plant: func(t *testing.T, w *porttest.World) {
			t.Helper()
			held, err := w.Ports().Medium.Held(t.Context(), lineFrom, "1.0.0")
			if err != nil {
				t.Fatal(err)
			}
			w.Seed(string(held.Root), map[string]string{"planted.yaml": "x: 1\n"})
		}, says: []string{"the cached release 1.0.0 of <name> is not held to the lock", "gragas fetch --apply"}},
	} {
		j := waiveIn(t, "Old code.")
		before := len(j.told())
		c.plant(t, j.sc.out)
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, "^demo$\n")
		j.p.Config.NamesFile = names
		code := j.run()
		told := j.told()[before:]
		if code != exit.Refused || strings.Contains(told, "of demo ") {
			t.Errorf("%s: exit %d:\n%s", name, code, told)
		}
		for _, want := range c.says {
			if !strings.Contains(told, want) {
				t.Errorf("%s: does not say %q:\n%s", name, want, told)
			}
		}
	}
}

// TestAListThatFailsToReadIsNotSaidAsANameFound: whichever one read of the
// names list fails, a dry run whose line holds no listed name never says that
// it holds one. Risk: a person looks for a name that is not there. Planted: the
// error of the line's own question dropped, for a rule, a waiver and a release,
// and a release's report left out with no word of why.
func TestAListThatFailsToReadIsNotSaidAsANameFound(t *testing.T) {
	t.Parallel()
	for name, of := range map[string]func(*testing.T) *journalProcess{
		"a release": func(t *testing.T) *journalProcess {
			t.Helper()
			return releasing(t, "/out/a", "release", "--releases", "/out/a").journalProcess
		},
		"a rule": func(t *testing.T) *journalProcess {
			t.Helper()
			return ruleStoreRun(t, "new", "--concern", "go.style", "--strength", "should", "--statement", "Name returns.")
		},
		"a waiver": func(t *testing.T) *journalProcess { t.Helper(); return waiveIn(t, "Old code.") },
	} {
		failed := 0
		for at := 1; ; at++ {
			j := of(t)
			before, read := len(j.told()), 0
			names := filepath.Join(testenv.TempDir(t), "names")
			j.sc.out.SeedOutside(names, "elsewhere\n")
			j.p.Config.NamesFile = names
			j.p.World.Owned = onceUnread{j.p.World.Owned, at, &read}
			code := j.run()
			told := j.told()[before:]
			if strings.Contains(told, "holds a name on the names list") {
				t.Errorf("%s, read %d of the list fails: exit %d:\n%s", name, at, code, told)
			}
			if read < at {
				break
			}
			whole := strings.Contains(told, "base.errors.1: A new rule is added.") && strings.Contains(told, "--releases /out/a --apply")
			if name == "a release" && !whole && !strings.Contains(told, "the names file could not be read") {
				t.Errorf("%s, read %d of the list fails: exit %d, and what is left out has no reason:\n%s", name, at, code, told)
			}
			failed++
		}
		if failed < 2 {
			t.Errorf("control: %s reads the list %d times", name, failed)
		}
	}
}

// TestAReleasesEndingGivesHelpForALineToTypeAndKeepsAdvice: a release's ending
// whose line to type holds a listed name gives the command's help in its place,
// and one whose next or steps are advice keeps them with the name hidden.
//
// Risk: a plugin approve line with <name> in it, which no shell runs as meant.
// Planted: each line of the ending hidden word by word.
func TestAReleasesEndingGivesHelpForALineToTypeAndKeepsAdvice(t *testing.T) {
	t.Parallel()
	unapproved := &coreapi.UnapprovedPlugin{Ref: model.PluginRef{Name: "zorbquux", Version: "1.0.0"}, Err: errors.New("no approval")}
	for what, tc := range map[string]struct {
		end         func(*session)
		says, never string
	}{
		"a plugin's line to type": {func(s *session) { s.releaseFailed(unapproved) }, "gragas --help", "plugin approve"},
		"a busy folder's advice":  {func(s *session) { s.releaseFailed(coreapi.ErrFolderBusy) }, "<name>", "--help"},
		"a refusal's steps": {func(s *session) {
			s.reported(s.apart(ending{word: model.Refused, what: "no", steps: []string{"ask zorbquux", "let it be"}, prose: true}))
		}, "ask <name>", "--help"},
		"steps to type": {func(s *session) {
			s.reported(s.apart(ending{word: model.Failed, what: "no", steps: []string{"mkdir zorbquux", "gragas release"}}))
		}, "gragas --help", "mkdir"},
	} {
		j := newJournal(t, nil, "check")
		names := filepath.Join(testenv.TempDir(t), "names")
		j.sc.out.SeedOutside(names, "zorbquux\nfinish\n")
		j.p.Config.NamesFile = names
		tc.end(&session{p: j.p})
		if got := j.sc.output(); !strings.Contains(got, tc.says) || strings.Contains(got, tc.never) || strings.Contains(got, "zorbquux") {
			t.Errorf("%s:\n%s", what, got)
		}
	}
}

// TestAReleaseWhoseNamesListCannotBeReadDoesNotSayAChangeMayBeMade: with
// --apply, a list that fails from any read of it on before the folder is written
// ends the run with nothing written, and the ending does not say a change may
// have been made.
//
// Risk: a person looks for a half-made release that was never begun.
func TestAReleaseWhoseNamesListCannotBeReadDoesNotSayAChangeMayBeMade(t *testing.T) {
	t.Parallel()
	unwritten := 0
	for at := 1; ; at++ {
		r := releasing(t, "/out/a", "release", "--releases", "/out/a", "--apply")
		names, read := filepath.Join(testenv.TempDir(t), "names"), 0
		r.sc.out.SeedOutside(names, "elsewhere\n")
		r.p.Config.NamesFile = names
		r.p.World.Owned = unreadFrom{r.p.World.Owned, at, &read}
		r.run()
		if read < at {
			break
		}
		made, err := r.p.World.Tree.List(typedRoot, "", model.Every)
		if err != nil {
			t.Fatal(err)
		}
		if len(made) == 0 {
			unwritten++
			if told := r.told() + r.out.String(); strings.Contains(told, "may have been made") {
				t.Errorf("the list fails from read %d:\n%s", at, told)
			}
		}
	}
	if unwritten == 0 {
		t.Error("control: no read of the list stops the release")
	}
}

// TestAReleaseThatIsNotPlannedDoesNotSayAChangeMayBeMade: with --apply and a
// list that cannot be read, a release that ends before its folder's write
// begins says the list alone; one that ends in the write says too that a change
// may have been made.
//
// Risk: a person looks for a half-made release that was never begun, or misses
// one that was.
func TestAReleaseThatIsNotPlannedDoesNotSayAChangeMayBeMade(t *testing.T) {
	t.Parallel()
	planted := func(r *typedRun, at string) {
		if err := r.p.World.Writer.Replace(typedRoot, at, []byte("a\n")); err != nil {
			r.t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		spoil func(r *typedRun)
		from  int // the read of the list that fails first
		may   bool
	}{
		"no plan": {func(r *typedRun) {
			if err := r.p.World.Writer.Replace(r.root, "rulebook.yaml", []byte("x: 1\n")); err != nil {
				r.t.Fatal(err)
			}
		}, 2, false},
		"a folder that is not there":   {func(r *typedRun) { r.p.World.Tree = folderGone{r.p.World.Tree, "/out/a", fs.ErrNotExist} }, 3, false},
		"a folder that is held":        {func(r *typedRun) { r.sc.out.HoldLock(typedRoot, model.RootLock, clock) }, 3, false},
		"a release that is there":      {func(r *typedRun) { planted(r, "1.2.0/a") }, 3, false},
		"a write that fails":           {func(r *typedRun) { r.sc.out.WriteFails("1.2.0/"+rulebookFile, errors.New("no room")) }, 3, true},
		"records that are not planned": {func(*typedRun) {}, 3, true},
	} {
		r := releasing(t, "/out/a", "release", "--releases", "/out/a", "--apply")
		names, read := filepath.Join(testenv.TempDir(t), "names"), 0
		r.sc.out.SeedOutside(names, "elsewhere\n")
		r.p.Config.NamesFile = names
		r.p.World.Owned = unreadFrom{r.p.World.Owned, c.from, &read}
		c.spoil(r)
		code := r.run()
		told := r.told() + r.out.String()
		if code == exit.Done || !strings.Contains(told, "the names file could not be read") || strings.Contains(told, "may have been made") != c.may {
			t.Errorf("%s: exit %d, want that a change may have been made: %v\n%s", name, code, c.may, told)
		}
	}
}
