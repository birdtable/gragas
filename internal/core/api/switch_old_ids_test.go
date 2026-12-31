package coreapi_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// TestASwitchFollowsNoOldID: a line of the project names a rule by an id that a
// rule of the target had before, and no map says they are one rule. The switch
// is refused, naming the line and the rule. Planted failure: the line kept, so
// every later check reads it as that rule's.
func TestASwitchFollowsNoOldID(t *testing.T) {
	t.Parallel()
	w, _, toHash := switchWorld(t, "fixture-parent", "globex", true, func(bundle string) string {
		return strings.Replace(bundle, `"id": "std.errors.1"`, `"id": "std.errors.1", "aliases": ["old.errors.1"]`, 1)
	})
	pin, _ := w.File(switchRepo, pinFile)
	held := strings.Replace(pin, `"format":1`, `"format":1, "skip": [{"rule": "old.errors.1", "reason": "r"}]`, 1)
	if held == pin {
		t.Fatalf("no format in the pin: %s", pin)
	}
	lock, _ := w.File(switchRepo, lockPath)
	w.Seed(switchRepo, map[string]string{".git": "gitdir: elsewhere\n", pinFile: held, lockPath: lock})

	r, err := switchTo(t, w, w.Ports(), "globex", toHash)
	if err != nil || r == nil || r.Word() != model.Refused {
		t.Fatalf("got %s, %v; want the switch refused", said(r), err)
	}
	for _, want := range []string{"the skip on line", "old.errors.1", "std.errors.1"} {
		if !strings.Contains(r.Observed(), want) {
			t.Errorf("refused with %q, want it to say %q", r.Observed(), want)
		}
	}
}

// TestASwitchOfALaterRulebookReadsItsTake: the take of the second rulebook's
// entry names a rule by an id that a rule of the target had before. Risk: the
// switch keeps the line, and the project takes that rule, which nobody chose.
func TestASwitchOfALaterRulebookReadsItsTake(t *testing.T) {
	t.Parallel()
	const old = "std.errors.9"
	second := secondBook(t)
	third := secondBook(t)
	third.Identity.Name = "third"
	third.Rules[3].Aliases = []model.RuleID{old}
	s := setUpSeveralOf(t, mappedToThird(second), func(b *model.Book) { b.Rules[1].Aliases = []model.RuleID{old} })
	s.takesOfSecond(t, old)
	_, r := s.switched(t, "second", third, nil)
	if r == nil || !strings.Contains(r.Observed(), "the take on line") || !strings.Contains(r.Observed(), old) {
		t.Errorf("got %s; want the switch refused by the take's line", said(r))
	}
}
