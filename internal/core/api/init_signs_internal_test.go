package coreapi

import (
	"errors"
	"slices"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

type namesReact struct{}

func (namesReact) Read(_ model.Root, p string) ([]model.Dependency, error) {
	if p != "web/package.json" {
		return nil, nil
	}
	return []model.Dependency{{Name: "react"}}, nil
}

type readsNone struct{}

func (readsNone) Read(model.Root, string) ([]model.Dependency, error) {
	return nil, errors.New("unread")
}

// TestAPartSeenThatThePinDoesNotHoldIsARow: one row for each such part and
// none for a part the pin holds. Risk: a project takes up a technology and
// its rules apply to nobody, silently.
func TestAPartSeenThatThePinDoesNotHoldIsARow(t *testing.T) {
	t.Parallel()
	l := project.Loaded{Root: "/proj", PinPath: ".gragas/pin.json", Pin: model.Pin{Tags: []string{"part:go"}}}
	signs := []model.Sign{{Part: "go", Pattern: "**/go.mod"}, {Part: "react", Dependency: "react"}}
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"go.mod", "web/package.json"}}
	said := func(s string) string { return s }
	var got []string
	for _, row := range unfollowedParts(l, namesReact{}, signs, tracked, said) {
		got = append(got, row.Msg)
	}
	want := []string{"react: seen in web/package.json (depends on react); the pin does not follow it, so none of its rules applies: add part:react to tags in .gragas/pin.json"}
	if !slices.Equal(got, want) {
		t.Errorf("unfollowedParts = %q, want %q", got, want)
	}
	rows := unfollowedParts(l, readsNone{}, signs, tracked, said)
	if len(rows) != 2 || rows[0].Msg != "read the dependencies of go.mod: unread; no part was looked for in it" {
		t.Errorf("unfollowedParts with no manifest read = %v", rows)
	}
	if rows := unfollowedParts(l, namesReact{}, nil, tracked, said); len(rows) != 0 {
		t.Errorf("unfollowedParts with no signs = %v", rows)
	}
}
