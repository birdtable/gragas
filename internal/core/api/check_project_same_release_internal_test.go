package coreapi

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// baseOfWork and headOfWork are the commits of a branch and of its merge base.
const (
	baseOfWork = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	headOfWork = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

// followed is the pin and the lock of a project that follows release 1.0.0.
func followed() (model.Pin, model.LockRecord) {
	sum := porttest.TreeSum(lookingFiles("one\n"))
	d := digest.Prefixed([]byte("one"))
	return model.Pin{Rulebook: "example", Source: lookingFrom, Tags: []string{"part:go"}, Version: "1.0.0"},
		model.LockRecord{
			Rulebooks: []model.LockRulebook{{
				Release:     "example",
				Version:     "1.0.0",
				Commit:      strings.Repeat("c", 40),
				Fingerprint: sum,
				Package:     "vendor/rules",
				Files:       []model.LockFile{{Path: "rules.json", Digest: d}},
				Plugins:     []model.LockPlugin{{Name: "one", Version: "1.0.0", Digest: d}},
			}},
			Tools: []model.LockFile{{Path: "tools/a", Digest: d}},
		}
}

// followedFiles is the pin's and the lock's file, edited by edit, nil for none.
func followedFiles(t *testing.T, edit func(*model.Pin, *model.LockRecord)) map[string]string {
	t.Helper()
	pin, lock := followed()
	if edit != nil {
		edit(&pin, &lock)
	}
	pinned, err := project.RenderPin(pin)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{projectPinPath: string(pinned), projectLockPath: string(locked)}
}

// sameNow is sameReleaseAtBase in a project of files, with the history repo.
func sameNow(t *testing.T, files map[string]string, repo porttest.Repo, ask ProjectAsk) bool {
	t.Helper()
	w := porttest.NewWorld(t)
	seeded := maps.Clone(files)
	seeded[".git"] = "gitdir: elsewhere\n"
	root := w.Seed("/work/project", seeded)
	w.SeedRepo(root, repo)
	p := w.Ports()
	l, err := project.LoadPin(p.Tree, p.FileNames, string(root), projectPinPath)
	if err != nil {
		t.Fatal(err)
	}
	if ask.OpenHistory == nil {
		ask.OpenHistory = func() (port.History, error) { return p.History, nil }
	}
	return sameReleaseAtBase(t.Context(), p, l, ask)
}

// workFrom is a branch whose merge base with origin/main holds at.
func workFrom(at porttest.Rev) porttest.Repo {
	at.Commit = baseOfWork
	return porttest.Repo{Revs: []porttest.Rev{at},
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: baseOfWork, {"HEAD", "HEAD"}: headOfWork}}
}

// askedOfMain is an ask that names the base ref.
func askedOfMain() ProjectAsk { return ProjectAsk{BaseRef: "origin/main"} }

// TestAChangedPinOrLockIsNotTheBasesRelease: the release is the merge base's
// only where the pin and the lock both say the same of it; the files written
// into the project, and what the pin says beside its release, are no part of it.
//
// Risk: a change to the lock alone opens the road on which the source is not
// asked. Planted: the lock compared by its version and fingerprint alone;
// Written not taken out.
func TestAChangedPinOrLockIsNotTheBasesRelease(t *testing.T) {
	t.Parallel()
	other := digest.Prefixed([]byte("two"))
	for name, c := range map[string]struct {
		edit func(*model.Pin, *model.LockRecord)
		same bool
	}{
		"nothing": {nil, true},
		"the files written": {func(_ *model.Pin, l *model.LockRecord) {
			l.Written = []model.WrittenFile{{Path: "a.md", Digest: model.Digest(other), Plugin: "one"}}
		}, true},
		"the pin's tags":     {func(p *model.Pin, _ *model.LockRecord) { p.Tags = []string{"part:go", "part:web"} }, true},
		"the pin's rulebook": {func(p *model.Pin, _ *model.LockRecord) { p.Rulebook = "another" }, false},
		"the pin's source":   {func(p *model.Pin, _ *model.LockRecord) { p.Source += "-two" }, false},
		"the pin's version":  {func(p *model.Pin, _ *model.LockRecord) { p.Version = "1.0.1" }, false},
		"the lock's release": {func(_ *model.Pin, l *model.LockRecord) { l.Head().Release = "another" }, false},
		"the lock's version": {func(_ *model.Pin, l *model.LockRecord) { l.Head().Version = "1.0.1" }, false},
		"the lock's commit":  {func(_ *model.Pin, l *model.LockRecord) { l.Head().Commit = strings.Repeat("d", 40) }, false},
		"the lock's hash": {func(_ *model.Pin, l *model.LockRecord) {
			l.Head().Fingerprint = porttest.TreeSum(lookingFiles("two\n"))
		}, false},
		"the package's place":   {func(_ *model.Pin, l *model.LockRecord) { l.Head().Package = "vendor/other" }, false},
		"a file of the release": {func(_ *model.Pin, l *model.LockRecord) { l.First().Files[0].Digest = other }, false},
		"a tool":                {func(_ *model.Pin, l *model.LockRecord) { l.Tools[0].Digest = other }, false},
		"a plugin":              {func(_ *model.Pin, l *model.LockRecord) { l.First().Plugins[0].Digest = other }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			base := workFrom(porttest.Rev{Files: followedFiles(t, nil)})
			if got := sameNow(t, followedFiles(t, c.edit), base, askedOfMain()); got != c.same {
				t.Errorf("with %s changed the release is the base's = %t; want %t", name, got, c.same)
			}
		})
	}
}

// TestNoBaseIsNotTheSameRelease: where the pin and the lock cannot be compared
// with a merge base's, the release is not the base's, though the files are the
// same everywhere they can be read.
//
// Risk: a shallow clone, or a base ref set to HEAD, opens the road on which the
// source is not asked. Planted: the look at HEAD taken out.
func TestNoBaseIsNotTheSameRelease(t *testing.T) {
	t.Parallel()
	files := followedFiles(t, nil)
	without := func(gone string) map[string]string {
		out := followedFiles(t, nil)
		delete(out, gone)
		return out
	}
	whole := porttest.Rev{Files: files}
	bases := func(base string) porttest.Repo {
		r := workFrom(whole)
		r.Bases[[2]string{"origin/main", "HEAD"}] = base
		return r
	}
	head := bases(headOfWork)
	head.Revs = append(head.Revs, porttest.Rev{Commit: headOfWork, Files: files})
	many := workFrom(whole)
	many.Many = map[[2]string][]string{{"origin/main", "HEAD"}: {baseOfWork, strings.Repeat("e", 40)}}
	linked := func(at string) porttest.Repo {
		return workFrom(porttest.Rev{Files: without(at), Links: map[string]string{at: "elsewhere.json"}})
	}
	unread := followedFiles(t, nil)
	unread[projectLockPath] = "{}\n"
	notHeld := followedFiles(t, nil)
	notHeld[projectPinPath] = strings.Replace(notHeld[projectPinPath], "{", `{"content_hash": "t2:aa",`, 1)
	for name, c := range map[string]struct {
		files map[string]string
		repo  porttest.Repo
		ask   ProjectAsk
	}{
		"no base ref":               {files, workFrom(whole), ProjectAsk{}},
		"no commit in common":       {files, bases(""), askedOfMain()},
		"more than one":             {files, many, askedOfMain()},
		"the base is HEAD":          {files, head, askedOfMain()},
		"no pin at the base":        {files, workFrom(porttest.Rev{Files: without(projectPinPath)}), askedOfMain()},
		"a pin refused at the base": {files, workFrom(porttest.Rev{Files: notHeld}), askedOfMain()},
		"no lock at the base":       {files, workFrom(porttest.Rev{Files: without(projectLockPath)}), askedOfMain()},
		"the pin a link there":      {files, linked(projectPinPath), askedOfMain()},
		"the lock a link there":     {files, linked(projectLockPath), askedOfMain()},
		"no lock now":               {without(projectLockPath), workFrom(whole), askedOfMain()},
		"no lock on either side":    {without(projectLockPath), workFrom(porttest.Rev{Files: without(projectLockPath)}), askedOfMain()},
		"the same lock, not a lock": {unread, workFrom(porttest.Rev{Files: unread}), askedOfMain()},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if sameNow(t, c.files, c.repo, c.ask) {
				t.Errorf("with %s the release is the base's; want it not known", name)
			}
		})
	}
}

// TestAPinRewrittenOnLoadIsNotTheBasesRelease: with the pin moved and the lock
// left, the load of the lock's release answers the pin as the lock has it, which
// is the merge base's. That project is not the base's release, and neither is one
// whose rulebook a load has opened: only LoadPin's answer holds the pin's file.
//
// Risk: a moved pin opens the road on which the source is not asked. Planted:
// the look at Rulebook and Bumped taken out.
// TestALaterEntryMovedIsNotTheBasesRelease: each entry of a pin of several is
// compared, not the first alone. Risk: a later rulebook is read from another
// source and its tag is not asked.
func TestALaterEntryMovedIsNotTheBasesRelease(t *testing.T) {
	t.Parallel()
	two := func(source string) func(*model.Pin, *model.LockRecord) {
		return func(p *model.Pin, _ *model.LockRecord) {
			p.More = []model.PinEntry{{Rulebook: "second", Source: source, Version: "1.0.0"}}
		}
	}
	base := workFrom(porttest.Rev{Files: followedFiles(t, two(lookingFrom+"-second"))})
	if !sameNow(t, followedFiles(t, two(lookingFrom+"-second")), base, askedOfMain()) {
		t.Error("the same two entries are not the base's releases")
	}
	if sameNow(t, followedFiles(t, two(lookingFrom+"-other")), base, askedOfMain()) {
		t.Error("with the second entry's source changed the releases are the base's")
	}
}

func TestAPinRewrittenOnLoadIsNotTheBasesRelease(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	files := followedFiles(t, nil)
	files[".git"] = "gitdir: elsewhere\n"
	root := w.Seed("/work/project", files)
	w.SeedRepo(root, workFrom(porttest.Rev{Files: followedFiles(t, nil)}))
	p := w.Ports()
	ask := askedOfMain()
	ask.OpenHistory = func() (port.History, error) { return p.History, nil }
	l, err := project.LoadPin(p.Tree, p.FileNames, string(root), projectPinPath)
	if err != nil {
		t.Fatal(err)
	}
	if !sameReleaseAtBase(t.Context(), p, l, ask) {
		t.Fatal("the project as LoadPin answers it is not the base's release, so the rows below show nothing")
	}
	for name, load := range map[string]func(*project.Loaded){
		"the pin moved and the lock left": func(l *project.Loaded) { l.Bumped = "1.0.1" },
		"a rulebook opened":               func(l *project.Loaded) { l.Rulebook = "/cache/release" },
	} {
		loaded := l
		load(&loaded)
		if sameReleaseAtBase(t.Context(), p, loaded, ask) {
			t.Errorf("%s: the release is the base's; want it not known", name)
		}
	}
}
