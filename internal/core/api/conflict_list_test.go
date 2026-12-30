package coreapi_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// conflictRules is a rules file of four trial rules on lint-a: go.errors.1 and
// .2 set the entry wrap to different severities, and .3 and .4 hold the entry
// cause at the same value.
func conflictRules() []model.Rule {
	rule := func(id model.RuleID, statement string, strength model.Strength, target model.TargetType, key string, severity model.Severity, at model.RunPoint) model.Rule {
		return model.Rule{ID: id, Statement: statement, Strength: strength, Status: model.Trial, Origin: model.Authored,
			Bindings: []model.Binding{{Tool: "lint-a", Target: target, Key: key, Severity: severity, Rung: 1, RunPoint: at}}}
	}
	return []model.Rule{
		rule("go.errors.1", "Wrap an error.", model.Must, model.TargetSource, "wrap", model.SeverityError, model.RunEdit),
		rule("go.errors.2", "Wrap it quietly.", model.Should, model.TargetSource, "wrap", model.SeverityWarning, model.RunEdit),
		rule("go.errors.3", "Name the cause.", model.Should, model.TargetConfig, "cause", model.SeverityWarning, model.RunCommit),
		rule("go.errors.4", "Say why.", model.May, model.TargetConfig, "cause", model.SeverityWarning, model.RunCommit),
	}
}

// conflictBook is the book of conflictRules, changed by edit, as its table
// files.
func conflictBook(edit ...func(*model.Book)) map[string]string {
	return tableBook("", append([]func(*model.Book){func(b *model.Book) { b.Rules = conflictRules() }}, edit...)...)
}

// TestListConflictsListsTheEntryTwoRulesSetDifferentlyAndNotTheOneTheyShare:
// wrap differs in severity between go.errors.1 and .2; cause is held by two
// rules at the same value and is no conflict. The word is findings while one is
// open. The plant is the same book with the second rule's severity made the
// first's, which leaves nothing and ends done.
func TestListConflictsListsTheEntryTwoRulesSetDifferentlyAndNotTheOneTheyShare(t *testing.T) {
	t.Parallel()
	w, root := listWorld(t, conflictBook())
	l, err := coreapi.ListConflicts(context.Background(), w.Ports(), root)
	if err != nil || len(l.Conflicts) != 1 {
		t.Fatalf("ListConflicts = %+v, %v; want the one conflict", l, err)
	}
	c := l.Conflicts[0]
	if c.Entry.Key != "wrap" || !slices.Equal(c.Differs, []string{model.DiffSeverity}) || !c.Open() || l.Word() != model.Findings {
		t.Errorf("conflict = %+v, word %s; want wrap, differing in severity, open, findings", c, l.Word())
	}
	d := coreapi.ConflictsDocument(l)
	if d.Command != "conflicts" || d.Word != "findings" || d.Open != 1 || d.Resolved != 0 || len(d.Resolutions) != 3 || d.Contract != model.ContractVersion {
		t.Errorf("document = %+v", d)
	}
	files := conflictBook(func(b *model.Book) { b.Rules[1].Bindings[0].Severity = model.SeverityError })
	w, root = listWorld(t, files)
	l, err = coreapi.ListConflicts(context.Background(), w.Ports(), root)
	if err != nil || len(l.Conflicts) != 0 || l.Word() != model.Done {
		t.Fatalf("the plant: %+v, %v; want no conflict and done", l, err)
	}
	if d := coreapi.ConflictsDocument(l); d.Word != "done" || d.Conflicts == nil || len(d.Resolutions) != 0 || d.Resolutions == nil {
		t.Errorf("the empty document = %+v; want done, empty lists and no resolution said", d)
	}
}

// TestConflictsSARIFHasAResultForEachOpenConflictAndNoneForAResolvedOne.
func TestConflictsSARIFHasAResultForEachOpenConflictAndNoneForAResolvedOne(t *testing.T) {
	t.Parallel()
	w, root := listWorld(t, conflictBook())
	l, err := coreapi.ListConflicts(context.Background(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := coreapi.ConflictsSARIF(l, "v1.2.3")
	if err != nil || strings.Count(string(doc), `"ruleId"`) != 1 || !strings.Contains(string(doc), model.ConflictsCheck) ||
		!strings.Contains(string(doc), "go.errors.1 and go.errors.2") {
		t.Fatalf("SARIF = %s, %v; want one result naming both rules", doc, err)
	}
	l.Conflicts[0].Winner = "go.errors.1"
	doc, err = coreapi.ConflictsSARIF(l, "v1.2.3")
	if err != nil || strings.Count(string(doc), `"ruleId"`) != 0 {
		t.Errorf("a resolved conflict SARIF = %s, %v; want no result", doc, err)
	}
}

// TestListConflictsRefusesAFolderWithNoRulebookAndOneWithFindings: as
// ListTools does.
func TestListConflictsRefusesAFolderWithNoRulebookAndOneWithFindings(t *testing.T) {
	t.Parallel()
	w, root := listWorld(t, map[string]string{"README.md": "x"})
	if _, err := coreapi.ListConflicts(context.Background(), w.Ports(), root); !errors.Is(err, coreapi.ErrNoBook) {
		t.Errorf("no rulebook: %v; want ErrNoBook", err)
	}
	files := conflictBook()
	files["rulebook.json"] = strings.Replace(files["rulebook.json"], `"name":`, `"name":"a","name":`, 1)
	w, root = listWorld(t, files)
	var f *coreapi.FindingsError
	if _, err := coreapi.ListConflicts(context.Background(), w.Ports(), root); !errors.As(err, &f) || f.Count < 1 {
		t.Errorf("a finding: %v; want a FindingsError", err)
	}
}

// TestListConflictsHidesALoginInAnEntryAndItsSides: a login in the key two
// rules share, in a side's value or in its options, a key of them too, is in no
// form of the listing, and a value and options with none are as the file holds
// them.
//
// Risk: a password of a file of the rulebook in a listing.
func TestListConflictsHidesALoginInAnEntryAndItsSides(t *testing.T) {
	t.Parallel()
	const login, hid = "someone:zq12pw@host.example", "(not shown: it may hold a login)"
	for name, c := range map[string]struct {
		put                 func(*model.Binding)
		key, value, options any
	}{
		"the key":             {func(b *model.Binding) { b.Key, b.Value = login, int64(3) }, hid, int64(3), map[string]any(nil)},
		"the value":           {func(b *model.Binding) { b.Value = login }, "wrap", hid, map[string]any(nil)},
		"a mapping":           {func(b *model.Binding) { b.Value = map[string]any{"mode": login} }, "wrap", hid, map[string]any(nil)},
		"an option":           {func(b *model.Binding) { b.Options = map[string]any{"mode": login} }, "wrap", nil, map[string]any{hid: true}},
		"a name of an option": {func(b *model.Binding) { b.Options = map[string]any{login: "lax"} }, "wrap", nil, map[string]any{hid: true}},
		"none": {func(b *model.Binding) {
			b.Value, b.Options = map[string]any{"mode": "lax"}, map[string]any{"depth": int64(2)}
		},
			"wrap", map[string]any{"mode": "lax"}, map[string]any{"depth": int64(2)}},
	} {
		files := conflictBook(func(b *model.Book) {
			c.put(&b.Rules[0].Bindings[0])
			c.put(&b.Rules[1].Bindings[0])
		})
		w, root := listWorld(t, files)
		l, err := coreapi.ListConflicts(context.Background(), w.Ports(), root)
		if err != nil || len(l.Conflicts) != 1 || len(l.Conflicts[0].Sides) != 2 {
			t.Errorf("%s: ListConflicts = %+v, %v; want the one conflict of two sides", name, l, err)
			continue
		}
		if got := l.Conflicts[0].Entry.Key; got != c.key {
			t.Errorf("%s: the key is said %q, want %q", name, got, c.key)
		}
		for i, s := range l.Conflicts[0].Sides {
			l.Conflicts[0].Sides[i].Ref = model.BindingRef{} // it is in no form of the listing
			if !reflect.DeepEqual(s.Value, c.value) || !reflect.DeepEqual(s.Options, c.options) {
				t.Errorf("%s: a side is said %#v with %#v, want %#v with %#v", name, s.Value, s.Options, c.value, c.options)
			}
		}
		sarif, err := coreapi.ConflictsSARIF(l, "v1.0.0")
		if text := fmt.Sprintf("%+v", coreapi.ConflictsDocument(l)) + string(sarif); err != nil || strings.Contains(text, "zq12pw") {
			t.Errorf("%s: the document and the findings, %v:\n%s", name, err, text)
		}
	}
}
