package config_test

import (
	"path/filepath"
	"strings"
	"testing"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/config"
)

// TestCachePathNamesOnlyTheKindsAndDigests: a folder other than the two
// kinds, or a name not a digest, has no path.
func TestCachePathNamesOnlyTheKindsAndDigests(t *testing.T) {
	t.Parallel()
	d := strings.Repeat("ab", 32)
	for _, c := range []struct{ folder, digest, want string }{
		{config.ExplainFolder, d, "explain/" + d},
		{config.ConfigFolder, d, "config/" + d},
		{"journal", d, ""},
		{config.ExplainFolder, "../x", ""},
		{config.ExplainFolder, strings.ToUpper(d), ""},
		{config.ExplainFolder, d + "-" + d, ""},
		{config.AnswersFolder, d + "-" + d, "answers/" + d + "-" + d},
		{config.AnswersFolder, d, ""},
		{config.AnswersFolder, d + "-../x", ""},
	} {
		if got := config.CachePath(c.folder, c.digest); got != c.want {
			t.Errorf("CachePath(%q, %q) = %q, want %q", c.folder, c.digest, got, c.want)
		}
	}
}

// TestTheCacheFileIsUnderTheCacheFolderAndItsParentHoldsIt: a cache path is
// placed in the cache folder, whose parent and name CacheParent answers; a
// machine with no cache folder has neither.
func TestTheCacheFileIsUnderTheCacheFolderAndItsParentHoldsIt(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(testenv.TempDir(t), "gragas")
	c := config.Config{CacheDir: dir}
	d := strings.Repeat("0", 64)
	rel := config.CachePath(config.ExplainFolder, d)
	if got, want := c.CacheFile(rel), filepath.Join(dir, "explain", d); got != want {
		t.Errorf("CacheFile = %q, want %q", got, want)
	}
	if parent, name := c.CacheParent(); parent != filepath.Dir(dir) || name != "gragas" {
		t.Errorf("CacheParent = %q, %q", parent, name)
	}
	none := config.Config{}
	if f := none.CacheFile(rel); f != "" {
		t.Errorf("CacheFile with no cache folder = %q", f)
	}
	if p, n := none.CacheParent(); p != "" || n != "" {
		t.Errorf("CacheParent with no cache folder = %q, %q", p, n)
	}
}
