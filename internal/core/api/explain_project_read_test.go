package coreapi_test

import (
	"context"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPathIsReadFromTheWorkingFolderNotTheRoot: in a/, `explain x.go` asks
// for a/x.go, which the rules scoped to a hold, a file not written yet answers
// for the place it would be in, and a path that leaves the project is none.
// Risk: a path stat'd under the repository's root, so a typed name answers for
// another file or none.
func TestAPathIsReadFromTheWorkingFolderNotTheRoot(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"a/x.go": "package a\n", "b/y.go": "package b\n"})
	rows := []project.IndexRow{{ID: "a.rule.1", Scope: []string{"a"}}, {ID: "b.rule.1", Scope: []string{"b"}}}
	for _, tc := range []struct {
		name, here, asked string
		want              string
		found             bool
	}{
		{"a name below the folder is read from it", "a", "x.go", "a.rule.1", true},
		{"a dotted name is read from the folder", "a", "./x.go", "a.rule.1", true},
		{"a sibling is reached through the parent", "a", "../b/y.go", "b.rule.1", true},
		{"from the root a name is the root's", "", "a/x.go", "a.rule.1", true},
		{"a name not written yet answers for its place", "a", "y.go", "a.rule.1", true},
		{"a path above the root is none", "a", "../../x.go", "", false},
		{"a path out of the root and back in is none", "", "../repo/a/x.go", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, found, err := coreapi.RowsAt(w.Ports(), root, tc.here, []string{"a", "b"}, rows, tc.asked)
			if err != nil || found != tc.found || (tc.found && (len(got) != 1 || got[0].ID != tc.want)) {
				t.Errorf("from %q, asking %q: rows %v, found %v, err %v; want %q, found %v", tc.here, tc.asked, got, found, err, tc.want, tc.found)
			}
		})
	}
}

// TestAChangedPluginChangesTheKeyOfAConfigSet: the key a tool's config is kept
// under names the plugins installed, by version, so an upgraded plugin rereads.
// Risk: a key of the files alone, which serves the entries an older plugin read.
func TestAChangedPluginChangesTheKeyOfAConfigSet(t *testing.T) {
	t.Parallel()
	w, a, _ := auditWorld(t, someEntry, nil)
	before, err := coreapi.PluginsInstalled(context.Background(), a)
	if err != nil || before == "" {
		t.Fatalf("installed = %q, %v, want the plugin named", before, err)
	}
	upgraded := porttest.NewStandinPlugin()
	upgraded.Facts.Tool = "ast-grep"
	w.PluginsOf().Install(string(a.Root), model.PluginRef{Name: "ast-grep", Version: "1.1.0"}, upgraded)
	after, err := coreapi.PluginsInstalled(context.Background(), a)
	if err != nil || after == before {
		t.Errorf("installed = %q, %v after another version, want it to differ from %q", after, err, before)
	}
	if none, err := coreapi.PluginsInstalled(context.Background(), coreapi.AuditPlugins{}); err != nil || none != "" {
		t.Errorf("installed with no root = %q, %v, want none", none, err)
	}
}

// TestAPathNoPartCoversAnswersNoRulesAndIsFound: c/z.go lies under no part of
// the pin, so no rule applies and the path is still a known subject.
// Risk: an unknown-subject refusal where the answer is an empty list.
func TestAPathNoPartCoversAnswersNoRulesAndIsFound(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"a/x.go": "package a\n", "c/z.go": "package c\n"})
	rows := []project.IndexRow{{ID: "a.rule.1", Scope: []string{"a"}}}
	got, found, err := coreapi.RowsAt(w.Ports(), root, "", []string{"a", "b"}, rows, "c/z.go")
	if err != nil || !found || len(got) != 0 {
		t.Errorf("rows %v, found %v, err %v; want none, found, no error", got, found, err)
	}
}

// TestAPathAnswerSaysHowEachRuleIsHeld: a rule a tool holds names the tool and
// its keys, grouped by tool; a rule no tool holds has no holder.
// Risk: a rule no tool holds left out, or one tool listed once a key.
func TestAPathAnswerSaysHowEachRuleIsHeld(t *testing.T) {
	t.Parallel()
	got := coreapi.PathRules([]project.IndexRow{
		{ID: "a.rule.1", Statement: "s1", Standing: "active", Entries: []string{"eslint:no-var", "eslint:eqeqeq", "ruff:E1"}},
		{ID: "a.rule.2", Statement: "s2", Standing: "proposed"},
	})
	if len(got) != 2 {
		t.Fatalf("rules = %v, want 2", got)
	}
	h := got[0].HeldBy
	if len(h) != 2 || h[0].Tool != "eslint" || len(h[0].Keys) != 2 || h[1].Tool != "ruff" || h[1].Keys[0] != "E1" {
		t.Errorf("held by = %v, want eslint with two keys then ruff", h)
	}
	if got[1].HeldBy == nil || len(got[1].HeldBy) != 0 || got[1].Status != "proposed" {
		t.Errorf("unheld rule = %+v, want an empty non-nil held_by", got[1])
	}
}

// TestAFileAnswersTheSameBeforeAndAfterItIsWritten: x.go under a, scoped by a
// file glob or exempted by the folder's own glob, answers the same unwritten
// and written; a name typed with a trailing slash is a folder of that name.
// Risk: an unwritten path tried as a folder too, so the answer flips on write.
func TestAFileAnswersTheSameBeforeAndAfterItIsWritten(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"gen/old.go": "package gen\n", "gen/sub/old.go": "package sub\n", "gen/sub/.gragas/manifest.json": jsonLine("format: 1\nparts: [gen]\nname: sub\n")})
	rows := []project.IndexRow{
		{ID: "gen.go.1", Scope: []string{"**/*.go"}},
		{ID: "gen.1", Scope: []string{"gen"}},
		{ID: "gen.sub.1", Scope: []string{"gen/sub"}},
		{ID: "gen.free.1", Scope: []string{"**/*.go"}, Exemptions: []project.IndexExemption{{Paths: []string{"gen/sub"}}}},
	}
	ids := func(asked string) string {
		got, found, err := coreapi.RowsAt(w.Ports(), root, "", []string{"gen"}, rows, asked)
		if err != nil || !found {
			t.Fatalf("%s: found %v, err %v", asked, found, err)
		}
		var s string
		for _, r := range got {
			s += r.ID + " "
		}
		return s
	}
	if before, after := ids("gen/sub/new.go"), ids("gen/sub/old.go"); before != after {
		t.Errorf("unwritten answers %q, written %q", before, after)
	}
	if got := ids("gen/new.go"); got != "gen.go.1 gen.1 gen.free.1 " {
		t.Errorf("gen/new.go answers %q: a file glob and a folder glob both reach it", got)
	}
	if got := ids("gen/sub/new.go"); got != "gen.go.1 gen.sub.1 " {
		t.Errorf("gen/sub/new.go answers %q: gen.free.1 is exempt there by its folder", got)
	}
	if file, dir := ids("gen/sub"), ids("gen/sub/"); file != dir {
		t.Errorf("a folder without the slash answers %q, with it %q", file, dir)
	}
}

// TestAPathUnderAPartReturnsARuleAToolHoldsAndOneNoToolHolds: a path read
// through the pin's part and the rules' scopes answers both rules, the held
// one with its tool and keys, the other with none.
// Risk: the path read and the holders checked apart, each right alone.
func TestAPathUnderAPartReturnsARuleAToolHoldsAndOneNoToolHolds(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	root := w.Seed("/repo", map[string]string{"a/x.go": "package a\n"})
	rows := []project.IndexRow{
		{ID: "a.held.1", Standing: "active", Scope: []string{"a"}, Entries: []string{"eslint:no-var"}},
		{ID: "a.free.1", Standing: "proposed", Scope: []string{"a"}},
		{ID: "a.other.1", Standing: "active", Scope: []string{"b"}, Entries: []string{"eslint:x"}},
	}
	got, found, err := coreapi.RowsAt(w.Ports(), root, "", []string{"a"}, rows, "a/x.go")
	if err != nil || !found {
		t.Fatalf("found %v, err %v", found, err)
	}
	rules := coreapi.PathRules(got)
	if len(rules) != 2 || rules[0].Rule != "a.held.1" || len(rules[0].HeldBy) != 1 || rules[0].HeldBy[0].Tool != "eslint" || rules[0].HeldBy[0].Keys[0] != "no-var" {
		t.Fatalf("rules = %+v, want a.held.1 held by eslint no-var first", rules)
	}
	if rules[1].Rule != "a.free.1" || len(rules[1].HeldBy) != 0 {
		t.Errorf("second = %+v, want a.free.1 held by no tool", rules[1])
	}
}

// TestExplainExemptsAFileByItsPackageAsCheckDoes: check matches an exemption's
// paths against the folder of the deepest package that holds a file, so an
// exemption of gen/** lifts nothing in gen/a.go while the only package is at
// the root, and does once gen is a package.
// Risk: explain says exempt where check reports.
func TestExplainExemptsAFileByItsPackageAsCheckDoes(t *testing.T) {
	t.Parallel()
	rows := []project.IndexRow{{ID: "gen.free.1", Exemptions: []project.IndexExemption{{Paths: []string{"gen/**"}}}}}
	for _, tc := range []struct {
		name, manifest string
		want           int
	}{
		{"the only package is at the root", ".gragas/manifest.json", 1},
		{"the folder is a package", "gen/sub/.gragas/manifest.json", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			root := w.Seed("/repo", map[string]string{tc.manifest: jsonLine("format: 1\nparts: [gen]\nname: x\n"), "gen/sub/a.go": "package sub\n"})
			got, found, err := coreapi.RowsAt(w.Ports(), root, "", []string{"gen"}, rows, "gen/sub/a.go")
			if err != nil || !found || len(got) != tc.want {
				t.Errorf("rows %v, found %v, err %v; want %d rule(s)", got, found, err, tc.want)
			}
		})
	}
}
