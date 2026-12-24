package coreapi_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
)

// bundleDoesNotHold is each field of a book that a release's bundle, read
// back, gives otherwise than the book it was made from, with why. A field
// under a listed one is not listed again.
func bundleDoesNotHold() map[string]string {
	return map[string]string{
		"Book.Identity.Extends.SourceRefused": "set only by a read of a bundle whose source is in another form",
		// Derived by a load, or held by a book loaded from tables alone.
		"Book.Rules[].Standing": "derived from the grid, not written by the owners",
		"Book.Rules[].Tags":     "held by a book loaded from tables, whose tags build the bundle's structure",
		"Book.Vocabulary":       "held by a book loaded from tables, whose tags build the bundle's structure",
		"Book.Clashed":          "a finding of the load, which belongs to the source and not to a release",
		// The n of the tables' rows: a query of a release places them itself.
		"Book.Rules[].Bindings[].Place": "a bundle lists a rule's bindings in order and holds no n",
		// Held by the tables, which a release is.
		"Book.Rules[].Bindings[].Fills":  "what a project fills is in the rule's line, which a release holds",
		"Book.Rules[].Bindings[].Misses": "what a binding misses is in the rule's line, which a release holds",
		"Book.ToolParts":                 "the parts of a tool are in the tools table, which a release holds",
		"Book.Signs":                     "the signs of a part are in the tag tables, which a release holds",
		// No place in the contract.
		"Book.Identity.Budgets":                          "the prose lint's, run on the source",
		"Book.Identity.CommittedGenerated":               "the source repository's generated files",
		"Book.Identity.PresetsInTree":                    "whether the source repository's tree keeps them; a project keeps its own",
		"Book.Identity.Governance.CheckerProof":          "no place in the contract",
		"Book.Identity.Governance.CheckerPublishers":     "no place in the contract",
		"Book.Identity.Governance.CheckerSecondReviewer": "no place in the contract",
		// In the bundle, not read back.
		"Book.Identity.Licences":                    "no command reads it in a project",
		"Book.Identity.Language":                    "no command reads it in a project",
		"Book.Identity.Owners":                      "no command reads it in a project",
		"Book.Identity.Governance.Contribution":     "no command reads it in a project",
		"Book.Identity.Governance.DecisionRequired": "no command reads it in a project",
		"Book.Identity.Governance.TrialReleases":    "no command reads it in a project",
		"Book.Identity.Governance.ReviewDays":       "no command reads it in a project",
		"Book.Identity.Format":                      "no command reads it in a project",
		"Book.Identity.Imports":                     "a release holds what it imports already",
		"Book.Structure.Format":                     "no command reads it in a project",
		"Book.Structure.Layers[].Aliases":           "no command reads it in a project",
		"Book.Structure.Layers[].Parts[].Aliases":   "no command reads it in a project",
		"Book.Structure.Layers[].Parts[].Owners":    "no command reads it in a project",
		"Book.Structure.Layers[].Parts[].Concerns":  "no command reads it in a project",
		"Book.Structure.Kinds[].Description":        "no command reads it in a project",
		"Book.Anchors":                              "no command reads it in a project",
		"Book.Rules[].Owner":                        "no command reads it in a project",
		"Book.Rules[].ReviewBy":                     "no command reads it in a project",
		"Book.Rules[].Sources":                      "no command reads it in a project",
		"Book.Sources":                              "no command reads it in a project",
		"Book.RuleMaps":                             "no command reads it in a project",
		"Book.History":                              "read by a rulebook's own explain alone",
		// In the bundle in another shape.
		"Book.Rules[].Relations.Relates":  "the bundle writes relates and depends as one kind, see_also",
		"Book.Rules[].Relations.Depends":  "the bundle writes relates and depends as one kind, see_also",
		"Book.Decisions[].Cites.Bindings": "the bundle names the entry and not the rule, so no winner of a conflict (a project reports it)",
	}
}

// TestABundleReadBackHoldsItsBook builds a bundle from the fixture rulebook,
// reads it back as a project's command does, and compares each field of the
// model's book. Risk: a release that drops a field answers a project
// otherwise than the rulebook's source does, and no test says so. A field of
// the model that the book below sets nowhere fails too, so a new one is
// either carried or listed.
func TestABundleReadBackHoldsItsBook(t *testing.T) {
	t.Parallel()
	b, _ := fixtureAssembled(t, "parity/repo", true)
	// Two names out of order: the list is carried as the book holds it.
	b.Book.Identity.HandWrittenPresets = []string{"lint-b", "lint-a"}
	b.Book.Identity.PresetsInTree = new(false)
	b.Book.Identity.Settings = &model.AuthoredSettings{AgentsMaxFileBytes: 8192}
	b.Book.Exclusions = []model.Exclusion{{
		Overlay: "fixture-base", Rule: "base.errors.1", Number: 1, Decision: "wrap-errors", Who: "alex", When: "2026-01-02",
		Lifted: &model.Lifted{Decision: "wrap-errors", Who: "alex", When: "2026-02-03"},
	}}
	b.Book.Rules[0].Bindings[0].Place = 1
	doc, err := contract.BundleDoc(b)
	if err != nil {
		t.Fatalf("BundleDoc: %v", err)
	}
	source, read := b.Book, coreapi.BundleBook(doc)
	// A bundle lists rules by id, and gives a rule with no reasoning an empty one.
	source.Rules = slices.Clone(source.Rules)
	slices.SortFunc(source.Rules, func(a, c model.Rule) int { return strings.Compare(string(a.ID), string(c.ID)) })
	for i := range source.Rules {
		if source.Rules[i].Reasoning == nil {
			source.Rules[i].Reasoning = &model.Reasoning{}
		}
	}
	set, differs := map[string]bool{}, map[string]string{}
	mark(reflect.ValueOf(source), "Book", set)
	compare(reflect.ValueOf(source), reflect.ValueOf(read), "Book", differs)
	used := map[string]bool{}
	for path, got := range differs {
		if listed := listedAt(path); listed != "" {
			used[listed] = true
			continue
		}
		t.Errorf("%s read from the bundle differs from the source's (%s): carry it, or list it with why", path, got)
	}
	for path := range bundleDoesNotHold() {
		if !used[path] && set[path] {
			t.Errorf("%s is listed as not held, and reads back as the source has it: take it off the list", path)
		}
	}
	unset(t, reflect.TypeFor[model.Book](), "Book", set)
}

// listedAt is the listed path that path is or lies under, "" for none.
func listedAt(path string) string {
	for listed := range bundleDoesNotHold() {
		rest, ok := strings.CutPrefix(path, listed)
		if ok && (rest == "" || rest[0] == '.' || rest[0] == '[') {
			return listed
		}
	}
	return ""
}

// mark records each path under v that holds a value.
func mark(v reflect.Value, path string, set map[string]bool) {
	if !v.IsZero() {
		set[path] = true
	}
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			mark(v.Elem(), path, set)
		}
	case reflect.Slice:
		for i := range v.Len() {
			mark(v.Index(i), path+"[]", set)
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if f := v.Type().Field(i); f.IsExported() {
				mark(v.Field(i), path+"."+f.Name, set)
			}
		}
	}
}

// unset fails for each field at or under path, listed ones aside, that the
// source book sets in no place: the comparison says nothing of it.
func unset(t *testing.T, of reflect.Type, path string, set map[string]bool) {
	t.Helper()
	if _, listed := bundleDoesNotHold()[path]; listed {
		return
	}
	if !set[path] {
		t.Errorf("the source book sets no %s: set it in this test, so that it is compared", path)
		return
	}
	switch of.Kind() {
	case reflect.Pointer:
		unset(t, of.Elem(), path, set)
	case reflect.Slice:
		if of.Elem().Kind() == reflect.Struct {
			unset(t, of.Elem(), path+"[]", set)
		}
	case reflect.Struct:
		for f := range of.Fields() {
			if f.IsExported() {
				unset(t, f.Type, path+"."+f.Name, set)
			}
		}
	}
}

// compare records each path at which b differs from a, with both values.
func compare(a, b reflect.Value, path string, differs map[string]string) {
	note := func() {
		x, _ := json.Marshal(a.Interface())
		y, _ := json.Marshal(b.Interface())
		if _, ok := differs[path]; !ok {
			differs[path] = clip(string(x)) + " | " + clip(string(y))
		}
	}
	switch a.Kind() {
	case reflect.Pointer:
		if a.IsNil() != b.IsNil() {
			note()
		} else if !a.IsNil() {
			compare(a.Elem(), b.Elem(), path, differs)
		}
	case reflect.Slice:
		if a.Len() != b.Len() {
			note()
			return
		}
		for i := range a.Len() {
			compare(a.Index(i), b.Index(i), path+"[]", differs)
		}
	case reflect.Struct:
		for i := range a.NumField() {
			if f := a.Type().Field(i); f.IsExported() {
				compare(a.Field(i), b.Field(i), path+"."+f.Name, differs)
			}
		}
	default:
		x, _ := json.Marshal(a.Interface())
		y, _ := json.Marshal(b.Interface())
		if string(x) != string(y) {
			note()
		}
	}
}

func clip(s string) string { return s[:min(len(s), 90)] }
