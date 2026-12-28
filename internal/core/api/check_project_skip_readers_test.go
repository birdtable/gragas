package coreapi_test

import (
	"cmp"
	"maps"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// skipAlias is the other name of go.errors.1 that each skip here is written by.
const skipAlias = "go.errors.9"

func aliased(rule string) string { return rule + "    aliases: [" + skipAlias + "]\n" }

// TestASkipsFolderNeverLeavesARuleOutOfTheProject: only a line with no in and
// no until takes its rule out of the holds sum. A line with until is a row of
// the record's waivers, and one without a row of its left_out, listed by the check.
// Planted failure: a skip of one folder leaves the rule out of the whole
// project's count.
func TestASkipsFolderNeverLeavesARuleOutOfTheProject(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		in, until string
		counted   bool
		rows      []model.WaivedRule
	}{
		"the project for good": {".", "", false, nil},
		"the project until": {".", "2027-01-01", true,
			[]model.WaivedRule{{Rule: "go.errors.1", Path: ".", Until: "2027-01-01"}}},
		"a folder for good": {"legacy", "", true, nil},
		"a folder until": {"legacy", "2027-01-01", true,
			[]model.WaivedRule{{Rule: "go.errors.1", Path: "legacy", Until: "2027-01-01"}}},
	} {
		for _, by := range []string{"go.errors.1", skipAlias} {
			t.Run(name+" by "+by, func(t *testing.T) {
				t.Parallel()
				w, l := projectOf(t, goRules(aliased(rule("go.errors.1", "active", "task", "gate"))),
					map[string]string{"Taskfile.yml": taskfileWith}, "go")
				l.Pin.Skips = []model.Skip{skipAt(by, c.in, c.until)}
				got, err := checkIn(t, w, l, asked())
				if err != nil {
					t.Fatal(err)
				}
				if got.Holds == nil {
					t.Fatalf("no record: %+v", got.NotChecked)
				}
				counted := slices.ContainsFunc(got.Holds.Open, func(o model.OpenRuleRecord) bool { return o.Rule == "go.errors.1" })
				if counted != c.counted {
					t.Errorf("the rule is counted: %v, want %v: %+v", counted, c.counted, got.Holds)
				}
				if !slices.Equal(got.Holds.Waivers, c.rows) {
					t.Errorf("rows %+v, want %+v", got.Holds.Waivers, c.rows)
				}
				var left []model.LeftOutRule
				if c.until == "" {
					left = []model.LeftOutRule{{Rule: "go.errors.1", Path: c.in}}
				}
				if !slices.Equal(got.Holds.LeftOut, left) {
					t.Errorf("left out %+v, want %+v", got.Holds.LeftOut, left)
				}
				listed := slices.ContainsFunc(got.Exempt, func(s string) bool { return strings.HasPrefix(s, "skip of go.errors.1: left out") })
				if listed != (c.until == "") {
					t.Errorf("listed: %v, with until %q: %q", listed, c.until, got.Exempt)
				}
			})
		}
	}
}

// TestASkipByAnAliasClearsWhatALineSilences: a new ignore comment, a line of
// an ignore file, a flag that names an ignore list and a pattern that leaves a
// file out are each cleared by a skip that names the rule by an alias.
// Planted failure: one of them matches a skip by the word written in the pin.
func TestASkipByAnAliasClearsWhatALineSilences(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		added map[string]string
		row   func(r *coreapi.Reader)
		in    string
		says  string
	}{
		"a comment": {
			added: map[string]string{"legacy/a.go": "package a\n\nvar A = 1 //nolint:errcheck\n"},
			row:   func(*coreapi.Reader) {}, in: "legacy", says: "a new",
		},
		"a line of an ignore file": {
			added: map[string]string{".lintignore": "legacy/a.go:errcheck:3\n"},
			row: func(r *coreapi.Reader) {
				r.Ignores, r.Lists = []string{".lintignore"}, map[string]string{".lintignore": "fingerprint"}
			},
			in: "legacy/a.go", says: "a new",
		},
		"a flag": {
			added: map[string]string{".githooks/pre-push": "golangci-lint -i x\n"},
			row:   func(r *coreapi.Reader) { r.IgnoreFlags = []string{"-i"} },
			in:    ".githooks/pre-push", says: "passes -i",
		},
		"a pattern": {
			added: map[string]string{".lintexclude": "legacy/a.go\n"},
			row:   func(r *coreapi.Reader) { r.Patterns.Files = []string{".lintexclude"} },
			in:    "legacy/a.go", says: "now left out",
		},
	} {
		for _, folder := range []string{"", "svc"} {
			t.Run(name+" in "+cmp.Or(folder, "the root"), func(t *testing.T) {
				t.Parallel()
				below := func(files map[string]string) map[string]string {
					out := map[string]string{}
					for p, data := range files {
						// an ignore file's line names its file from the root
						out[path.Join(folder, p)] = strings.ReplaceAll(data, "legacy/a.go:errcheck", path.Join(folder, "legacy/a.go")+":errcheck")
					}
					return out
				}
				said := func(skips ...model.Skip) []model.GateFinding {
					base := below(map[string]string{"legacy/a.go": "package a\n"})
					work := maps.Clone(base)
					maps.Copy(work, below(c.added))
					w, l := projectOf(t, goRules(aliased(rule("go.errors.1", "active", "golangci-lint", "errcheck"))), work, "go")
					w.SeedRepo(l.Root, porttest.Repo{Index: work,
						Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
						Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
					w.SeedOutside("/names", "zorbquux\n")
					l.Folder = folder
					l.Pin.Skips = skips
					a := asked()
					a.Tiers = coreapi.LoadTiers(embedded(t).Ports().Assets)
					a.BaseRef = "origin/main"
					a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
					c.row(&a.Readers.Rows[0])
					got, err := checkIn(t, w, l, a)
					if err != nil {
						t.Fatal(err)
					}
					return slices.DeleteFunc(slices.Clone(got.Findings), func(f model.GateFinding) bool {
						return string(f.Rule) != "go.errors.1" || !strings.Contains(f.Msg, c.says)
					})
				}
				if got := said(); len(got) != 1 {
					t.Fatalf("with no skip: %+v, want one finding", got)
				}
				if got := said(skipAt(skipAlias, c.in, "2027-01-01")); len(got) != 0 {
					t.Errorf("with a skip by the alias: %+v, want none", got)
				}
			})
		}
	}
}

// TestASkipByAnAliasStandsForARecordedRun: a skip at the checks file, written
// by an alias, stands for a recorded run the row no longer asks.
// Planted failure: the skip is matched by the word written in the pin.
func TestASkipByAnAliasStandsForARecordedRun(t *testing.T) {
	t.Parallel()
	book := aliased(rule("go.errors.1", "active", "gragas", "record-store-mutation-1"))
	was := `{"checks":[{"command":"shelf prove","recorded":{},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	now := []model.HeldCheck{{Rule: "go.errors.1", Command: "shelf prove", Wired: model.HeldWired{File: ".husky/pre-push"}}}
	got := checkedFromBase(t, book, was, now, []model.Skip{skipAt(skipAlias, checksPath, "2027-01-01")}, false)
	if f := ofKind(got, model.GateRecordedAskWeakened); len(f) != 0 || !strings.Contains(everyWord(t, got), "a waiver stands for it") {
		t.Errorf("findings %+v, want the skip to stand for the run: %s", f, everyWord(t, got))
	}
}
