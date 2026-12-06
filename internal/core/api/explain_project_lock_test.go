package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const lockedBundle = "{\"release\": \"1.0.0\"}\n"

// listedFiles is files with the digest list a release holds, naming each.
func listedFiles(files map[string]string) map[string]string {
	l := release.List{Format: model.FormatVersion, Contract: "1.0"}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		l.Files = append(l.Files, release.Entry{Path: p, Digest: digest.Hex([]byte(files[p]))})
	}
	out := maps.Clone(files)
	out[release.ListPath] = string(release.MarshalList(l))
	return out
}

// TestACachedCopyOfTheLocksReleaseTheLocksDigestDoesNotHoldIsNotRead: the
// lock's bundle_digest holds the cached copy of its release (S14), so a copy
// whose bundle was edited on the disk, one whose list gives the bundle another
// digest, one with no list, and a lock naming another bundle are each refused,
// naming the lock's digest where there is one to name.
// Risk: a release copy changed on the disk, or fetched again after its tag
// moved, answers an explain as the release the lock names.
func TestACachedCopyOfTheLocksReleaseTheLocksDigestDoesNotHoldIsNotRead(t *testing.T) {
	t.Parallel()
	want := digest.Prefixed([]byte(lockedBundle))
	good := map[string]string{"parts.yaml": "layers: []\n", "release/bundle.json": lockedBundle}
	for _, tc := range []struct {
		name  string
		files map[string]string
		lock  string
		fails bool
	}{
		{"a copy the lock holds is read", listedFiles(good), want, false},
		{"a bundle edited after the list", func() map[string]string {
			f := listedFiles(good)
			f["release/bundle.json"] = "{\"release\": \"edited\"}\n"
			return f
		}(), want, true},
		{"a list that gives the bundle another digest", listedFiles(map[string]string{"release/bundle.json": "{}\n"}), want, true},
		{"a copy with no list", good, want, true},
		{"a lock that names another bundle", listedFiles(good), digest.Prefixed([]byte("{}\n")), true},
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
			if tc.fails && tc.name != "a copy with no list" && !strings.Contains(err.Error(), tc.lock) {
				t.Errorf("HeldToLock = %v, want it to name the lock's bundle_digest %s", err, tc.lock)
			}
		})
	}
}
