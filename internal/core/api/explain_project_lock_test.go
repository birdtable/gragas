package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const lockedBundle = "{\"release\": \"1.0.0\"}\n"

// TestACachedCopyOfTheLocksReleaseTheLocksDigestsDoNotHoldIsNotRead: each file
// the lock holds a digest for is read from the cached copy and held to it, so a
// copy with a file edited on the disk, a file gone, or a lock naming another
// digest is refused, the last naming both digests. Risk: a release copy
// changed on the disk, or fetched again after its tag moved, answers an
// explain as the release the lock names.
func TestACachedCopyOfTheLocksReleaseTheLocksDigestsDoNotHoldIsNotRead(t *testing.T) {
	t.Parallel()
	want := digest.Prefixed([]byte(lockedBundle))
	good := map[string]string{"parts.yaml": "layers: []\n", format.RulebookFile: lockedBundle}
	for _, tc := range []struct {
		name  string
		files map[string]string
		lock  string
		fails bool
	}{
		{"a copy the lock holds is read", good, want, false},
		{"a file edited after it was fetched", map[string]string{format.RulebookFile: "{\"release\": \"edited\"}\n"}, want, true},
		{"a file gone", map[string]string{"parts.yaml": "layers: []\n"}, want, true},
		{"a lock that names another digest", good, digest.Prefixed([]byte("{}\n")), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			book := w.Seed("/cache/rel", tc.files)
			lock := &model.LockRecord{Rulebooks: []model.LockRulebook{{Files: []model.LockFile{{Path: format.RulebookFile, Digest: tc.lock}}}}}
			err := coreapi.HeldToLock(w.Ports().Tree, lock, book, model.TreeSum{})
			if tc.fails != (err != nil) {
				t.Fatalf("HeldToLock = %v, want a refusal: %v", err, tc.fails)
			}
			// the walk of the copy is refused in the words its files' read is
			sum, serr := w.Ports().Remote.SumFiles(t.Context(), book)
			if serr != nil {
				t.Fatal(serr)
			}
			walked := coreapi.HeldToLock(w.Ports().Tree, lock, book, sum)
			if (walked == nil) != (err == nil) || err != nil && walked.Error() != err.Error() {
				t.Errorf("HeldToLock by the walk = %v, want what the read says, %v", walked, err)
			}
			if tc.name == "a lock that names another digest" && !strings.Contains(err.Error(), tc.lock) {
				t.Errorf("HeldToLock = %v, want it to name the lock's digest %s", err, tc.lock)
			}
		})
	}
}
