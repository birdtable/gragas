package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAnUpgradeHoldsAReleaseToTheHashGiven: a content hash given holds a
// release the project has no record of, whatever its source states; it
// replaces no record of the pin or the lock; and a tag that states no hash is
// refused until one is given.
//
// Risk: a hash from the command that lets a release past the project's own.
func TestAnUpgradeHoldsAReleaseToTheHashGiven(t *testing.T) {
	t.Parallel()
	lists := []string{"1.0.0", "1.2.0"}
	right, wrong := porttest.TreeSum(upRelease(t, "1.2.0")), "t2:"+strings.Repeat("0", 64)
	silent := func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedTag(upFrom, "v1.2.0", strings.Repeat("ab", 20), "release fixture-parent 1.2.0\n")
	}
	for name, c := range map[string]struct {
		u    upProject
		says []string // of the refusal; none for a plan
	}{
		"the release's own":                 {u: upProject{lists: lists, pin: "1.0.0", lock: "1.0.0", hash: right}},
		"another":                           {u: upProject{lists: lists, pin: "1.0.0", lock: "1.0.0", hash: wrong}, says: []string{"hash-mismatch", wrong}},
		"no hash":                           {u: upProject{lists: lists, pin: "1.0.0", lock: "1.0.0", hash: "nonsense"}, says: []string{"--content-hash"}},
		"not the lock's":                    {u: upProject{lists: lists[:1], pin: "1.0.0", lock: "1.0.0", hash: wrong}, says: []string{wrong, upLock, "ask the maintainer"}},
		"a tag that states none":            {u: upProject{lists: lists, git: true, pin: "1.0.0", lock: "1.0.0", plant: silent}, says: []string{"for a release made with gragas release", "give it with --content-hash"}},
		"a tag that states none, one given": {u: upProject{lists: lists, git: true, pin: "1.0.0", lock: "1.0.0", plant: silent, hash: right}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, plan, r, err := upgraded(t, c.u)
			if len(c.says) == 0 {
				if r != nil || err != nil {
					t.Fatalf("got %+v, %v; want a plan", r, err)
				}
				behind := ", which its tag does not state: it rests on your word"
				if c.u.git && c.u.plant == nil {
					behind = ", which its tag states"
				}
				if all := strings.Join(changesOf(t, plan), "\n"); !strings.Contains(all, right+behind) {
					t.Errorf("the plan does not say what stands behind the hash:\n%s", all)
				}
				return
			}
			if err != nil || r == nil || r.Word() != model.Refused {
				t.Fatalf("got %+v, %v; want it refused", r, err)
			}
			all := r.Observed() + " " + r.Hint()
			if i := slices.IndexFunc(c.says, func(s string) bool { return !strings.Contains(all, s) }); i >= 0 {
				t.Errorf("the refusal %q does not say %q", all, c.says[i])
			}
		})
	}
}

// TestUpgradeHoldsTheTargetToTheHashGiven: the content hash typed holds the
// target's tree, with the pin at the lock's release and with the pin naming
// the target already: the tree's own plans, and another is refused and writes
// nothing, though the tag states the true one.
//
// Risk: a bumped pin takes whatever the source gives past the hash a person
// typed.
func TestUpgradeHoldsTheTargetToTheHashGiven(t *testing.T) {
	t.Parallel()
	right, wrong := porttest.TreeSum(upRelease(t, "1.2.0")), "t2:"+strings.Repeat("0", 64)
	for name, pin := range map[string]string{"the pin at the lock's release": "1.0.0", "the pin bumped to the target": "1.2.0"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u := upProject{lists: []string{"1.0.0", "1.2.0"}, pin: pin, lock: "1.0.0", hash: right}
			if _, _, r, err := upgraded(t, u); err != nil || r != nil {
				t.Fatalf("the tree's own hash: got %+v, %v; want a plan", r, err)
			}
			u.hash = wrong
			w, _, r, err := upgraded(t, u)
			if err != nil || r == nil || r.Word() != model.Refused {
				t.Fatalf("got %+v, %v; want it refused", r, err)
			}
			if all := r.Observed() + " " + r.Hint(); !strings.Contains(all, "hash-mismatch") || !strings.Contains(all, wrong) || !strings.Contains(all, "--content-hash") {
				t.Errorf("the refusal %q names no mismatch with the hash typed", all)
			}
			if n := len(w.Writes); n != 0 {
				t.Errorf("a refused plan wrote %d files", n)
			}
		})
	}
}

// TestAnUpgradeOfABumpedPinSaysWhatStandsBehindTheFingerprint: a pin that
// names the target already moves nothing of its own, and the plan still says
// the fingerprint the lock takes: its tag states it, or it rests on the word
// of the person who typed it.
//
// Risk: a yes locks a fingerprint the plan never showed.
func TestAnUpgradeOfABumpedPinSaysWhatStandsBehindTheFingerprint(t *testing.T) {
	t.Parallel()
	sum := porttest.TreeSum(upRelease(t, "1.2.0"))
	silent := func(_ *testing.T, w *porttest.World, _ *porttest.StandinPlugin) {
		w.SeedTag(upFrom, "v1.2.0", strings.Repeat("ab", 20), "release fixture-parent 1.2.0\n")
	}
	lists := []string{"1.0.0", "1.2.0"}
	for name, c := range map[string]struct {
		u      upProject
		behind string
	}{
		"its tag states it":          {upProject{lists: lists, git: true, pin: "1.2.0", lock: "1.0.0"}, "which its tag states"},
		"only the typed hash states": {upProject{lists: lists, git: true, pin: "1.2.0", lock: "1.0.0", plant: silent, hash: sum}, "which its tag does not state: it rests on your word"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, plan, r, err := upgraded(t, c.u)
			if err != nil || r != nil {
				t.Fatalf("got %+v, %v; want a plan", r, err)
			}
			want := "release 1.2.0 is held to fingerprint " + sum + ", " + c.behind
			if got := changesOf(t, plan); !slices.Contains(got, want) {
				t.Errorf("what changes = %q, want the line %q", got, want)
			}
		})
	}
}
