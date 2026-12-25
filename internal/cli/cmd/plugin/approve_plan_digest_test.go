package plugin_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// planOf is each form of approve with the plan's line it ends a refusal on.
func planOf() map[string][]string {
	return map[string][]string{
		"gragas plugin approve alpha":       {"approve", "alpha"},
		"gragas plugin approve --from-lock": {"approve", "--from-lock"},
		releaseLine:                         ofTheRelease(),
	}
}

// TestAPlanIsHeldToTheDigestGiven: a run without --apply that is given a digest
// ends as the approval would: refused on another digest, on the line that shows
// the plan and approves nothing, and with none of its screens. On the digest it
// shows it is the plan as ever, and nothing is recorded by either.
//
// Risk: a person reads the screens of one set of plugins under the digest of
// another. Planted: the digest left unread without --apply, in each form.
func TestAPlanIsHeldToTheDigestGiven(t *testing.T) {
	t.Parallel()
	rows, err := coreapi.LockRows(lockOf("alpha", "beta"))
	if err != nil {
		t.Fatal(err)
	}
	other := "sha256:" + strings.Repeat("9", 64)
	for line, args := range planOf() {
		right := string(rows)
		if args[1] == "alpha" {
			right = string(dig)
		}
		for given, want := range map[string]model.Word{other: model.Refused, right: model.Done} {
			for _, asJSON := range []bool{false, true} {
				s := &releaseSession{session: &session{lock: lockOf("alpha", "beta"), shown: shownPlugin(), json: asJSON}}
				runOn(t, s, append(slices.Clip(args), "--digest", given)...)
				if s.ending == nil || s.ending.Word != want || len(s.given)+len(s.lockGiven)+s.lockApplied != 0 {
					t.Errorf("%v given %s: ending %+v; want %s and nothing recorded", args, given, s.ending, want)
					continue
				}
				if want == model.Refused && (s.ending.Next != line || len(s.ending.Lead) != 0 || s.doc != nil) {
					t.Errorf("%v given %s: ends on %q with %v and %v; want %q alone", args, given, s.ending.Next, s.ending.Lead, s.doc, line)
				}
			}
		}
	}
}

// TestAPlanWhoseDigestIsWithheldHoldsToNone: where the names list hides part of
// an approval its digest is withheld, and a plan that is given one is refused as
// the approval is.
//
// Risk: a digest passes that was held to nothing. Planted: the empty digest of
// the plan compared as it stands.
func TestAPlanWhoseDigestIsWithheldHoldsToNone(t *testing.T) {
	t.Parallel()
	for line, args := range planOf() {
		shown, lock := shownPlugin(), lockOf("alpha", "beta")
		shown.Digest, lock[1].Digest = "", ""
		s := &releaseSession{session: &session{lock: lock, shown: shown, json: true}}
		runOn(t, s, append(slices.Clip(args), "--digest", string(dig))...)
		if s.ending == nil || s.ending.Word != model.Refused || s.ending.Next != line || s.ending.What != coreapi.ErrApprovalHidden.Error() || s.doc != nil {
			t.Errorf("%v: ending %+v, document %v; want the withheld approval refused on %q", args, s.ending, s.doc, line)
		}
	}
}
