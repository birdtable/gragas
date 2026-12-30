package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestNoFindingCitesARuleOfAPartThePinDoesNotFollow: each kind of finding is
// given a rule of the part go, which the pin follows, and its twin of the part
// ts, which it does not. The tier contract's findings have their own test.
//
// Risk: a project ends its check on a rule of a part it does not follow.
func TestNoFindingCitesARuleOfAPartThePinDoesNotFollow(t *testing.T) {
	t.Parallel()
	twins := func(tool, key string) []model.Rule {
		return goRules(rule("go.errors.1", "active", tool, key), rule("ts.style.1", "active", tool, key))
	}
	for name, c := range map[string]struct {
		kind model.GateKind
		of   func(t *testing.T) model.ProjectCheck
	}{
		"an entry that is absent": {model.GateToolConfig, func(t *testing.T) model.ProjectCheck {
			t.Helper()
			w, l := projectOf(t, twins("task", "gate"), map[string]string{"Taskfile.yml": taskfileWith}, "go")
			got, err := checkIn(t, w, l, asked())
			if err != nil {
				t.Fatal(err)
			}
			return got
		}},
		"a new ignore comment": {model.GateWaiverSuppression, func(t *testing.T) model.ProjectCheck {
			t.Helper()
			files := map[string]string{"a.go": "package a\n"}
			work := map[string]string{"a.go": "package a\nvar A = 1 //nolint\n"}
			w, l := projectOf(t, twins("golangci-lint", "errcheck"), work, "go")
			return sinceTheBase(t, w, l.Root, work, files, func(a func() (port.History, error)) (model.ProjectCheck, error) {
				ask := asked()
				ask.BaseRef, ask.OpenHistory = "origin/main", a
				return checkIn(t, w, l, ask)
			})
		}},
		"a check of the project's that holds nothing": {model.GateProjectCheckMissing, func(t *testing.T) model.ProjectCheck {
			t.Helper()
			return heldOver(t, twins("vet", "unread"), map[string]string{}, "go.errors.1|sh no.sh|.husky/pre-push|", "ts.style.1|sh no.sh|.husky/pre-push|")
		}},
		"a check of the project's taken out": {model.GateProjectCheckMissing, func(t *testing.T) model.ProjectCheck {
			t.Helper()
			const file = ".gragas/checks.json"
			row := func(id string) string {
				return `{"command":"sh run.sh","rule":"` + id + `","wired":{"file":".husky/pre-push"}}`
			}
			now := map[string]string{"a.go": "package a\n"}
			base := map[string]string{file: `{"checks":[` + row("go.errors.1") + "," + row("ts.style.1") + `],"format":1}` + "\n"}
			w, l := projectOf(t, twins("vet", "unread"), now, "go")
			return sinceTheBase(t, w, l.Root, now, base, func(a func() (port.History, error)) (model.ProjectCheck, error) {
				ask := asked()
				ask.BaseRef, ask.Files.Checks, ask.OpenHistory = "origin/main", file, a
				return checkIn(t, w, l, ask)
			})
		}},
		"a weaker line the record gained": {model.GateToolConfig, func(t *testing.T) model.ProjectCheck {
			t.Helper()
			record := weakerHeld + strings.ReplaceAll(strings.TrimPrefix(weakerHeld, standinRow), "go.errors.9", "ts.style.9")
			return weakerChecked(t, map[string]string{weakerFile: record}, map[string]string{weakerFile: standinRow}, boundStandin(t),
				plugin.CompareLine{File: ownAt, Line: 1, EndLine: 1, Rule: "go.errors.9",
					Verdict: plugin.VerdictWeaker, Looser: new(true), Theirs: canon.String("9"), Folders: []string{}})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := c.of(t)
			followed := 0
			for _, f := range got.Findings {
				if strings.HasPrefix(string(f.Rule), "ts.") {
					t.Errorf("a finding cites a rule of a part not followed: %+v", f)
				}
				if f.Kind == c.kind && strings.HasPrefix(string(f.Rule), "go.") {
					followed++
				}
			}
			if name == "a weaker line the record gained" && !slices.ContainsFunc(got.Findings, func(f model.GateFinding) bool {
				return f.Rule == "" && !f.Advisory && f.New && strings.Contains(f.Msg, "ts.style.9")
			}) {
				t.Errorf("the line of the part not followed ends nothing: %+v", got.Findings)
			}
			if followed == 0 {
				t.Errorf("no %s finding of the followed part, so the twin proves nothing: %+v rows %+v", c.kind, got.Findings, got.NotChecked)
			}
		})
	}
}

// sinceTheBase is check over a repository whose files are now, with base at the
// merge base.
func sinceTheBase(t *testing.T, w projWorld, root model.Root, now, base map[string]string, check func(func() (port.History, error)) (model.ProjectCheck, error)) model.ProjectCheck {
	t.Helper()
	w.SeedRepo(root, porttest.Repo{Index: now,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: base}}})
	w.SeedOutside("/names", "zorbquux\n")
	got, err := check(func() (port.History, error) { return w.Ports().History, nil })
	if err != nil {
		t.Fatal(err)
	}
	return got
}
