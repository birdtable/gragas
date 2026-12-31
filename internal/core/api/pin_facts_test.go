package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheAnswersOfAPackageFollowItsLines: the answers that gragas query and the
// agent files are made from hold a package's own skip, lift and take, of a folder
// with a pin and no manifest too, which has the tags of the package above it.
//
// Risk: an agent in a package is not told a rule that check then fails it on.
func TestTheAnswersOfAPackageFollowItsLines(t *testing.T) {
	t.Parallel()
	const rule = "std.errors.1"
	base := strings.Replace(upPin("1.0.0"), "part:base", "part:std", 1)
	skipping := strings.Replace(base, "{", `{"skip":[{"rule":"`+rule+`","reason":"r"}],`, 1)
	both := strings.Replace(base, "part:std", `part:std","part:base`, 1)
	taking := strings.Replace(base, `"source"`, `"take": [{"rule": "std.errors.2"}], "source"`, 1)
	line := func(member string) string { return `{"format": 1, ` + member + `}` + "\n" }
	lifts, skips := line(`"skip": [{"rule": "`+rule+`", "lift": true, "reason": "r"}]`), line(`"skip": [{"rule": "`+rule+`", "reason": "r"}]`)
	for name, c := range map[string]struct {
		pin, web, root, at string
		bare               bool
		// above is the manifest of svc, in which web lies then
		above string
	}{
		"a package's skip":                 {pin: base, web: skips, root: "applies", at: "left_out"},
		"a package's lift":                 {pin: skipping, web: lifts, root: "left_out", at: "applies"},
		"a package's take":                 {pin: taking, web: line(`"take": [{"rule": "` + rule + `"}]`), root: "not_taken", at: "applies"},
		"a skip of a pin with no manifest": {pin: base, web: skips, root: "applies", at: "left_out", bare: true},
		"a lift of a pin with no manifest": {pin: skipping, web: lifts, root: "left_out", at: "applies", bare: true},
		"a take of a pin with no manifest": {pin: taking, web: line(`"take": [{"rule": "` + rule + `"}]`), root: "not_taken", at: "applies", bare: true},
		"a tag of the package above":       {pin: both, web: skips, root: "applies", at: "left_out", bare: true, above: "parts: [std]"},
		"no tag of the package above":      {pin: both, web: skips, root: "applies", at: "", bare: true, above: "parts: [base]"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir, second := "web", "2"
			files := map[string]string{pinFile: c.pin, "a.go": "package demo\n"}
			if c.above != "" {
				dir, second = "svc/web", "3"
				files["svc/.gragas/manifest.json"], files["svc/a.go"] = jsonLine("format: 1\n"+c.above+"\n"), "package svc\n"
			}
			files[dir+"/.gragas/pin.json"], files[dir+"/a.go"] = c.web, "package web\n"
			if !c.bare {
				files["web/.gragas/manifest.json"] = jsonLine("format: 1\nparts: [std]\n")
			}
			u := upProject{lists: []string{"1.0.0"}, pin: "1.0.0", lock: "1.0.0", files: files}
			w := upWorld(t, u)
			w.SeedRepo(rootOf(t, w), porttest.Repo{Heads: map[string]porttest.Rev{"HEAD": {Files: u.files}}})
			fetchedInto(t, w, porttest.TreeSum(u.release(t, "1.0.0")))
			seedsBookQueries(w)
			book := []model.StoreFile{{Name: format.RulebookFile, Data: []byte(u.release(t, "1.0.0")[format.RulebookFile])}}
			if err := coreapi.AgentsBuiltWith(t.Context(), w.Ports(), upRepo, u.asked(w), book, nil); err != nil {
				t.Fatal(err)
			}
			verdicts := map[string]string{}
			for row := range strings.SplitSeq(answersLoaded(t, w), "\n") {
				if strings.Contains(row, `"`+rule+`"`) {
					for _, id := range []string{"1", second} {
						if strings.Contains(row, `"package_id":`+id+",") {
							_, after, _ := strings.Cut(row, `"verdict":"`)
							verdicts[id], _, _ = strings.Cut(after, `"`)
						}
					}
				}
			}
			if verdicts["1"] != c.root || verdicts[second] != c.at {
				t.Errorf("the rule is %q in the root and %q in web, want %q and %q:\n%s", verdicts["1"], verdicts[second], c.root, c.at, answersLoaded(t, w))
			}
		})
	}
}

// TestAWeakerLineIsHeldToThePackagesLines: a weaker line of the project's own
// file for a rule that a package lifts is not covered by the project's skip,
// and one for a rule that only a package takes is compared.
//
// Risk: nobody is asked about the line, and the check after fails on it.
func TestAWeakerLineIsHeldToThePackagesLines(t *testing.T) {
	t.Parallel()
	const rule = "base.errors.9"
	lift := `{"format": 1, "skip": [{"rule": "` + rule + `", "lift": true, "reason": "r"}]}` + "\n"
	// with no history the files of the work tree are looked among
	manifest := func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }
	for name, c := range map[string]struct{ pin, web string }{
		"lifted": {strings.Replace(upPin("1.0.0"), "{", `{"skip":[{"rule":"`+rule+`","reason":"r"}],`, 1), lift},
		"taken by a package alone": {strings.Replace(upPin("1.0.0"), `"source"`, `"take": [{"rule": "base.errors.1"}], "source"`, 1),
			`{"format": 1, "take": [{"rule": "` + rule + `"}]}` + "\n"},
	} {
		for _, command := range []string{"preset", "upgrade"} {
			t.Run(name+" "+command, func(t *testing.T) {
				t.Parallel()
				run := placersWith("", "", nil, func(*coreapi.Change) {}, manifest)[command]
				got := run(t, map[string]string{ownAt: ownThree, ".gragas/pin.json": c.pin, "web/.gragas/pin.json": c.web,
					"web/" + upManifest: jsonLine("format: 1\nparts: [base]\n"), "web/a.go": "package web\n"}, comparingBound)
				if said := weakerSaid(got.plan); !strings.Contains(strings.Join(said, "\n"), rule) {
					t.Errorf("%s %s: the plan says %q of weaker lines, want one of %s: %+v", got.word, got.why, said, rule, got.plan.Sections)
				}
			})
		}
	}
}

// TestAPinWithNoManifestAddsNothingToCheck: the row of a folder with a pin and
// no manifest is the answers' own, so check over a project with such a folder
// says what it says without its pin.
//
// Risk: check asks the folder for a kind, or counts it once more.
func TestAPinWithNoManifestAddsNothingToCheck(t *testing.T) {
	t.Parallel()
	said := func(pin string) model.ProjectCheck {
		t.Helper()
		files := map[string]string{"web/a.go": "package a\n"}
		if pin != "" {
			files[webPin] = pin
		}
		w, l := projectOf(t, goRules(rule(liftedOne, "active", "task", "gate")), files, "go")
		got, err := checkIn(t, w, l, asked())
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	without, with := said(""), said(`{"format": 1}`+"\n")
	if !reflect.DeepEqual(with.Findings, without.Findings) || !reflect.DeepEqual(with.NotChecked, without.NotChecked) ||
		!reflect.DeepEqual(with.Exempt, without.Exempt) || with.MustNotInCI != without.MustNotInCI {
		t.Errorf("check says %+v\nwithout the pin %+v", with, without)
	}
}
