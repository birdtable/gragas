package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnOwnRulesIDThatTheReleaseHasIsFound. Risk: a line for the project's own
// rule is told to go, when it is the rule that needs another id.
func TestAnOwnRulesIDThatTheReleaseHasIsFound(t *testing.T) {
	t.Parallel()
	own := []model.Rule{{ID: "acme.errors.1", Own: true}}
	for name, c := range map[string]struct {
		rule model.Rule
		held model.RuleID
	}{
		"as an old id":     {rule: model.Rule{ID: "std.errors.2", Aliases: []model.RuleID{"acme.errors.1"}}, held: "std.errors.2"},
		"as its id":        {rule: model.Rule{ID: "acme.errors.1"}, held: "acme.errors.1"},
		"not by this rule": {rule: model.Rule{ID: "std.errors.2", Aliases: []model.RuleID{"std.errors.1"}}},
	} {
		_, held, taken := ownIDTaken(own, []model.Rule{c.rule})
		if taken != (c.held != "") || held != c.held {
			t.Errorf("%s: %q, %v", name, held, taken)
		}
	}
}

// TestAnUpgradeRefusesWhateverWouldNameAnotherRule: a comment in the code, a
// recorded old finding, a row of the checks file, a later rulebook's take or a
// package's line writes an id that the release moved to gives another rule.
// Risk: the upgrade moves what was said of one rule onto another.
func TestAnUpgradeRefusesWhateverWouldNameAnotherRule(t *testing.T) {
	t.Parallel()
	const old = "std.errors.9"
	rule := func(id model.RuleID, statement string, aliases ...model.RuleID) model.Rule {
		return model.Rule{ID: id, Statement: statement, Aliases: aliases, Books: []string{"second"}}
	}
	release := func(rules ...model.Rule) pinnedRelease {
		return pinnedRelease{whole: model.Whole(model.Book{Rules: rules})}
	}
	from := release(rule("std.errors.1", "a", old), rule("std.errors.2", "b"))
	to := release(rule("std.errors.1", "a"), rule("std.errors.2", "b", old))
	w := porttest.NewWorld(t)
	findings, err := recordBytes("b.jsonl", project.WeakerRecord{Findings: []model.BaselineRow{{Count: 1, Path: "a.go", Rule: old, Tool: "golangci-lint"}}})
	if err != nil {
		t.Fatal(err)
	}
	root := w.Seed("p", map[string]string{".gragas/b.jsonl": string(findings)})
	of := func(change func(*upgradeWrite)) error {
		pin := model.Pin{Rulebook: "globex", Source: "src", Version: "1.0.0"}
		u := upgradeWrite{seen: &weakerSeen{}, packages: []project.PackagePin{}}
		u.r = upgradeRead{p: w.Ports(), l: project.Loaded{Root: root, Folder: ".gragas", PinPath: ".gragas/pin.json", Pin: pin}}
		change(&u)
		return u.otherRuleStop(t.Context(), upgradeGot{from: from, to: to})
	}
	if err := of(func(*upgradeWrite) {}); err != nil {
		t.Fatalf("with nothing that names a rule: %v", err)
	}
	for want, change := range map[string]func(*upgradeWrite){
		"the comment on line 7 of a.go": func(u *upgradeWrite) {
			u.seen.comments.found = []audit.Counted{{File: "a.go", Line: 7, Text: "//nolint:errcheck // " + old + "."}}
		},
		"an old finding recorded in .gragas/b.jsonl": func(u *upgradeWrite) {
			u.r.ask.Files.Baselines = "b.jsonl"
		},
		"a row of the checks file": func(u *upgradeWrite) {
			u.r.l.Records.Checks = &model.HeldChecks{Checks: []model.HeldCheck{{Rule: old}}}
		},
		"the take on line 5": func(u *upgradeWrite) {
			u.r.several = &severalMove{}
			u.r.several.whole.Pin = model.Pin{Rulebook: "globex", More: []model.PinEntry{{Rulebook: "second", Take: []model.Take{{Rule: old, Line: 5}}}}}
			u.r.several.whole.PinPath = ".gragas/pin.json"
		},
		"the level on line 4 of lib/pin.json": func(u *upgradeWrite) {
			u.packages = []project.PackagePin{{Path: "lib/pin.json", Pin: model.Pin{Levels: []model.PinLevel{{For: "rule:" + old, Line: 4}}}}}
		},
	} {
		if err := of(change); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q named", err, want)
		}
	}
}

// TestAnUpgradeGoesOnWhereGitNeverTrackedAFile: a project with nothing tracked
// and no commit has no comment at a merge base; one whose index was emptied, or
// whose files git cannot list, may have.
//
// Risk: no new project can upgrade before its first commit, or an upgrade goes
// on past comments that nobody read.
func TestAnUpgradeGoesOnWhereGitNeverTrackedAFile(t *testing.T) {
	t.Parallel()
	files := map[string]string{"a.go": "package a //nolint\n"}
	lint := model.Rule{ID: "std.errors.1", Strength: model.Must, Status: model.Active,
		Bindings: []model.Binding{{Tool: "lint", Target: "source", Key: "a", Severity: "error", RunPoint: model.RunCommit}}}
	stop := func(repo porttest.Repo, git bool) error {
		w := porttest.NewWorld(t)
		root := w.Seed("p", files)
		w.SeedRepo(root, repo)
		var open func() (port.History, error)
		if git {
			open = func() (port.History, error) { return w.Ports().History, nil }
		}
		seen := commentsSeen(t.Context(), commentsRead{tree: w.Ports().Tree, root: root, day: "2026-12-30", say: func(s string) string { return s },
			open: open, rows: []Reader{{Tool: "lint", Directive: "nolint"}}, book: model.Book{Rules: []model.Rule{lint}}, units: []unit{{scope: project.Scope{Parts: []string{"std"}}}}})
		u := upgradeWrite{seen: &weakerSeen{comments: seen}, packages: []project.PackagePin{}}
		u.r = upgradeRead{p: w.Ports(), l: project.Loaded{Root: root, Folder: ".gragas", PinPath: ".gragas/pin.json"}}
		return u.otherRuleStop(t.Context(), upgradeGot{})
	}
	if err := stop(porttest.Repo{Index: map[string]string{}}, true); err != nil {
		t.Errorf("with nothing ever tracked: %v; want the upgrade to go on", err)
	}
	emptied := porttest.Repo{Index: map[string]string{}, Heads: map[string]porttest.Rev{"HEAD": {Files: files}}}
	if err := stop(emptied, true); err == nil || !strings.Contains(err.Error(), "git add") {
		t.Errorf("with the index emptied: %v; want the upgrade refused, naming git add", err)
	}
	if err := stop(porttest.Repo{Index: map[string]string{}}, false); err == nil || !strings.Contains(err.Error(), "git is not set up") {
		t.Errorf("with no git: %v; want the upgrade refused by it", err)
	}
}
