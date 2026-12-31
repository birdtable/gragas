package coreapi_test

import (
	"maps"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// privateBaseExplained holds what explain says in a project of a release over a
// base that is private or not: the reasons of the lines on the base, and a value
// that is a sentence, are said only where the texts are shown.
func privateBaseExplained(t *testing.T, private, marked bool) {
	t.Helper()
	files := releasedLined(t, companyBase(), "example", "0.9.0", strings.NewReplacer(
		"the wrapper does it", marker+" wraps",
		"ours differs", marker+" differs",
		"old code", marker+" is old").Replace(changedToFalse+leftOutLine+loweredLine))
	// no setting of the stand-in base holds words, so the row is given some
	sentence := strings.NewReplacer(`"was": true`, `"was": "a `+marker+` sentence"`, `"was":true`, `"was":"a `+marker+` sentence"`)
	files["differences.json"] = sentence.Replace(files["differences.json"])
	if private {
		files["rulebook.json"] = strings.Replace(files["rulebook.json"], "{", `{"private": true,`, 1)
	}
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go"}, nil), Format: 1, Private: marked})
	if err != nil {
		t.Fatal(err)
	}
	e := explainWorldOf(t, func(release map[string]string) {
		pkg := release["package.json"]
		clear(release)
		maps.Copy(release, files)
		release["package.json"] = pkg
	}, map[string]string{".gragas/pin.json": string(pin)})
	e.ReadTables(coreapi.LoadQueries())
	e.SeedSchemas(append(allSchemas(), "v3/identity.schema.json", "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	for _, id := range []string{"go.errors.1", "go.errors.2"} {
		got, err := e.explain(t, "", id)
		if err != nil {
			t.Fatal(err)
		}
		said := printed(t, got)
		if shown := !private || marked; strings.Contains(said, marker) != shown {
			t.Errorf("private %v, marked %v: explain %s says %s", private, marked, id, said)
		}
		// who changed or left out the rule is said either way
		if !strings.Contains(said, "example changed") && !strings.Contains(said, "left out by example") {
			t.Errorf("private %v, marked %v: explain %s names no change: %s", private, marked, id, said)
		}
	}
}

// privateLockChecked holds what check says of a locked rule that a line of
// allow opens for the project: the line's reason is a text of the rulebook.
func privateLockChecked(t *testing.T, private, marked bool) {
	t.Helper()
	rules := goRules(rule("go.errors.1", "active", "gragas", "record-store-mutation-1"))
	w, l := projectOf(t, rules, map[string]string{"a.go": "package p\n"}, "go")
	w.Seed("book", projBook(rules, func(b *model.Book) {
		b.Identity.Private = private
		b.Identity.Lock = []string{"go.errors.1"}
		b.Identity.Allow = []model.Allow{{Rule: "go.errors.1", Project: "proj", Reason: marker + " opens it", Until: "2999-01-01"}}
	}))
	l.Pin.Name, l.Pin.Private = "proj", marked
	got, err := checkIn(t, w, l, asked())
	if err != nil {
		t.Fatal(err)
	}
	said := printed(t, coreapi.ProjectDocOf(got, got.Word())) + printed(t, got)
	if !strings.Contains(said, "opened for this project until 2999-01-01") {
		t.Errorf("private %v, marked %v: check says nothing of the line of allow: %s", private, marked, said)
	}
	if shown := !private || marked; strings.Contains(said, marker) != shown {
		t.Errorf("private %v, marked %v: check says %s", private, marked, said)
	}
}
