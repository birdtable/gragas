package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const lockedBundle = "{\"release\": \"1.0.0\"}\n"

// TestACachedCopyOfTheLocksReleaseTheLocksDigestDoesNotHoldIsNotRead: the
// lock's bundle_digest holds the cached copy of its release (S14), so a copy
// whose bundle.json was edited on the disk or is gone, and a lock naming
// another bundle, are each refused, the last naming both digests. A rule file
// edited in the copy is not seen here: the copy as a whole is held by the pin's
// fingerprint when it is fetched, and the lock's files hold it at a check.
// Risk: a release copy changed on the disk, or fetched again after its tag
// moved, answers an explain as the release the lock names, from a bundle the
// lock never named.
func TestACachedCopyOfTheLocksReleaseTheLocksDigestDoesNotHoldIsNotRead(t *testing.T) {
	t.Parallel()
	want := digest.Prefixed([]byte(lockedBundle))
	good := map[string]string{"parts.yaml": "layers: []\n", coreapi.BundlePath: lockedBundle}
	for _, tc := range []struct {
		name  string
		files map[string]string
		lock  string
		fails bool
	}{
		{"a copy the lock holds is read", good, want, false},
		{"a bundle edited after it was fetched", map[string]string{coreapi.BundlePath: "{\"release\": \"edited\"}\n"}, want, true},
		{"a bundle gone", map[string]string{"parts.yaml": "layers: []\n"}, want, true},
		{"a lock that names another bundle", good, digest.Prefixed([]byte("{}\n")), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			book := w.Seed("/cache/rel", tc.files)
			lock := &model.ProjectLock{BundleDigest: tc.lock}
			err := coreapi.HeldToLock(w.Ports().Tree, lock, book)
			if tc.fails != (err != nil) {
				t.Fatalf("HeldToLock = %v, want a refusal: %v", err, tc.fails)
			}
			if tc.name == "a lock that names another bundle" && !strings.Contains(err.Error(), tc.lock) {
				t.Errorf("HeldToLock = %v, want it to name the lock's bundle_digest %s", err, tc.lock)
			}
		})
	}
}
