package project_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
)

// TestAChangedSourceReadsOnlyTheLocksTree: with the pin's source changed by
// hand, the release at the lock's version is read from the new source only
// where its tree is the one the lock's fingerprint is of.
//
// Risk: an edit of one line in the pin puts another owner's rules in the run.
func TestAChangedSourceReadsOnlyTheLocksTree(t *testing.T) {
	t.Parallel()
	const elsewhere = "https://example.com/elsewhere.git"
	sum := releaseSum(t)
	for name, c := range map[string]struct {
		files map[string]string // of 1.0.0 at the new source
		reads bool
	}{
		"the same tree": {files: releaseFiles(), reads: true},
		"another tree":  {files: map[string]string{"parts.yaml": "layers: [] # theirs\n"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := fetchWorld(t)
			w.SeedRelease(elsewhere, "v1.0.0", c.files)
			w.Seed(repoDir, git(map[string]string{pinName: strings.Replace(lockedPin, releaseFrom, elsewhere, 1)}))
			p := w.Ports()
			// its copy is in the cache, fetched under its own sum
			first, err := project.FetchAt(t.Context(), p.Tree, p.FileNames, from(p, ""), repoDir, pinName)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := project.FetchAt(t.Context(), p.Tree, p.FileNames, hashed(from(p, ""), first.Sum), repoDir, pinName); err != nil {
				t.Fatal(err)
			}
			l, err := project.Load(p.Tree, p.FileNames, repoDir, pinName)
			if err != nil {
				t.Fatal(err)
			}
			got, err := project.AtLock(t.Context(), p.Tree, port.Readers{Medium: p.Medium, Remote: p.Remote}, l, lockedAt(sum), held)
			if (err == nil) != c.reads {
				t.Fatalf("AtLock = %v, want it read: %v", err, c.reads)
			}
			if c.reads && got.Sum.Fingerprint != sum {
				t.Errorf("read the sum %s, want the lock's %s", got.Sum.Fingerprint, sum)
			}
			if !c.reads && !strings.Contains(err.Error(), sum) {
				t.Errorf("err = %v, want it to name the lock's fingerprint %s", err, sum)
			}
		})
	}
}
