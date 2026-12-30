package coreapi_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// atEarlierRelease takes from files, the base fixture's rulebook as it stands
// at 1.2.0, what the release at version did not hold yet. Each later release
// adds rules and no active must, so each is a minor release after the one
// before it:
//
//   - 1.1.0 lacks go.errors.3, which is on trial, and web.forms.2, and its
//     history ends with the retirement of base.naming.2.
//   - 1.0.0 also lacks base.naming.1 and base.naming.2, base.errors.2,
//     web.forms.3 and go.layout.3, and its history ends with go.errors.1
//     made active.
func atEarlierRelease(t *testing.T, files map[string]string, version string) map[string]string {
	t.Helper()
	without := func(file string, ids ...string) {
		var kept []string
		lines := strings.SplitAfter(files[file], "\n")
		for _, l := range lines {
			named := false
			for _, id := range ids {
				named = named || strings.HasPrefix(l, `{"id":"`+id+`"`)
			}
			if !named {
				kept = append(kept, l)
			}
		}
		if want := len(lines) - len(ids); len(kept) != want {
			t.Fatalf("%s: %d lines are left, want %d without %q", file, len(kept), want, ids)
		}
		if files[file] = strings.Join(kept, ""); files[file] == "" {
			delete(files, file)
		}
	}
	rows := 0
	switch version {
	case "1.1.0":
		without("language/go/rules/errors.jsonl", "go.errors.3")
		without("language/web/rules/forms.jsonl", "web.forms.2")
		rows = 9
	case "1.0.0":
		without("language/go/rules/errors.jsonl", "go.errors.3")
		without("language/web/rules/forms.jsonl", "web.forms.2", "web.forms.3")
		without("language/go/rules/layout.jsonl", "go.layout.3")
		without("core/base/rules/errors.jsonl", "base.errors.2")
		without("core/base/rules/naming.jsonl", "base.naming.1", "base.naming.2")
		rows = 5
	default:
		t.Fatalf("the fixture has no earlier release %s", version)
	}
	history := strings.SplitAfter(files["history.jsonl"], "\n")
	files["history.jsonl"] = strings.Join(history[:rows], "")
	for p := range files {
		if strings.HasPrefix(p, "pairs/go.errors.3/") {
			delete(files, p)
		}
	}
	delete(files, "rulemap/fixture-other.json")
	return files
}

// TestTheFixtureOf100And110HasTheHealthItsGoldensHold keeps the seven numbers
// of the fixture at its two earlier releases, computed as at 1.2.0 over what
// each release held: the rules, the history and the proof results of the
// bindings it has.
func TestTheFixtureOf100And110HasTheHealthItsGoldensHold(t *testing.T) {
	t.Parallel()
	// each day falls after the last history row its release holds
	for version, date := range map[string]string{"1.0.0": "2026-10-04", "1.1.0": "2026-10-07"} {
		t.Run(version, func(t *testing.T) {
			t.Parallel()
			doc := fixtureFacts(t)
			files := atEarlierRelease(t, fixtureFiles(t, nil), version)
			files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"version": "1.2.0"`, `"version": "`+version+`"`, 1)
			change := map[string]string{}
			for p := range fixtureFiles(t, nil) {
				change[p] = files[p]
			}
			p, root := fixtureWorldIn(t, path.Join("health", version), change, porttest.Repo{})
			b, err := coreapi.AssembleBundle(t.Context(), p, coreapi.BundleAsk{
				Root: root, Engine: string(doc.Versions.Engine), Released: true, Contracts: p.Schema, Derive: true,
				Toward:  fixtureToward(doc),
				Release: model.BundleRelease{Version: version, Date: date, Note: string(doc.Release.ReleaseNote)},
			})
			if err != nil {
				t.Fatalf("AssembleBundle of the fixture at %s: %v", version, err)
			}
			configtest.Golden(t, "health-fixture-"+version+".golden", []byte(healthShown(version, healthOver(b, doc))))
		})
	}
}

// healthOver is HealthOf over b, with the proof results and the standing of the
// contract fixture's rules and bindings that b holds.
func healthOver(b model.Bundle, doc releaseFacts) release.Health {
	rules := map[string]bool{}
	for _, r := range b.Book.Rules {
		rules[string(r.ID)] = true
	}
	var grid model.ProofGrid
	for _, c := range doc.ProofGrid {
		rule, _, _ := strings.Cut(string(c.Binding), "/")
		if rules[rule] {
			grid.Cells = append(grid.Cells, model.Cell{Binding: string(c.Binding), ToolVersion: string(c.ToolVersion), Result: model.Truth(c.Result)})
		}
	}
	var held []model.Held
	for _, r := range doc.Rules {
		if !rules[string(r.ID)] {
			continue
		}
		h := model.Held{Rule: model.RuleID(r.ID), Standing: model.Standing(r.Standing)}
		for _, m := range r.Marks {
			h.Marks = append(h.Marks, model.Mark(m))
		}
		held = append(held, h)
	}
	truth := release.HealthTruth{Coverage: b.Coverage, Held: held, ProofComplete: true}
	return release.HealthOf(truth, grid, b.Book, b.Book.History, b.Release.Date)
}

// releasedFixture releases the base fixture at 1.0.0, then 1.1.0, then 1.2.0,
// each from the folder the one before wrote, and returns the changelog.json of
// each by version.
func releasedFixture(t *testing.T) map[string]string {
	t.Helper()
	w, ask := ownerWorld(t, "package wrap\n")
	written := map[string]string{}
	for _, version := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		// the identity declares the release before, and the first its own
		declared := "1.0.0"
		if version == "1.2.0" {
			declared = "1.1.0"
		}
		book := chainBook(t, declared)
		if version != "1.2.0" {
			book = atEarlierRelease(t, book, version)
		}
		w.Seed(string(ask.Root), book)
		keptAsTables(t, w, ask.Root)
		plan := plannedOf(t, w, ask)
		if plan.Version != version {
			t.Fatalf("the release after %q is %s, want %s", ask.Previous, plan.Version, version)
		}
		if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, plan); err != nil {
			t.Fatalf("WriteRelease %s: %v", version, err)
		}
		file, ok := w.File(releaseOut, path.Join(version, coreapi.FolderChangelog))
		if !ok {
			t.Fatalf("release %s wrote no %s", version, coreapi.FolderChangelog)
		}
		written[version] = file
		ask.Previous = path.Join(releaseOut, version)
	}
	return written
}

// TestTheChangelogOfTheFixturesSecondAndThirdReleaseIsItsGolden keeps the
// changelog.json the fixture's releases 1.1.0 and 1.2.0 write, each with the
// note and the sentences the engine proposes.
func TestTheChangelogOfTheFixturesSecondAndThirdReleaseIsItsGolden(t *testing.T) {
	t.Parallel()
	written := releasedFixture(t)
	for _, version := range []string{"1.1.0", "1.2.0"} {
		configtest.Golden(t, "changelog-fixture-"+version+".golden", []byte(written[version]))
	}
}

// TestARefusalOfAnEmptyNoteOnAReleaseThatIsNotTheFirst: a note of blanks
// replaces the proposed one with nothing, and the plan of a release after the
// first refuses it.
func TestARefusalOfAnEmptyNoteOnAReleaseThatIsNotTheFirst(t *testing.T) {
	t.Parallel()
	w, ask := ownerWorld(t, "package wrap\n")
	w.Seed(string(ask.Root), atEarlierRelease(t, chainBook(t, "1.0.0"), "1.0.0"))
	keptAsTables(t, w, ask.Root)
	first := plannedOf(t, w, ask)
	if err := coreapi.WriteRelease(t.Context(), w.Ports(), releaseOut, first); err != nil {
		t.Fatalf("WriteRelease: %v", err)
	}
	ask.Previous, ask.Note = path.Join(releaseOut, first.Version), " \n\t"
	w.Seed(string(ask.Root), atEarlierRelease(t, chainBook(t, "1.0.0"), "1.1.0"))
	keptAsTables(t, w, ask.Root)
	plan, err := coreapi.PlanRelease(t.Context(), w.Ports(), ask)
	if err != nil {
		t.Fatalf("PlanRelease: %v", err)
	}
	want := model.BundleRefusal{Subject: "release 1.1.0", Why: "its note is empty: write what the release changes, or give no note and take the proposed one"}
	if !slices.Contains(plan.Refused, want) {
		t.Errorf("the plan refuses %v, want %v among them", plan.Refused, want)
	}
}
