package coreapi_test

import (
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// generatedWorld seeds the example book with the rules.json and ids.lock
// given, "" for none.
func generatedWorld(t *testing.T, name, rules, rulesJSON, lock string) (*porttest.World, model.Root) {
	t.Helper()
	w := porttest.NewWorld(t)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
	files := map[string]string{"book/rulebook.yaml": bookIdentity, "book/structure.yaml": bookStructure, "book/language/go/rules/errors.yaml": rules}
	if rulesJSON != "" {
		files["book/rules.json"] = rulesJSON
	}
	if lock != "" {
		files["book/ids.lock"] = lock
	}
	return w, w.Seed(name, files)
}

// TestStaleGeneratedMakesTheFilesFromTheSourcesAndComparesThem: the files the
// sources make are current; a missing one, one that is not what they make and
// one left from before a rule was edited are each refused, and a refusal
// carries the bytes that replace the file.
func TestStaleGeneratedMakesTheFilesFromTheSourcesAndComparesThem(t *testing.T) {
	t.Parallel()
	w, root := generatedWorld(t, "none", bookRules, "", "")
	made, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root)
	if err != nil || len(made) != 2 || made[0].Path != "book/rules.json" || made[1].Path != "book/ids.lock" {
		t.Fatalf("missing generated files: %+v, %v", made, err)
	}
	want, lock := string(made[0].Data), string(made[1].Data)
	for _, has := range []string{`"schema": 3`, `"id": "go.errors.1"`, `"statement": "Wrap an error."`} {
		if !strings.Contains(want, has) {
			t.Errorf("rules.json lacks %s:\n%s", has, want)
		}
	}
	if strings.Contains(want, `"standing"`) {
		t.Errorf("rules.json writes a standing, which is derived where it is read:\n%s", want)
	}
	if !strings.HasSuffix(lock, "\ngo.errors.1\n") {
		t.Errorf("ids.lock lacks the book's id:\n%s", lock)
	}
	for name, tc := range map[string]struct {
		rules, json, lock string
		stale             []string
	}{
		"current":                  {bookRules, want, lock, nil},
		"planted, not what it was": {bookRules, "{}\n", lock, []string{"book/rules.json"}},
		"left from before an edit": {strings.Replace(bookRules, "Wrap an error.", "Wrap every error.", 1), want, lock, []string{"book/rules.json"}},
		"a lock with no id":        {bookRules, want, "# nothing\n", []string{"book/ids.lock"}},
	} {
		w, root := generatedWorld(t, name, tc.rules, tc.json, tc.lock)
		got, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		var paths []string
		for _, o := range got {
			paths = append(paths, o.Path)
		}
		if strings.Join(paths, " ") != strings.Join(tc.stale, " ") {
			t.Errorf("%s: stale %v, want %v", name, paths, tc.stale)
		}
	}
}

// TestTheIDsLockKeepsEveryIDEverIssued: an id the old lock holds stays when
// the book holds it only as an alias, after a renumber, and the ids are
// sorted, each once.
func TestTheIDsLockKeepsEveryIDEverIssued(t *testing.T) {
	t.Parallel()
	renumbered := strings.Replace(bookRules, "  - id: go.errors.1\n", "  - id: go.errors.1\n    aliases: [go.errors.9]\n", 1)
	w, root := generatedWorld(t, "kept", renumbered, "", "# old\ngo.errors.9\ngo.errors.1\n")
	made, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root)
	if err != nil || len(made) != 2 {
		t.Fatalf("%+v, %v", made, err)
	}
	if got := string(made[1].Data); !strings.HasSuffix(got, "\ngo.errors.1\ngo.errors.9\n") || strings.Count(got, "go.errors.1\n") != 1 {
		t.Errorf("ids.lock:\n%s", got)
	}
}

// TestStaleGeneratedRefusesABookWithFindings: nothing is made from a book that
// does not load clean.
func TestStaleGeneratedRefusesABookWithFindings(t *testing.T) {
	t.Parallel()
	w, root := generatedWorld(t, "bad", bookRules+strings.TrimPrefix(bookRules, "format: 3\npart: go\nconcern: errors\nrules:\n"), "", "")
	if got, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root); err == nil {
		t.Errorf("a book with a finding gave %+v and no error", got)
	}
}

// TestCommittedGeneratedSaysWhichFilesGenCheckHolds: with no
// committed_generated both generated files are committed; with
// [ids.lock] rules.json is a build output and ids.lock is still committed,
// and a lock with one line taken out is stale. Risk: a rulebook that keeps
// rules.json out of its tree with a gen --check red on a clean main, or a
// lock no check holds.
func TestCommittedGeneratedSaysWhichFilesGenCheckHolds(t *testing.T) {
	t.Parallel()
	committed := func(identity string, lock string) map[string]bool {
		t.Helper()
		w := porttest.NewWorld(t)
		w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
		files := map[string]string{"book/rulebook.yaml": identity, "book/structure.yaml": bookStructure, "book/language/go/rules/errors.yaml": bookRules}
		if lock != "" {
			files["book/ids.lock"] = lock
		}
		root := w.Seed("committed", files)
		w.Track(root, "book/rulebook.yaml") // rules.json is not tracked
		made, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]bool{}
		for _, o := range made {
			out[o.Path] = o.Committed
		}
		return out
	}
	if got := committed(bookIdentity, ""); !got["book/rules.json"] || !got["book/ids.lock"] {
		t.Errorf("no committed_generated: %v, want both committed", got)
	}
	only := bookIdentity + "committed_generated: [ids.lock]\n"
	got := committed(only, "")
	if c, ok := got["book/rules.json"]; !ok || c {
		t.Errorf("committed_generated [ids.lock]: rules.json %v (made %v), want made and not committed", c, ok)
	}
	if !got["book/ids.lock"] {
		t.Errorf("committed_generated [ids.lock]: ids.lock not committed: %v", got)
	}
	w, root := generatedWorld(t, "lock", bookRules, "", "")
	made, err := coreapi.StaleGenerated(t.Context(), w.Ports(), root)
	if err != nil {
		t.Fatal(err)
	}
	lock := string(made[1].Data)
	if got := committed(only, lock); len(got) != 1 || got["book/ids.lock"] {
		t.Errorf("a current lock: stale %v, want rules.json alone", got)
	}
	short := strings.Replace(lock, "go.errors.1\n", "", 1)
	if got := committed(only, short); !got["book/ids.lock"] {
		t.Errorf("a lock with go.errors.1 taken out: stale %v, want ids.lock stale and committed", got)
	}
}

// TestACommittedRulesJSONCannotBeCalledABuildOutput: a committed_generated
// that leaves out rules.json while the repository tracks it is a finding at
// the key's line, so gen --check cannot be switched off for a file that lands
// as committed. Where rules.json is not tracked, or where there is no history
// to read, the list stands. Risk: one line in rulebook.yaml lets a hand-edited
// rules.json through as if it were generated.
func TestACommittedRulesJSONCannotBeCalledABuildOutput(t *testing.T) {
	t.Parallel()
	identity := bookIdentity + "committed_generated: [ids.lock]\n"
	files := map[string]string{"book/rulebook.yaml": identity, "book/structure.yaml": bookStructure, "book/language/go/rules/errors.yaml": bookRules, "book/rules.json": "{}\n"}
	for _, tc := range []struct {
		name    string
		track   []string
		noGit   bool
		finding bool
	}{
		{"rules.json tracked", []string{"book/rulebook.yaml", "book/rules.json"}, false, true},
		{"rules.json not tracked", []string{"book/rulebook.yaml"}, false, false},
		{"no git", nil, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
			root := w.Seed("tracked", files)
			w.Track(root, tc.track...)
			p := w.Ports()
			if tc.noGit {
				p.History = nil
			}
			_, err := coreapi.StaleGenerated(t.Context(), p, root)
			if !tc.finding {
				if err != nil {
					t.Fatalf("a list that stands: %v", err)
				}
				return
			}
			if _, ok := errors.AsType[*coreapi.FindingsError](err); !ok {
				t.Fatalf("StaleGenerated = %v, want the FindingsError", err)
			}
			rep, err := coreapi.LoadBook(t.Context(), p, root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range rep.Findings {
				if strings.Contains(f.Msg, "committed_generated calls rules.json") {
					got = append(got, f.Fix)
					if f.Line == 0 {
						t.Errorf("finding with no line: %+v", f)
					}
				}
			}
			if len(got) != 1 || !strings.Contains(got[0], "stop tracking book/rules.json") {
				t.Errorf("findings %q, want one that says to list it or stop tracking it", got)
			}
		})
	}
}
