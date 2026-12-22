package project_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// madeAgain is data with was put as is in its body, and the digest in its
// first line made again to fit: what anyone who can write the cache folder
// can leave there.
func madeAgain(t *testing.T, data []byte, was, is string) []byte {
	t.Helper()
	head, rest, _ := strings.Cut(string(data), "\n")
	if !strings.Contains(rest, was) {
		t.Fatalf("the kept file does not hold %q", was)
	}
	rest = strings.Replace(rest, was, is, 1)
	return field([]byte(head+"\n"+rest), 5, hexOf([]byte(rest)))
}

// TestAKeptIndexMadeToFitItsOwnFirstLineIsNotUsed: an index changed in the
// cache folder, its first line's digest made again, is built anew.
func TestAKeptIndexMadeToFitItsOwnFirstLineIsNotUsed(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	c.explain(t, "1.0.0", &builds)
	f := c.explainFile()
	c.store.files[f] = madeAgain(t, c.store.files[f], "in force", "planted!")
	idx, warm := c.explain(t, "1.0.0", &builds)
	if warm || builds != 2 || idx.Rows[0].Standing != "in force" {
		t.Errorf("explain over a changed index: warm %v, builds %d, standing %q; want it built anew", warm, builds, idx.Rows[0].Standing)
	}
}

// TestAKeptConfigSetMadeToFitItsOwnFirstLineIsNotUsed: a config set changed
// in the cache folder, its first line's digest made again, is read anew.
func TestAKeptConfigSetMadeToFitItsOwnFirstLineIsNotUsed(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	set, err := project.ConfigSetDigest(c.tree, c.l, "vet", "1", nil)
	if err != nil {
		t.Fatal(err)
	}
	reads := 0
	read := func() ([]plugin.Entry, error) {
		reads++
		return []plugin.Entry{{Key: "genuine", On: true, Value: canon.String("v")}}, nil
	}
	if _, _, err := c.cache("1.0.0").Config(c.l, set, read); err != nil {
		t.Fatal(err)
	}
	f := cacheRel("config", project.RootDigest(c.l.Root))
	c.store.files[f] = madeAgain(t, c.store.files[f], "genuine", "planted")
	got, warm, err := c.cache("1.0.0").Config(c.l, set, read)
	if err != nil || warm || reads != 2 || len(got) != 1 || got[0].Key != "genuine" {
		t.Errorf("the config over a changed set = %v, warm %v, %d reads, %v; want it read anew", got, warm, reads, err)
	}
}

// TestAKeptFileIsHeldToTheDigestOfItsOwnPlace: a genuine index of another
// project in this one's place, and an index whose digest is gone, is another
// file's or is the one of a run whose file came second, are each built anew,
// and the one built is used on the next need.
func TestAKeptFileIsHeldToTheDigestOfItsOwnPlace(t *testing.T) {
	t.Parallel()
	for name, plant := range map[string]func(t *testing.T, c *cacheWorld, f string){
		"another project's genuine file": func(t *testing.T, c *cacheWorld, f string) {
			t.Helper()
			other := cacheRel("explain", hexOf([]byte("another root")))
			c.store.files[other] = madeAgain(t, c.store.files[f], "in force", "planted!")
			c.seal(t, other)
			c.store.files[f] = c.store.files[other]
		},
		"its digest gone": func(t *testing.T, c *cacheWorld, _ string) {
			t.Helper()
			if err := c.w.Ports().Seals.KeepOnly(nil); err != nil {
				t.Fatal(err)
			}
		},
		"the digest of a run whose file was replaced": func(t *testing.T, c *cacheWorld, f string) {
			t.Helper()
			mine := c.store.files[f]
			c.store.files[f] = madeAgain(t, mine, "in force", "the rest")
			c.seal(t, f)
			c.store.files[f] = mine
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newCacheWorld(t)
			builds := 0
			c.explain(t, "1.0.0", &builds)
			plant(t, c, c.explainFile())
			idx, warm := c.explain(t, "1.0.0", &builds)
			if warm || builds != 2 || idx.Rows[0].Standing != "in force" {
				t.Errorf("explain: warm %v, builds %d, standing %q; want it built anew", warm, builds, idx.Rows[0].Standing)
			}
			if _, warm := c.explain(t, "1.0.0", &builds); !warm || builds != 2 {
				t.Errorf("the next explain: warm %v, builds %d; want the index built used", warm, builds)
			}
		})
	}
}

// TestAStateFolderOutOfReachCostsTheKeptCopyAlone: where no digest can be kept
// or read, the index and a config set are made on each need with no error, no
// file is kept, and a sweep of what was there ends as it would.
func TestAStateFolderOutOfReachCostsTheKeptCopyAlone(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds, reads := 0, 0
	read := func() ([]plugin.Entry, error) {
		reads++
		return []plugin.Entry{{Key: "k", On: true, Value: canon.String("v")}}, nil
	}
	c.w.SeedSealsRefused(errors.New("the state folder is read-only"))
	for range 2 {
		if _, warm := c.explain(t, "1.0.0", &builds); warm {
			t.Error("an index with no digest was used")
		}
		if got, warm, err := c.cache("1.0.0").Config(c.l, "set", read); err != nil || warm || len(got) != 1 {
			t.Errorf("Config = %v, warm %v, %v; want the entries read", got, warm, err)
		}
	}
	if builds != 2 || reads != 2 || len(c.store.files) != 0 {
		t.Errorf("%d builds, %d reads, %d files kept; want 2, 2 and none", builds, reads, len(c.store.files))
	}
	c.w.SeedSealsRefused(nil)
	c.explain(t, "1.0.0", &builds)
	c.w.SeedSealsRefused(errors.New("the state folder cannot be read"))
	if _, warm := c.explain(t, "1.0.0", &builds); warm || builds != 4 {
		t.Errorf("explain over a digest that cannot be read: warm %v, builds %d; want it built anew", warm, builds)
	}
	if n, err := c.cache("1.0.0").Sweep(3600); err != nil || n != 1 || len(c.store.files) != 0 {
		t.Errorf("Sweep = %d, %v, %d files left; want the one file removed", n, err, len(c.store.files))
	}
}

// TestTheDigestsGoWithTheirFiles: a file kept again has one digest, and a
// sweep leaves the digests of the files it leaves and no other, one whose file
// was gone before it among those forgotten.
func TestTheDigestsGoWithTheirFiles(t *testing.T) {
	t.Parallel()
	c := newCacheWorld(t)
	builds := 0
	c.explain(t, "1.0.0", &builds)
	c.explain(t, "1.0.1", &builds)
	f := c.explainFile()
	if got := c.w.SealedNames(); !slices.Equal(got, []string{f}) {
		t.Fatalf("the digests kept after two writes are of %v, want %s alone", got, f)
	}
	gone := cacheRel("config", hexOf([]byte("a root whose file is gone")))
	c.seal(t, gone)
	if n, err := c.cache("1.0.1").Sweep(3600); err != nil || n != 0 {
		t.Fatalf("Sweep = %d, %v; want nothing removed", n, err)
	}
	if got := c.w.SealedNames(); !slices.Equal(got, []string{f}) {
		t.Errorf("the digests after a sweep are of %v, want %s alone", got, f)
	}
	c.clock.at = c.clock.at.Add(2 * time.Hour)
	if n, err := c.cache("1.0.1").Sweep(3600); err != nil || n != 1 {
		t.Fatalf("Sweep past keep = %d, %v; want 1", n, err)
	}
	if got := c.w.SealedNames(); len(got) != 0 {
		t.Errorf("the digests of %v are left with no file", got)
	}
}
