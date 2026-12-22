package root

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestARecoveryThatRolledNothingBackIsNotDone: run r1 is open, and the
// journal cannot roll it back. In a root another account owns, journal
// recover --apply ends refused, with whose folder it is and the line to type;
// on any other error it ends failed, with the error, and the steps of a fix
// that takes two are lines of their own. Either way a.txt and the open run stay
// as they were, and under --json the document's word is the exit code's.
// Risk: "done: no run was open, and nothing was changed" over a run that is
// still open, or a folder that is not trusted and no line to type.
// Planted: the ending made without the steps.
func TestARecoveryThatRolledNothingBackIsNotDone(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err  error
		word model.Word
		code int
		says []string
		next string
	}{
		"a root another account owns": {
			err:  fmt.Errorf("the root /made/up is owned by account 7, and this run is account 0: %w", port.ErrNotOwner),
			word: model.Refused, code: exit.Refused,
			says: []string{"still open", "the root /made/up is owned by account 7"},
			next: "type gragas journal recover --apply again as the account that owns that folder",
		},
		"a write that fails": {
			err:  errors.New("no space is left"),
			word: model.Failed, code: exit.Failed,
			says: []string{"still open", "no space is left"},
		},
		"a folder whose fix takes two steps": {
			err:  twoSteps(),
			word: model.Failed, code: exit.Failed,
			says: []string{"still open", "others can write the state folder"},
			next: "chmod o-w state\nchmod o-w above",
		},
	} {
		for _, asJSON := range []bool{false, true} {
			args := []string{"journal", "recover", "--apply"}
			if asJSON {
				args = append(args, "--json")
			}
			t.Run(name+" "+strings.Join(args, " "), func(t *testing.T) {
				t.Parallel()
				j := newJournal(t, map[string]string{"a.txt": "old"}, args...)
				j.openRun()
				j.sc.out.WriteFails("", tc.err)
				var out strings.Builder
				if asJSON {
					j.p.Stdout = &out
				}
				code := j.run()
				said := j.told() + out.String()
				if code != tc.code {
					t.Errorf("exit %d, want %d (%s); said:\n%s", code, tc.code, tc.word, said)
				}
				if asJSON {
					var r coreapi.Result
					if err := json.Unmarshal([]byte(out.String()), &r); err != nil {
						t.Fatalf("%v in:\n%s", err, said)
					}
					data, _ := r.Data.(map[string]any)
					if r.Ended != string(tc.word) || data["word"] != string(tc.word) || r.Error == nil || r.Next != tc.next {
						t.Errorf("the document ends %q, its data %v, next %q, error %+v; want %q and next %q", r.Ended, data["word"], r.Next, r.Error, tc.word, tc.next)
					}
				} else {
					if j.sc.closing() != tc.word {
						t.Errorf("want %q; said:\n%s", tc.word, said)
					}
					for step := range strings.SplitSeq(tc.next, "\n") {
						if !strings.Contains(j.sc.output(), step) || strings.Contains(j.sc.output(), step+`\n`) {
							t.Errorf("want the line %q, with no other joined to it; said:\n%s", step, said)
						}
					}
				}
				for _, says := range tc.says {
					if !strings.Contains(said, says) {
						t.Errorf("the run does not say %q:\n%s", says, said)
					}
				}
				if open := openRuns(j.runs()); open != "r1" || j.file("a.txt") != "half" {
					t.Errorf("open runs %q, a.txt %q, want r1 and half as they were", open, j.file("a.txt"))
				}
			})
		}
	}
}

// openRuns is the ids of the runs with no outcome, joined by a space.
func openRuns(runs []model.FileRun) string {
	var ids []string
	for _, r := range runs {
		if r.Outcome == "" {
			ids = append(ids, r.ID)
		}
	}
	return strings.Join(ids, " ")
}
