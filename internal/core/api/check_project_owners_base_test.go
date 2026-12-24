package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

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
	const owners, given = ".gragas/owners.json", "own/x.go"
	line := func(at string) []model.PlacedOwner {
		return []model.PlacedOwner{{Rule: "go.errors.1", Key: "k", At: at}}
	}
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
			off := false
			files := map[string]string{"a.go": "package p\n", given: "package p\n"}
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
			l.Records.Owners = &model.ProjectOwners{Format: 1, Owners: line(c.at)}
			book := releaseBook(testedAt("0.1.0"), "k")
			book["language/go/rules/errors.yaml"] = strings.Replace(book["language/go/rules/errors.yaml"], "severity: error,",
				"severity: error, owner: {what: the client, place: folder, per: repository},", 1)
			w.Seed("/book", book)
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			severity := plugin.Severity("error")
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &severity,
					Except: []plugin.Except{{Files: []string{given}, On: &off}}}}}, nil
			}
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
			a.Files.Owners = owners
			a.BaseRef = "origin/main"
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

// baseUnlisted is a history whose merge base's files cannot be listed.
type baseUnlisted struct{ port.History }

func (u baseUnlisted) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if rev == "c0" {
		return nil, errors.New("git failed")
	}
	return u.History.Files(ctx, root, rev)
}
