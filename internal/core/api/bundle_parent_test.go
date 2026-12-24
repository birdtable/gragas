package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAReleaseResolvesThroughTheParentItsBundleNames: a release whose bundle
// names its parent's source is resolved through the parent once that is in the
// releases cache, and one whose bundle names none is not ready and says so.
// Risk: explain on a release of a rulebook with a parent is never ready.
func TestAReleaseResolvesThroughTheParentItsBundleNames(t *testing.T) {
	t.Parallel()
	const source = "https://example.com/parent.git"
	parent := releasedBook(t)
	// a parent that holds no rule, so no id or part of the child's meets one of
	// its own
	parent.Identity.Extends, parent.Rules, parent.Exclusions = nil, []model.Rule{}, []model.Exclusion{}
	data := bookText(t, parent)
	tag := map[string]string{format.RulebookFile: releaseJSON(data)}
	hash := porttest.TreeSum(tag)
	for name, named := range map[string]string{"named": source, "not named": "", "a path on a machine": "../parent.git"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, ask := releasePin(t, func(d *model.Book) {
				d.Identity.Extends.Source = named
				d.Exclusions = []model.Exclusion{}
				d.Identity.Extends.ContentHash = model.Digest(hash)
			}, nil)
			e := releasedBook(t).Identity.Extends
			w.SeedRelease(source, "v"+e.Version, tag)
			if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
				release.Want{Source: source, Version: e.Version, ContentHash: hash}, nil); err != nil {
				t.Fatalf("Fetch the parent: %v", err)
			}
			book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
			if err != nil {
				t.Fatalf("BookAtLock: %v", err)
			}
			_, err = coreapi.ResolvedOf(t.Context(), w.Ports(), ask, book)
			switch {
			case named == source && err != nil:
				t.Errorf("resolved through the named parent: %v", err)
			case named == "" && (err == nil || !strings.Contains(err.Error(), "names no source")):
				t.Errorf("resolved with no source: %v, want not ready saying the release names none", err)
			case named != "" && named != source && (err == nil || !strings.Contains(err.Error(), "identity.extends.source") || strings.Contains(err.Error(), named)):
				t.Errorf("resolved with a source in another form: %v, want it refused by the field's name and the value not said", err)
			}
		})
	}
}

// TestAParentWithNoSourceIsReadFromTheCacheAndNeverFetched: a release's book that
// names no source for its parent reads the parent the releases cache holds under the rulebook's
// name, and one the cache lacks is not ready, saying the release names no
// source, also on a run that fetches. Planted: the pin refused before the
// cache is read, or the name fetched from.
func TestAParentWithNoSourceIsReadFromTheCacheAndNeverFetched(t *testing.T) {
	t.Parallel()
	parent := releasedBook(t)
	parent.Identity.Extends, parent.Rules, parent.Exclusions = nil, []model.Rule{}, []model.Exclusion{}
	data := bookText(t, parent)
	tag := map[string]string{format.RulebookFile: releaseJSON(data)}
	hash := porttest.TreeSum(tag)
	for name, held := range map[string]string{"cached": hash, "not cached": "", "cached with other content": porttest.TreeSum(map[string]string{format.RulebookFile: releaseJSON(data + "\n")})} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l, ask := releasePin(t, func(d *model.Book) {
				d.Identity.Extends.Source = ""
				// a name the child's own release is not cached under
				d.Identity.Extends.Rulebook = "base"
				d.Exclusions = []model.Exclusion{}
				d.Identity.Extends.ContentHash = model.Digest(hash)
			}, nil)
			e := releasedBook(t).Identity.Extends
			const named = "base"
			seeded := tag
			if held != "" && held != hash {
				seeded = map[string]string{format.RulebookFile: releaseJSON(data + "\n")}
			}
			w.SeedRelease(named, "v"+e.Version, seeded)
			if held != "" {
				if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
					release.Want{Source: named, Version: e.Version, ContentHash: held}, nil); err != nil {
					t.Fatalf("Fetch the parent: %v", err)
				}
			}
			book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
			if err != nil {
				t.Fatalf("BookAtLock: %v", err)
			}
			ask.Releases.Fetch = true
			// twice: a first run that fetched would leave the second one reading
			for range 2 {
				_, err = coreapi.ResolvedOf(t.Context(), w.Ports(), ask, book)
				switch {
				case held == hash && err != nil:
					t.Errorf("a cached parent with no source: %v, want it read", err)
				case held != hash && (err == nil || !strings.Contains(err.Error(), "names no source")):
					t.Errorf("no source and no cached parent: %v, want not ready saying the release names none, and nothing fetched", err)
				case held != "" && held != hash && !strings.Contains(err.Error(), "another fingerprint"):
					t.Errorf("a cached parent with other content: %v, want both facts said", err)
				}
			}
		})
	}
}
