package project_test

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// packaged is a project whose pin has the lines root, with packages web and
// api, each with the lines given for it.
func packaged(root, web, api []model.PinLevel) project.Loaded {
	pin := func(folder string, lines []model.PinLevel) project.PackagePin {
		return project.PackagePin{Folder: folder, Path: folder + "/.gragas/pin.json", Pin: model.Pin{Levels: lines}}
	}
	return project.Loaded{Pin: model.Pin{Levels: root}, Packages: []project.PackagePin{pin("api", api), pin("web", web)}}
}

func said(t *testing.T, levels []model.PinLevel, day, at string) model.Loudness {
	t.Helper()
	k, _ := project.LevelAt(levels, levelRules()[0], day, at)
	return k.Is
}

// TestAPackagesLineBeatsTheProjectsWhateverEachNames. Risk: a line of the
// project for one rule silences what a package asks for all of its own, or a
// package's line reaches outside its folder.
func TestAPackagesLineBeatsTheProjectsWhateverEachNames(t *testing.T) {
	t.Parallel()
	rule := model.PinLevel{For: "rule:go.errors.1", Is: model.LoudReport, In: []string{"web/deep"}}
	all := model.PinLevel{For: "all", Is: model.LoudError}
	inner := model.PinLevel{For: "all", Is: model.LoudWarn, In: []string{"deep"}}
	levels := packaged([]model.PinLevel{rule}, []model.PinLevel{all}, []model.PinLevel{inner}).Levels()
	for at, want := range map[string]model.Loudness{
		"web": model.LoudError, "web/deep": model.LoudError,
		"api/deep/x": model.LoudWarn, "api": "", "deep": "",
	} {
		if got := said(t, levels, "", at); got != want {
			t.Errorf("at %q: %q, want %q", at, got, want)
		}
	}
	if got := said(t, levels, "", ""); got != "" {
		t.Errorf("at the root: %q, want none", got)
	}
}

// TestARuleThatWaitsIsMovedInAPackageOnlyByItsNameOrNew: two packages at one
// version, one raises the new rule and the other holds it back until a date.
// Risk: a package's line for all puts every new rule in force at an upgrade,
// with nobody's yes.
func TestARuleThatWaitsIsMovedInAPackageOnlyByItsNameOrNew(t *testing.T) {
	t.Parallel()
	waits := []model.LockWait{{Rule: "go.errors.1", Key: "a"}}
	all := model.PinLevel{For: "all", Is: model.LoudError}
	subject := model.PinLevel{For: "subject:errors", Is: model.LoudError}
	named := model.PinLevel{For: "rule:go.errors.1", Is: model.LoudError}
	until := model.PinLevel{For: "new", Is: model.LoudReport, Until: "2027-02-01"}
	for name, c := range map[string]struct {
		root, web, api []model.PinLevel
		day            string
		web1, api1     model.Loudness
	}{
		"a package's all and subject": {web: []model.PinLevel{all}, api: []model.PinLevel{subject},
			web1: model.LoudReport, api1: model.LoudReport},
		"its own name": {web: []model.PinLevel{named}, web1: model.LoudError, api1: model.LoudReport},
		"one raises, one holds back": {root: []model.PinLevel{{For: "new", Is: model.LoudError}},
			web: []model.PinLevel{named}, api: []model.PinLevel{until}, day: "2027-01-31",
			web1: model.LoudError, api1: model.LoudReport},
		"after the date": {root: []model.PinLevel{{For: "new", Is: model.LoudError}},
			api: []model.PinLevel{until}, day: "2027-02-02", web1: model.LoudError, api1: model.LoudError},
		"moved by the project's new, it waits no more": {root: []model.PinLevel{{For: "new", Is: model.LoudError}},
			web: []model.PinLevel{{For: "all", Is: model.LoudReport}}, web1: model.LoudReport, api1: model.LoudError},
		"new in a package": {web: []model.PinLevel{{For: "new", Is: model.LoudError}}, web1: model.LoudError, api1: model.LoudReport},
	} {
		levels := project.WaitingLevels(packaged(c.root, c.web, c.api).Levels(), waits, c.day)
		got := []model.Loudness{said(t, levels, c.day, "web"), said(t, levels, c.day, "api")}
		if want := []model.Loudness{c.web1, c.api1}; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: web and api %v, want %v", name, got, want)
		}
	}
}
