package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestCheckSaysWhichOwnerIsNewSinceTheMergeBase: what an owner is given is
// listed with what changed since the merge base, and a folder that is new or
// changed is a finding until it is on the base.
//
// Risk: a change that gives a whole folder an exception in the commit that
// uses it. Planted: the base's owners file never read.
func TestCheckSaysWhichOwnerIsNewSinceTheMergeBase(t *testing.T) {
	t.Parallel()
	const owners, given = basedOwners, "own/x.go"
	const was = ", was no folder at the merge base"
	for claim, c := range map[string]struct {
		at, base  string // base is the line's at at the merge base, "" for no owners file
		wasFile   bool   // the base holds a file where at is
		past      bool   // that file is past what one read hands back
		below     bool   // the base holds a file inside at
		link      bool   // the base holds a link where at is
		unread    bool   // the base's files cannot be listed
		says      string
		findings  int
		unchanged bool
	}{
		"the same file":        {at: given, base: given, unchanged: true},
		"a new file":           {at: given, says: ", new since the merge base"},
		"another file":         {at: given, base: "a.go", says: ", was a.go at the merge base"},
		"the same folder":      {at: "own", base: "own", below: true, unchanged: true},
		"a new folder":         {at: "own", says: ", new since the merge base", findings: 1},
		"a file, now a folder": {at: "own", base: "own", wasFile: true, says: was, findings: 1},
		"past the cap":         {at: "own", base: "own", wasFile: true, past: true, says: was, findings: 1},
		"a link, now a folder": {at: "own", base: "own", link: true, says: was, findings: 1},
		"nothing at the base":  {at: "own", base: "own", says: was, findings: 1},
		"the base not listed":  {at: "own", base: "own", below: true, unread: true},
		"a folder inside":      {at: "own", base: "a.go", says: ", was a.go at the merge base", findings: 1},
	} {
		t.Run(claim, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.go": "package p\n", given: "package p\n"}
			w, l, a := ownedWorld(t, files, given, c.at)
			base := map[string]string{"a.go": "package p\n"}
			if c.base != "" {
				base[owners] = `{"format":1,"owners":[{"at":"` + c.base + `","key":"k","rule":"go.errors.1"}]}` + "\n"
			}
			if c.wasFile {
				base[c.at] = "x\n"
			}
			if c.past {
				base[c.at] = strings.Repeat("x", 4<<20+1)
			}
			if c.below {
				base[c.at+"/x.go"] = "package p\n"
			}
			links := map[string]string{}
			if c.link {
				links[c.at] = "a.go"
			}
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base, Links: links}}})
			w.SeedOutside("/names", "zorbquux\n")
			a.OpenHistory = func() (port.History, error) {
				if c.unread {
					return baseUnlisted{w.Ports().History}, nil
				}
				return w.Ports().History, nil
			}
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var found int
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "is a folder") {
					found++
				}
			}
			said := strings.Join(got.Given, "\n")
			if len(got.Given) != 1 || !strings.HasSuffix(said, "given to "+c.at+c.says) || found != c.findings {
				t.Fatalf("given %q, findings %+v, not checked %+v", got.Given, got.Findings, got.NotChecked)
			}
			said = fmt.Sprint(got.NotChecked)
			if strings.Contains(said, "whether an owner is new or changed") != c.unread {
				t.Fatalf("not checked %+v", got.NotChecked)
			}
		})
	}
}

const basedOwners = ".gragas/owners.json"

// ownedWorld is a project of files whose owners file gives the entry k of
// go.errors.1 the place at, with an exception for the file given, and a check
// of it that compares with the merge base of origin/main.
func ownedWorld(t *testing.T, files map[string]string, given, at string) (projWorld, project.Loaded, coreapi.ProjectAsk) {
	t.Helper()
	w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
	l.Records.Owners = &model.ProjectOwners{Format: 1, Owners: []model.PlacedOwner{{Rule: "go.errors.1", Key: "k", At: at}}}
	book := releaseBook(testedAt("0.1.0"), "k")
	book["language/go/rules/errors.yaml"] = strings.Replace(book["language/go/rules/errors.yaml"], "severity: error,",
		"severity: error, owner: {what: the client, place: folder, per: repository},", 1)
	w.Seed("/book", book)
	p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
	p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
	p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
	p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
	p.Facts.Needs = []string{plugin.FeatureEntryExcept}
	off, severity := false, plugin.Severity("error")
	p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &severity,
			Except: []plugin.Except{{Files: []string{given}, On: &off}}}}}, nil
	}
	a.Files.Owners, a.BaseRef = basedOwners, "origin/main"
	return w, l, a
}

// baseUnlisted is a history whose merge base's files cannot be listed.
type baseUnlisted struct{ port.History }

func (u baseUnlisted) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if rev == "c0" {
		return nil, errors.New("git failed")
	}
	return u.History.Files(ctx, root, rev)
}

// TestAListedNameInARefusedFileOfTheMergeBaseIsHiddenBeforeItIsQuoted: a file
// of the merge base that is refused is said with its place and its fault, and a
// listed name in the word it quotes is hidden, behind an escape too.
// Risk: the word is quoted before it is masked.
func TestAListedNameInARefusedFileOfTheMergeBaseIsHiddenBeforeItIsQuoted(t *testing.T) {
	t.Parallel()
	const word = `"x\u000bzorb\\quux"`
	for file, base := range map[string]string{
		basedLayout: `{"format":1,"sets":[],` + word + `:1}`,
		basedChecks: `{"checks":[{"command":"sh run.sh","rule":"go.errors.1","wired":{"file":` + word + `}}],"format":1}`,
		basedOwners: `{"format":1,"owners":[],` + word + `:1}`,
	} {
		t.Run(file, func(t *testing.T) {
			t.Parallel()
			files := map[string]string{"a.go": "package p\n", "own/x.go": "package p\n"}
			w, l, a := ownedWorld(t, files, "own/x.go", "own/x.go")
			a.Files.Layout, a.Files.Checks = basedLayout, basedChecks
			w.SeedRepo(l.Root, porttest.Repo{Index: files,
				Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "c1"},
				Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{file: base + "\n"}}}})
			w.SeedOutside("/names", `^zorb\\quux$`+"\n")
			a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var said []string
			for _, n := range got.NotChecked {
				if strings.Contains(n.Msg, "since the merge base was not checked: ") {
					said = append(said, n.Msg)
				}
			}
			if len(said) != 1 || !strings.Contains(said[0], file+" at the merge base") || !strings.Contains(said[0], "<name>") || strings.Contains(said[0], "quux") {
				t.Errorf("not checked %q", said)
			}
		})
	}
}
