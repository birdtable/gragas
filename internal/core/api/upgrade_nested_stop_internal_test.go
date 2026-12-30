package coreapi

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAStopOfANestedProjectNamesItsFolder: whatever stops a nested project, the
// words begin with its folder and keep their cause, and a line to type is said
// to be for that folder, as words and never as the line of this one.
//
// Risk: a person runs the line in the project above, and changes that one.
func TestAStopOfANestedProjectNamesItsFolder(t *testing.T) {
	t.Parallel()
	cause := errors.New("the cause")
	for name, c := range map[string]struct {
		err   error
		is    error
		says  string
		way   string
		noWay bool
	}{
		"a stop with a line": {err: &upgradeStop{word: model.NotReady, msg: "no", wayOn: toType("gragas x"), cause: cause}, is: cause,
			says: "apps/web: no", way: "run `gragas x` in the folder apps/web"},
		"a stop with advice": {err: &upgradeStop{word: model.NotReady, msg: "no", wayOn: advise("mend it")},
			says: "apps/web: no", way: "in the folder apps/web: mend it"},
		"a stop with no way on": {err: &upgradeStop{word: model.NotReady, msg: "no"},
			says: "apps/web: no", way: "run `" + statusLine + "` in the folder apps/web"},
		"a refusal": {err: &apply.RefusedError{Reason: "no", Hint: "gragas x"},
			says: "apps/web: no", way: "run `gragas x` in the folder apps/web"},
		"not ready": {err: &apply.NotReadyError{Reason: "no", Hint: "mend it", Advice: true},
			says: "apps/web: no", way: "in the folder apps/web: mend it"},
		"any other error": {err: cause, is: cause, says: "apps/web: the cause", noWay: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := stoppedIn(c.err, "apps/web")
			if !strings.Contains(got.Error(), c.says) {
				t.Errorf("it says %q, want %q", got, c.says)
			}
			if c.is != nil && !errors.Is(got, c.is) {
				t.Errorf("%v does not match %v", got, c.is)
			}
			way, advice := wayOfStop(got)
			if way != c.way || advice == c.noWay {
				t.Errorf("the way on is %q, advice %v; want %q as words", way, advice, c.way)
			}
		})
	}
}

// wayOfStop is the way on err gives, and whether it is words.
func wayOfStop(err error) (string, bool) {
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		return stop.hint, stop.advice
	}
	if ref, ok := errors.AsType[*apply.RefusedError](err); ok {
		return ref.Hint, ref.Advice
	}
	if nr, ok := errors.AsType[*apply.NotReadyError](err); ok {
		return nr.Hint, nr.Advice
	}
	return "", false
}

// TestANestedProjectIsReadForTheSameBytes: a nested project is read with the
// target's version and hash, from its own folder, whatever the command gave.
//
// Risk: a tag moved between two reads puts two projects of one plan at one
// release with different rules.
func TestANestedProjectIsReadForTheSameBytes(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.Instant(time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC))
	r := upgradeRun{p: w.Ports(), ua: UpgradeAsk{Start: "/repo", InRulebook: true, Version: "1.1.0", ContentHash: "t2:given"}, names: &format.Names{}}
	got, err := r.below(project.Loaded{Root: "/repo"}, "apps/web", upgradeTo{version: "1.2.0", hash: "t2:read"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Start != "/repo/apps/web" || got.InRulebook || got.Version != "1.2.0" || got.ContentHash != "t2:read" {
		t.Errorf("read from %q, in a rulebook %v, for release %q with %q; want /repo/apps/web, false, 1.2.0 with t2:read", got.Start, got.InRulebook, got.Version, got.ContentHash)
	}
}
