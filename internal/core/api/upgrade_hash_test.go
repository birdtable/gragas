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
		"the pin's":                         {u: upProject{lists: lists, pin: "1.2.0", lock: "1.0.0", hash: right}},
		"not the pin's":                     {u: upProject{lists: lists, pin: "1.2.0", lock: "1.0.0", hash: wrong}, says: []string{wrong, pinFile, "leave --content-hash out"}},
		"not the lock's":                    {u: upProject{lists: lists[:1], pin: "1.0.0", lock: "1.0.0", hash: wrong}, says: []string{wrong, upLock, "leave --content-hash out"}},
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
				if all := strings.Join(changesOf(t, plan), "\n"); c.u.pin == "1.0.0" && !strings.Contains(all, right+", which the command gives") {
					t.Errorf("the plan does not say the command gave the hash:\n%s", all)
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
