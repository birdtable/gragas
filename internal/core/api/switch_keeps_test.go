package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// TestASwitchKeepsWhatTheOtherRulebooksHold: a switch of one of several
// rulebooks leaves the rows that wait and the old findings of the others, each
// under the id its rule has after the move, a shared rule's too, and drops the
// rows of the rulebook left. Risk: a looser value nobody took comes into force,
// or the record of a shared rule excuses findings of the rule that arrives.
func TestASwitchKeepsWhatTheOtherRulebooksHold(t *testing.T) {
	t.Parallel()
	const shared = "std.errors.3"
	apart := string(secondBook(t).Rules[1].ID)
	for name, c := range map[string]struct {
		left     string
		third    func() model.Book
		waits    []string
		recorded string
	}{
		"the second is left": {left: "second", third: func() model.Book { return secondBook(t) }, waits: []string{shared, apart}, recorded: shared},
		"the first is left": {left: "fixture-parent", third: func() model.Book { return followedBook(t) },
			waits: []string{"second:" + shared, "second:" + apart}, recorded: "second:" + shared},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			third := c.third()
			third.Identity.Name = "third"
			third.Rules = slices.Clone(third.Rules)
			i := slices.IndexFunc(third.Rules, func(r model.Rule) bool { return string(r.ID) == shared })
			third.Rules[i].Statement += " Its own way."
			s := setUpSeveral(t)
			s.holdsBack(t, []string{shared, apart, "second:" + apart},
				`{"count":3,"file":"a.js","format":1,"kind":"findings","rule":"`+shared+`","tool":"standin"}`+"\n")
			ch, r := s.switched(t, c.left, third, nil)
			if r != nil || ch == nil {
				t.Fatalf("switch refused: %+v", r)
			}
			plan := linesOfPlan(t, ch)
			for _, id := range c.waits {
				if !strings.Contains(plan, id) {
					t.Errorf("the plan says nothing of the row of %s:\n%s", id, plan)
				}
			}
			if moved := "re-keyed to " + c.recorded; c.recorded != shared && !strings.Contains(plan, moved) {
				t.Errorf("the plan lacks %q:\n%s", moved, plan)
			}
			var lock model.LockRecord
			if err := json.Unmarshal([]byte(s.files(t)[1]), &lock); err != nil {
				t.Fatal(err)
			}
			var waits []string
			for _, w := range lock.Waits {
				waits = append(waits, string(w.Rule))
			}
			slices.Sort(waits)
			slices.Sort(c.waits)
			if !slices.Equal(waits, c.waits) {
				t.Errorf("the lock holds the rows of %v, want %v", waits, c.waits)
			}
			if record := mustFile(t, s.w, s.root, baselinesFile); !strings.Contains(record, `"rule":"`+c.recorded+`"`) {
				t.Errorf("the record is %s, want it under %s", record, c.recorded)
			}
		})
	}
}

// holdsBack writes a row that waits for each rule into the lock, and record as
// the old findings of the project.
func (s severalProject) holdsBack(t *testing.T, rules []string, record string) {
	t.Helper()
	var lock model.LockRecord
	if err := json.Unmarshal([]byte(s.files(t)[1]), &lock); err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		lock.Waits = append(lock.Waits, model.LockWait{Rule: model.RuleID(r), Tool: "standin", Target: "go", Key: r,
			Since: "2026-01-02", Waiting: model.LockSetting{Severity: model.SeverityError}})
	}
	data, err := project.WriteLockRecord(lock)
	if err != nil {
		t.Fatal(err)
	}
	s.holds(t, "", nil, map[string]string{".gragas/lock.json": string(data), baselinesFile: record})
}

// TestAMovePlanSaysAnIDThatMeansAnotherRule: where an id without a rulebook
// means another rule after a move, the plan says so for an upgrade and for a
// switch. Risk: a skip comment in the code leaves out a rule nobody chose.
func TestAMovePlanSaysAnIDThatMeansAnotherRule(t *testing.T) {
	t.Parallel()
	const shared = "std.errors.3"
	its := func(t *testing.T, book model.Book) model.Book {
		t.Helper()
		book.Rules = slices.Clone(book.Rules)
		i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return string(r.ID) == shared })
		book.Rules[i].Statement += " Its own way."
		return book
	}
	for name, c := range map[string]struct {
		move func(*testing.T, severalProject) string
		want string
	}{
		"an upgrade": {
			move: func(t *testing.T, s severalProject) string {
				t.Helper()
				s.releases(t, secondFrom, "1.1.0", its(t, secondBook(t)))
				return s.moved(t, "second")
			},
			want: shared + " meant " + shared + " of fixture-parent and " + shared + " of second, and after the move of second it means " + shared + " of fixture-parent:",
		},
		"a switch": {
			move: func(t *testing.T, s severalProject) string {
				t.Helper()
				third := its(t, followedBook(t))
				third.Identity.Name = "third"
				ch, r := s.switched(t, "fixture-parent", third, nil)
				if r != nil || ch == nil {
					t.Fatalf("switch refused: %+v", r)
				}
				return linesOfPlan(t, ch)
			},
			want: shared + " meant " + shared + " of fixture-parent and " + shared + " of second, and after the move of fixture-parent it means " + shared + " of third:",
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if plan := c.move(t, setUpSeveral(t)); !strings.Contains(plan, c.want) {
				t.Errorf("the plan lacks %q:\n%s", c.want, plan)
			}
		})
	}
}

// linesOfPlan applies ch and answers the lines of its plan.
func linesOfPlan(t *testing.T, ch *coreapi.Change) string {
	t.Helper()
	done := ch.Apply(t.Context(), "")
	if done.Word != model.Done {
		t.Fatalf("apply ends %s: %s %v", done.Word, said(done.Refusal), done.Cause)
	}
	var lines []string
	for _, section := range done.Plan.Sections {
		lines = append(lines, section.Lines...)
	}
	return strings.Join(lines, "\n")
}
