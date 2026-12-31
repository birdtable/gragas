package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// packagePin is the package web's pin of body, read.
func packagePin(t *testing.T, body string) (model.Pin, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	return project.ParsePackagePin(w.Ports().FileNames, "web/"+pinName, pinName, []byte(`{"format": 1, `+body+`}`+"\n"))
}

// TestAPackagesPinReadsTakeSkipAndLift: a package's pin takes lines of take and
// of skip, a lift among them, and refuses what is the project's. Planted
// failures: a lift with no reason is read, or lift false, or a tag's line.
func TestAPackagesPinReadsTakeSkipAndLift(t *testing.T) {
	t.Parallel()
	got, err := packagePin(t, `"take": [{"rule": "go.a.1"}], "skip": [{"rule": "go.a.2", "reason": "r"}, {"rule": "go.a.3", "lift": true, "reason": "r"}]`)
	if err != nil || len(got.Take) != 1 || len(got.Skips) != 2 || got.Skips[0].Lift || !got.Skips[1].Lift {
		t.Fatalf("read %+v, %v", got, err)
	}
	for body, says := range map[string]string{
		`"skip": [{"rule": "go.a.1", "lift": false, "reason": "r"}]`: "a lift's lift is true",
		`"skip": [{"rule": "go.a.1", "lift": true}]`:                 "reason",
		`"skip": [{"tag": "kind:cli", "reason": "r"}]`:               "a tag's line is the project's",
		`"places": {}`: "is not a member of a package's pin",
	} {
		if _, err := packagePin(t, body); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", body, err, says)
		}
	}
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{"web/" + pinName: `{"format": 1, "take": [{"rule": "go.a.1"}]}` + "\n"})
	l := project.Loaded{Root: root, PinPath: pinName}
	_, err = project.Nested{Packages: []string{"web"}}.Packaged(w.Ports().Tree, w.Ports().FileNames, l)
	if err == nil || !strings.Contains(err.Error(), "web/"+pinName) || !strings.Contains(err.Error(), "take of "+pinName+", which has none") {
		t.Errorf("a take where the project takes all: %v, want both pins named", err)
	}
}

// TestAPackagesLinesStandOverTheProjects: a package's skip leaves a rule out
// there, its lift takes back the project's skip there alone, and its take adds
// to the project's and overrides no skip. Planted failures: a lift holds
// everywhere, or a package's take beats the project's skip.
func TestAPackagesLinesStandOverTheProjects(t *testing.T) {
	t.Parallel()
	skip := func(lift bool) []model.Skip { return []model.Skip{{Rule: "go.a.1", Reason: "r", Lift: lift}} }
	take := func(id string) []model.Take { return []model.Take{{Rule: id}} }
	for name, c := range map[string]struct {
		root, web model.Pin
		inWeb     project.Verdict
		beside    project.Verdict
	}{
		"a skip":                  {web: model.Pin{Skips: skip(false)}, inWeb: project.LeftOut, beside: project.InScope},
		"a lift":                  {root: model.Pin{Skips: skip(false)}, web: model.Pin{Skips: skip(true)}, inWeb: project.InScope, beside: project.LeftOut},
		"a take":                  {root: model.Pin{Take: take("go.a.2")}, web: model.Pin{Take: take("go.a.1")}, inWeb: project.InScope, beside: project.NotTaken},
		"a take of a skipped one": {root: model.Pin{Take: take("go.a.2"), Skips: skip(false)}, web: model.Pin{Take: take("go.a.1")}, inWeb: project.LeftOut, beside: project.LeftOut},
		"a lift of one not taken": {root: model.Pin{Take: take("go.a.2"), Skips: skip(false)}, web: model.Pin{Skips: skip(true)}, inWeb: project.NotTaken, beside: project.LeftOut},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rules := []model.Rule{{ID: "go.a.1"}, {ID: "go.a.2"}}
			l := project.Loaded{Pin: c.root}.WithPackages([]project.PackagePin{{Folder: "web", Path: "web/" + pinName, Pin: c.web}})
			s := project.ScopeFrom(nil).Under("", l.Pin.Take, project.LineSkips(l.Pin.Take, l.Pin.Skips, rules), "2027-01-01")
			for at, want := range map[string]project.Verdict{"web/a.go": c.inWeb, "api/a.go": c.beside} {
				if got, _, _ := s.InForce(rules[0], at); got != want {
					t.Errorf("at %s the verdict is %v, want %v", at, got, want)
				}
			}
		})
	}
}
