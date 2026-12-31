package coreapi_test

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// companyBase is a release of the rulebook company with a rule of a value and
// one more.
func companyBase() map[string]string {
	base := proveBookValue()
	base.Identity.Name, base.Identity.Version = "company", "0.9.0"
	released := porttest.BookFiles(base)
	released["pairs/go.errors.1/1/good.go"] = "package x\n"
	released["pairs/go.errors.1/1/bad.go"] = "package x // bad\n"
	return released
}

// linedWorld is the world of the rulebook name at version, with no rule of its
// own, that stands on the release base with lines, the members of its
// rulebook.json.
func linedWorld(t *testing.T, base map[string]string, name, version, lines string) (proveWorld, coreapi.Releases) {
	t.Helper()
	pw, releases := overTheBase(t, base, func(*model.Book) {})
	file, ok := pw.w.File(pw.root, "book/rulebook.json")
	if !ok {
		t.Fatal("no book/rulebook.json")
	}
	var head map[string]any
	if err := json.Unmarshal([]byte(file), &head); err != nil {
		t.Fatal(err)
	}
	head["name"], head["version"] = name, version
	if tested, ok := head["tested"].(map[string]any); ok {
		tested["min_engine"] = "0.13.0"
	}
	data, err := json.Marshal(head)
	if err != nil {
		t.Fatal(err)
	}
	file = strings.Replace(string(data), "{", "{"+lines, 1) + "\n"
	pw.w.Seed(string(pw.root), map[string]string{"book/rulebook.json": file})
	return pw, releases
}

// releasedLined are the files of the release of linedWorld.
func releasedLined(t *testing.T, base map[string]string, name, version, lines string) map[string]string {
	t.Helper()
	pw, releases := linedWorld(t, base, name, version, lines)
	plan, err := coreapi.PlanRelease(t.Context(), pw.ports, planAsk(t, pw.root, releases))
	if err != nil || len(plan.Refused) > 0 {
		t.Fatalf("PlanRelease: %+v, %v", plan.Refused, err)
	}
	files := map[string]string{}
	for _, f := range plan.Files {
		files[f.Path] = string(f.Data)
	}
	return files
}

const (
	changedToFalse = `"change":[{"rule":"go.errors.1","value":false,"reason":"the wrapper does it"}],`
	changedBack    = `"change":[{"rule":"go.errors.1","value":true,"reason":"the wrapper is gone"}],`
	leftOutLine    = `"skip":[{"rule":"go.errors.2","reason":"ours differs"}],`
	loweredLine    = `"level":[{"for":"rule:go.errors.1","is":"warn","reason":"old code"}],`

	fromLine  = "comes from the rulebook company"
	falseLine = "middle changed lint-a wrap-errors from true to false because the wrapper does it"
	backLine  = "top changed lint-a wrap-errors from false to true because the wrapper is gone"
	levelLine = "middle changed the level from that of its checks to warn because old code"
)

func explainedOf(t *testing.T, pw proveWorld, releases coreapi.Releases, namesFile string, ids ...string) model.Explained {
	t.Helper()
	ask := coreapi.ExplainAsk{Contracts: pw.ports.Schema, Releases: releases, NamesFile: namesFile}
	var got model.Explained
	var err error
	if len(ids) == 1 {
		got, err = coreapi.ExplainRule(t.Context(), pw.ports, pw.root, ids[0], ask)
	} else {
		got, err = coreapi.ExplainRules(t.Context(), pw.ports, pw.root, ids, ask)
	}
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// TestExplainNamesTheBaseARuleComesFromAndEachChange: in the folder of a
// rulebook on a base, and on a base of a base, a rule says where it comes from
// and each change of it, the lowest first; an entry of a tool says the same.
// Risk: a value a rulebook changed reads as the public one.
func TestExplainNamesTheBaseARuleComesFromAndEachChange(t *testing.T) {
	t.Parallel()
	t.Run("two layers", func(t *testing.T) {
		t.Parallel()
		pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", changedToFalse)
		got := explainedOf(t, pw, releases, "", "go.errors.1")
		if want := []string{fromLine, falseLine}; len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Base, want) {
			t.Fatalf("rules = %+v, want the lines %q", got.Rules, want)
		}
		entry, err := coreapi.ExplainEntry(t.Context(), pw.ports, pw.root, "lint-a", "wrap-errors", coreapi.ExplainAsk{Contracts: pw.ports.Schema, Releases: releases})
		if err != nil || len(entry.Rules) != 1 || !slices.Equal(entry.Rules[0].Base, got.Rules[0].Base) {
			t.Errorf("entry = %+v, %v; want the same lines", entry.Rules, err)
		}
	})
	t.Run("three layers", func(t *testing.T) {
		t.Parallel()
		middle := releasedLined(t, companyBase(), "middle", "0.13.0", changedToFalse)
		pw, releases := linedWorld(t, middle, "top", "0.14.0", changedBack)
		got := explainedOf(t, pw, releases, "", "go.errors.1")
		if want := []string{fromLine, falseLine, backLine}; len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Base, want) {
			t.Errorf("rules = %+v, want the lines %q", got.Rules, want)
		}
	})
	t.Run("a level", func(t *testing.T) {
		t.Parallel()
		pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", loweredLine)
		got := explainedOf(t, pw, releases, "", "go.errors.1")
		if want := []string{fromLine, levelLine}; len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Base, want) {
			t.Errorf("rules = %+v, want the lines %q", got.Rules, want)
		}
	})
	t.Run("a base taken as it is", func(t *testing.T) {
		t.Parallel()
		pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", "")
		got := explainedOf(t, pw, releases, "", "go.errors.1")
		if want := []string{fromLine}; len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Base, want) {
			t.Errorf("rules = %+v, want the lines %q", got.Rules, want)
		}
	})
}

// TestExplainAnswersARuleARulebookOnTheWayLeftOut: a rule left out is answered
// with the rulebook and its reason, alone or beside another; a rule no
// rulebook holds is still unknown.
// Risk: a rule the company left out reads as a mistyped id.
func TestExplainAnswersARuleARulebookOnTheWayLeftOut(t *testing.T) {
	t.Parallel()
	const want = "go.errors.2 was left out by middle because ours differs"
	pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", leftOutLine)
	if got := explainedOf(t, pw, releases, "", "go.errors.2"); len(got.Rules) != 0 || !slices.Equal(got.LeftOut, []string{want}) {
		t.Errorf("got %+v, want %q", got, want)
	}
	if got := explainedOf(t, pw, releases, "", "go.errors.1", "go.errors.2"); len(got.Rules) != 1 || !slices.Equal(got.LeftOut, []string{want}) {
		t.Errorf("got %+v, want the one rule and %q", got, want)
	}
	_, err := coreapi.ExplainRule(t.Context(), pw.ports, pw.root, "go.errors.9", coreapi.ExplainAsk{Contracts: pw.ports.Schema, Releases: releases})
	if err == nil {
		t.Error("a rule no rulebook holds was answered")
	}
}

// TestExplainSaysTheValueTheExamplesWereProvenAt: where the examples hold at
// the base's value only, explain says they were proven there and not at the
// value in force.
// Risk: a changed value reads as proven.
func TestExplainSaysTheValueTheExamplesWereProvenAt(t *testing.T) {
	t.Parallel()
	pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", changedToFalse)
	pw.steps.bads = []string{"", atBaseFinding}
	ask := proveAsk(pw.root, true)
	ask.Releases = releases
	if proved, err := coreapi.Prove(t.Context(), pw.ports, ask); err != nil || len(proved.AtBase) != 1 {
		t.Fatalf("Prove: %+v, %v", proved, err)
	}
	got := explainedOf(t, pw, releases, "", "go.errors.1")
	want := []string{fromLine, falseLine, "the examples of lint-a wrap-errors were proven at true, not at false, the value of the rulebook middle"}
	if len(got.Rules) != 1 || !slices.Equal(got.Rules[0].Base, want) {
		t.Errorf("rules = %+v, want the lines %q", got.Rules, want)
	}
}

// TestExplainHidesAListedNameAndEscapesTheWordsOfABase: a reason of a base
// reaches the screen without a listed name and without a control byte.
// Risk: another rulebook's text writes to the terminal, or says a name the
// project may not show.
func TestExplainHidesAListedNameAndEscapesTheWordsOfABase(t *testing.T) {
	t.Parallel()
	lines := `"skip":[{"rule":"go.errors.2","reason":"` + madeUpName + ` differs"}],` +
		`"change":[{"rule":"go.errors.1","value":false,"reason":"the \u202e wrapper does it"}],`
	pw, releases := linedWorld(t, companyBase(), "middle", "0.13.0", lines)
	pw.w.SeedOutside("/names", madeUpHash())
	got := explainedOf(t, pw, releases, "/names", "go.errors.1", "go.errors.2")
	said := strings.Join(got.LeftOut, "\n")
	for _, r := range got.Rules {
		said += "\n" + strings.Join(r.Base, "\n")
	}
	if strings.Contains(said, madeUpName) || strings.Contains(said, "\u202e") || !strings.Contains(said, "wrapper does it") || !strings.Contains(said, "<name>") {
		t.Errorf("said %q, want both reasons with the name hidden and the byte escaped", said)
	}
}

// TestExplainInAProjectReadsTheRowsOfTheReleaseOnABase: in a project that
// follows a release over a base, a rule says where it comes from, what was
// changed and why and what was proven, and a left out rule says who left it
// out. The pin's own change line sets the value back, so no line of the base
// says which value is in force.
// Risk: the project that is held to the value never learns it was changed.
func TestExplainInAProjectReadsTheRowsOfTheReleaseOnABase(t *testing.T) {
	t.Parallel()
	files := releasedLined(t, companyBase(), "example", "0.9.0", changedToFalse+leftOutLine+loweredLine)
	proven := strings.Replace(files["differences.json"], `"is": false`, `"is": false, "proven_at": true`, 1)
	if proven == files["differences.json"] {
		proven = strings.Replace(proven, `"is":false`, `"is":false,"proven_at":true`, 1)
	}
	if proven == files["differences.json"] {
		t.Fatalf("no row to prove: %s", proven)
	}
	files["differences.json"] = proven
	pin, err := project.RenderPin(model.Pin{Rulebook: "example", Source: explainSource, Version: "0.9.0", Tags: model.DeclaredTags([]string{"go"}, nil), Format: 1})
	if err != nil {
		t.Fatal(err)
	}
	e := explainWorldOf(t, func(release map[string]string) {
		pkg := release["package.json"]
		clear(release)
		maps.Copy(release, files)
		release["package.json"] = pkg
	}, map[string]string{".gragas/pin.json": strings.Replace(string(pin), "{",
		`{"change": [{"rule": "go.errors.1", "value": true, "reason": "ours"}],`, 1)})
	e.ReadTables(coreapi.LoadQueries())
	e.SeedSchemas(append(allSchemas(), "v3/identity.schema.json", "v3/document-grid.schema.json", "v3/document-changelog.schema.json")...)
	got, err := e.explain(t, "", "go.errors.1")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{fromLine,
		"example changed lint-a wrap-errors from true to false because the wrapper does it",
		"example changed the level from that of its checks to warn because old code",
		"the examples of lint-a wrap-errors were proven at true, not at false, the value of the rulebook example"}
	if !slices.Equal(got.Base, want) {
		t.Errorf("base = %q, want %q", got.Base, want)
	}
	left, err := e.explain(t, "", "go.errors.2")
	if err != nil {
		t.Fatal(err)
	}
	if want := "left out by example because ours differs"; left.LeftOut != want || left.Subject != model.SubjectRule || len(left.Observations) != 0 {
		t.Errorf("got %+v, want %q", left, want)
	}
}
