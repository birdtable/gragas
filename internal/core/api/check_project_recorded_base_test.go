package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// checkedFromBase checks a project whose checks file was base at the merge base and holds the rows now. It pins a
// release of the book, or the book as a folder.
func checkedFromBase(t *testing.T, book []model.Rule, base string, now []model.HeldCheck, waivers []model.Skip, release bool) model.ProjectCheck {
	t.Helper()
	return checkedFromPin(t, book, base, now, waivers, func(pin *model.Pin, _ string) {
		if release {
			pin.Version = "1.0.0"
		}
	})
}

// checkedFromPin is checkedFromBase under the pin set makes, which is given the fingerprint of the rulebook read.
func checkedFromPin(t *testing.T, book []model.Rule, base string, now []model.HeldCheck, waivers []model.Skip, set func(pin *model.Pin, held string)) model.ProjectCheck {
	t.Helper()
	files := map[string]string{"a.go": "package p\n", ".husky/pre-push": "set -e\nshelf prove\nshelf show\n"}
	w, l := projectOf(t, book, files, "go")
	l.Records.Checks = &model.HeldChecks{Format: 1, Checks: now}
	walkedPin(t, w, &l)
	l.Pin.Skips = waivers
	set(&l.Pin, l.Sum.Fingerprint)
	w.SeedRepo(l.Root, porttest.Repo{Index: files,
		Bases: map[[2]string]string{{"origin/main", "HEAD"}: "c0", {"HEAD", "HEAD"}: "head"},
		Heads: map[string]porttest.Rev{"base": {Commit: "c0", Files: map[string]string{checksPath: base}}}})
	w.SeedOutside("/names", "zorbquux\n")
	a := asked()
	a.BaseRef, a.Files.Checks = "origin/main", checksPath
	a.OpenHistory = func() (port.History, error) { return w.Ports().History, nil }
	if l.Pin.Version != "" {
		heldAs(t, w, &l, &a, l.Pin.Version, projBook(book))
		walkedPin(t, w, &l)
	}
	got, err := checkIn(t, w, l, a)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestARowThatAsksLessThanAtTheMergeBaseIsAFinding compares the checks file with the one at the merge base. Risk: a
// change drops the run a rule asks for, and its check stays green.
func TestARowThatAsksLessThanAtTheMergeBaseIsAFinding(t *testing.T) {
	t.Parallel()
	const recorded = "record-store-mutation-1"
	held := goRules(rule("go.errors.1", "active", "gragas", recorded))
	row := func(id, command string, asks bool) model.HeldCheck {
		out := model.HeldCheck{Rule: id, Command: command, Wired: model.HeldWired{File: ".husky/pre-push"}}
		if asks {
			out.Recorded = &model.HeldRecorded{}
		}
		return out
	}
	was := func(id string) string {
		return `{"checks":[{"command":"shelf prove","recorded":{},"rule":"` + id + `","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	}
	both := func(first, second model.Rule) []model.Rule { return goRules(first, second) }
	waive := []model.Skip{skipAt("go.errors.1", checksPath, "2027-01-01")}
	for name, c := range map[string]struct {
		book    []model.Rule
		base    string
		now     []model.HeldCheck
		waivers []model.Skip
		red     bool
		said    string
		release bool
	}{
		"the same row": {held, was("go.errors.1"), []model.HeldCheck{row("go.errors.1", "shelf prove", true)}, nil, false, "", false},
		"no longer asked by the row": {
			held, was("go.errors.1"), []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, nil, true, "asks less of its recorded run", false,
		},
		"another command": {
			held, was("go.errors.1"), []model.HeldCheck{row("go.errors.1", "shelf show", true)}, nil, true,
			`the command was \"shelf prove\" and is \"shelf show\"`, false,
		},
		"a waiver": {
			held, was("go.errors.1"), []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, waive, false, "a waiver stands for it", false,
		},
		"a line with no until": {
			held, was("go.errors.1"), []model.HeldCheck{row("go.errors.1", "shelf prove", false)},
			[]model.Skip{{Rule: "go.errors.1", In: []string{checksPath}, Reason: "Why."}}, true, "asks less of its recorded run", false,
		},
		"the row gone, with a waiver": {
			held, was("go.errors.1"), nil, waive, false, "keep the row, take recorded out of it and write a skip of the rule with in " + checksPath, false,
		},
		"a retired rule with no successor": {
			both(held[0], changed(rule("go.errors.3", "retired", "gragas", recorded), func(r *model.Rule) { r.ReplacedBy = "" })), was("go.errors.3"),
			[]model.HeldCheck{row("go.errors.1", "shelf prove", true)}, nil, false,
			"no longer asked: the rulebook the pin names has retired go.errors.3", false,
		},
		"a successor that asks as much": {
			both(held[0], rule("go.errors.2", "retired", "gragas", recorded)), was("go.errors.2"),
			[]model.HeldCheck{row("go.errors.1", "shelf prove", true)}, nil, false, "", false,
		},
		"a successor that asks less": {
			both(held[0], rule("go.errors.2", "retired", "gragas", recorded)), was("go.errors.2"),
			[]model.HeldCheck{row("go.errors.1", "shelf prove", false)}, nil, true, "go.errors.1, which took the place of go.errors.2", false,
		},
		"a successor no recorded run shows": {
			book: both(rule("go.errors.1", "active", "gragas", "layout"), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, release: true,
			said: "the recorded run of go.errors.2 is no longer asked: go.errors.1 took its place, and no recorded run shows that rule in this release",
		},
		"a successor no recorded run shows, in a folder of the project": {
			book: both(rule("go.errors.1", "active", "gragas", "layout"), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, red: true, said: "go.errors.1, which took the place of go.errors.2",
		},
		"a successor no recorded run shows, in a folder of the project, with a waiver": {
			book: both(rule("go.errors.1", "active", "gragas", "layout"), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, waivers: waive, said: "a waiver stands for it",
		},
		"a successor whose binding the release switched off": {
			book: both(off(held[0]), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, release: true, said: "go.errors.1 took its place",
		},
		"a successor that asks less, in a release": {
			book: both(held[0], rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, release: true, red: true, said: "go.errors.1, which took the place of go.errors.2",
		},
		"a successor whose judge is not known": {
			book: both(recordedRow("go.errors.1", "active", "of-another-day"), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			now: []model.HeldCheck{row("go.errors.1", "shelf prove", false)}, release: true, red: true, said: "go.errors.1, which took the place of go.errors.2",
		},
		"a successor no recorded run shows, and no row of it": {
			book: both(rule("go.errors.1", "active", "gragas", "layout"), rule("go.errors.2", "retired", "gragas", recorded)), base: was("go.errors.2"),
			release: true, said: "go.errors.1 took its place",
		},
		"a rule the release does not hold": {
			held, was("go.errors.8"), []model.HeldCheck{row("go.errors.1", "shelf prove", true)}, nil, false,
			"no longer asked: the rulebook the pin names does not hold go.errors.8", false,
		},
		"a part the project dropped": {
			held, was("ts.style.1"), []model.HeldCheck{row("go.errors.1", "shelf prove", true)}, nil, false,
			"no longer asked: the project no longer takes ts", false,
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := checkedFromBase(t, c.book, c.base, c.now, c.waivers, c.release)
			if red := len(ofKind(got, model.GateRecordedAskWeakened)) > 0; red != c.red {
				t.Errorf("red is %v, want %v: %+v", red, c.red, got.Findings)
			}
			// no waiver stands for a row that is gone, and a retired rule needs none
			if gone := len(ofKind(got, model.GateProjectCheckMissing)) > 0; gone != (len(c.now) == 0 && !c.release) {
				t.Errorf("a check gone is red: %v, with the rows %+v: %+v", gone, c.now, got.Findings)
			}
			said := everyWord(t, got)
			if !strings.Contains(said, c.said) || c.said == "" && strings.Contains(said, "no longer asked") {
				t.Errorf("%q is not said: %s", c.said, said)
			}
		})
	}
}
