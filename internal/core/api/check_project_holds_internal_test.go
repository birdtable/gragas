package coreapi

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAComputedKeyIsHeldOnlyWhereItWasJudged: a key of gragas's own holds a
// rule in the run that judged it. Planted failure: a rule counted as held
// though the run said it was not checked.
func TestAComputedKeyIsHeldOnlyWhereItWasJudged(t *testing.T) {
	t.Parallel()
	list := &repoRun{}
	list.row(audit.KeyNames, "no list")
	list.cannot(audit.KeyTracked, model.CauseHistory, "no git")
	list.unfolded([]audit.NotChecked{audit.Unjudged(audit.KeyScripts, "no script was judged: a file was not read")})
	repo := list.masked(nil)
	repo.FileSets = []model.FileSetRow{{Rule: "go.layout.1"}}
	for _, c := range []struct {
		rule, key string
		held      bool
	}{
		{"a.b.1", audit.KeyReplace, false},
		// check holds these two by digest and judges neither as a setting
		{"a.b.1", audit.KeyInstalled, false},
		{"a.b.1", audit.KeyPlaced, false},
		{"a.b.1", audit.KeyNames, false},
		{"a.b.1", audit.KeyLink, false},
		{"a.b.1", audit.KeyFold, false},
		{"a.b.1", audit.KeyScripts, false},
		{"a.b.1", audit.KeyDebt, true},
		{"a.b.1", audit.KeyRace, true},
		{"go.layout.1", audit.KeyLayout, true},
		{"go.layout.2", audit.KeyLayout, false},
	} {
		if got := computedHeld(repo, model.RuleID(c.rule), c.key) == ""; got != c.held {
			t.Errorf("%s %s: held = %v, want %v", c.rule, c.key, got, c.held)
		}
	}
}

// TestAWaiverIsOfTheRecordUntilItsDayIsPast: a live waiver is kept with its
// rule, path and day, and one past its day, or of no rule of the book, is not.
// Planted failure: a waiver that ended still counted by status.
func TestAWaiverIsOfTheRecordUntilItsDayIsPast(t *testing.T) {
	t.Parallel()
	var l project.Loaded
	for _, w := range [][2]string{{"a.b.1", "2026-12-31"}, {"a.b.1", "2026-01-01"}, {"a.b.9", "2026-12-31"}} {
		l.Pin.Skips = append(l.Pin.Skips, skipAt(w[0], "x", w[1]))
	}
	// a line with no until is no waiver: it is a row of what is left out, one a
	// folder, and a line with until is none of those
	l.Pin.Skips = append(l.Pin.Skips, skipAt("a.b.1", "z", ""), skipAt("a.b.1", "y", ""), skipAt("a.b.9", "y", ""), skipAt("a.b.2", "y", ""))
	from := holdsFrom{book: model.Book{Rules: []model.Rule{{ID: "a.b.1"}, {ID: "a.b.2", Status: model.Retired}}}, date: "2026-06-01", mask: func(s string) string { return s }}
	if got, want := leftForGood(l.Pin.Skips, from), []model.LeftOutRule{{Rule: "a.b.1", Path: "y"}, {Rule: "a.b.1", Path: "z"}}; !slices.Equal(got, want) {
		t.Errorf("leftForGood = %v, want %v", got, want)
	}
	got := liveWaivers(l, from)
	if want := []model.WaivedRule{{Rule: "a.b.1", Path: "x", Until: "2026-12-31"}}; !slices.Equal(got, want) {
		t.Errorf("liveWaivers = %v, want %v", got, want)
	}
}

// TestACheckThatCouldNotCompareLeavesTheRecordAsItWas: it says so and writes
// nothing. Planted failure: an older count taken for this run's, or written
// over with one that left a tool out.
func TestACheckThatCouldNotCompareLeavesTheRecordAsItWas(t *testing.T) {
	t.Parallel()
	for name, from := range map[string]holdsFrom{
		"the readers were refused": {refused: "no"},
		"a plugin was not opened":  {unopened: []model.NotChecked{{Msg: "no"}}},
	} {
		if h := holdsRecord(project.Loaded{}, from); h != nil {
			t.Errorf("%s: a record %v", name, h)
		}
	}
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{".gragas/holds.json": "old\n"})
	row := keepHolds(t.Context(), w.Ports(), project.Loaded{Root: root, Folder: ".gragas"}, ProjectAsk{Files: ProjectNames{Holds: "holds.json"}}, nil)
	if !strings.Contains(row, "was not written") {
		t.Errorf("the row is %q", row)
	}
	if b, err := w.Ports().Tree.Read(root, ".gragas/holds.json"); err != nil || string(b) != "old\n" {
		t.Errorf("the record is %q, %v", b, err)
	}
}

// TestABindingNoReadSpokeOfIsNotHeld: a package whose config was not read
// leaves the key open, whatever another package holds.
func TestABindingNoReadSpokeOfIsNotHeld(t *testing.T) {
	t.Parallel()
	a, b := audit.Binding{Rule: "a.1", Tool: "linter", Key: "k"}, audit.Binding{Rule: "a.2", Tool: "linter", Key: "k"}
	got := unspoken([]audit.Binding{a, b}, []audit.Judged{{Rule: "a.1", Tool: "linter", Key: "k"}})
	if len(got) != 1 || got[0].Rule != "a.2" || got[0].Why != whyUncompared {
		t.Errorf("unspoken = %v, want a.2 alone, uncompared", got)
	}
}

// TestTheOwnersFileIsOneTheRecordIsJudgedBy: a line of it turns a weaker
// exception into one that is given.
func TestTheOwnersFileIsOneTheRecordIsJudgedBy(t *testing.T) {
	t.Parallel()
	got := fixedJudgedBy(project.Loaded{Folder: ".gragas"}, ProjectNames{Owners: "owners.json"})
	if !slices.Contains(got, ".gragas/owners.json") {
		t.Errorf("judged by %v, not the owners file", got)
	}
}

// Planted failure: a rule counted as held by a run nobody asks for, by one of
// two rows, or where the judge could not compare all of it.
func TestARecordedBindingIsHeldOnlyByTheJudgesWord(t *testing.T) {
	t.Parallel()
	shown := model.RecordedRow{Rule: "a.b.1", Asked: true, State: model.RecordedIsShown}
	silent, fault := shown, shown
	silent.Asked, fault.State = false, model.RecordedIsFault
	for name, c := range map[string]struct {
		from holdsFrom
		held bool
	}{
		"shown":                   {holdsFrom{recorded: []model.RecordedRow{shown}}, true},
		"no row":                  {holdsFrom{}, false},
		"of another rule":         {holdsFrom{recorded: []model.RecordedRow{{Rule: "a.b.2", Asked: true, State: model.RecordedIsShown}}}, false},
		"not asked for":           {holdsFrom{recorded: []model.RecordedRow{silent}}, false},
		"one of two runs a fault": {holdsFrom{recorded: []model.RecordedRow{shown, fault}}, false},
		"compared in part":        {holdsFrom{recorded: []model.RecordedRow{shown}, partly: []string{"a.b.1"}}, false},
	} {
		got := notHeldIn(c.from)("a.b.1", model.Binding{Tool: audit.Program, Key: "record-store-mutation-1"})
		if (got == "") != c.held {
			t.Errorf("%s: %q, want held %v", name, got, c.held)
		}
	}
}

// Planted failure: a record that leaves out a group of a set, or writes a place
// nobody filled.
func TestTheRecordSaysThePlacesTheProjectFilled(t *testing.T) {
	t.Parallel()
	book := model.Book{Vocabulary: model.Vocabulary{Places: []model.Place{
		{ID: "layers", Shape: "sets", Example: `{"domain":["d/**"],"ports":["p/**"]}`},
		{ID: "docs", Example: `["docs/**"]`},
		{ID: "unfilled", Example: `["x/**"]`},
	}}}
	got, err := filledPlaces(book, map[string]any{
		"layers": map[string]any{"ports": []any{"internal/port/**"}, "domain": []any{"internal/core/**"}},
		"docs":   []any{"pages/**"},
	}, func(s string) string { return s })
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, p := range got {
		said = append(said, p.Place+"="+strings.Join(p.Values, ","))
	}
	want := []string{"docs=pages/**", "layers.domain=internal/core/**", "layers.ports=internal/port/**"}
	if !slices.Equal(said, want) {
		t.Errorf("places %q, want %q", said, want)
	}
}
