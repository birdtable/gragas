package coreapi_test

import (
	"errors"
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
// source, also on a run that fetches and where the name is in no form a source
// has. Planted: the pin refused before the cache is read, the name fetched from,
// or its form given as what is wrong.
func TestAParentWithNoSourceIsReadFromTheCacheAndNeverFetched(t *testing.T) {
	t.Parallel()
	parent := releasedBook(t)
	parent.Identity.Extends, parent.Rules, parent.Exclusions = nil, []model.Rule{}, []model.Exclusion{}
	data := bookText(t, parent)
	tag := map[string]string{format.RulebookFile: releaseJSON(data)}
	hash := porttest.TreeSum(tag)
	const formless = "a name in no form of a source"
	for name, held := range map[string]string{"cached": hash, "not cached": "", formless: "", "cached with other content": porttest.TreeSum(map[string]string{format.RulebookFile: releaseJSON(data + "\n")})} {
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
			if name != formless {
				w.SeedRelease(named, "v"+e.Version, seeded)
			}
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

// TestAProjectIsNotToldToFetchItsReleasesParent: a release's book whose parent
// has an https:// source and is not in the releases cache is not ready. It says
// which release is missing and that no command of a project fetches it, and
// names no gragas fetch, which would fetch the pinned release alone. Planted:
// the parent's own refusal given as it is.
func TestAProjectIsNotToldToFetchItsReleasesParent(t *testing.T) {
	t.Parallel()
	w, l, ask := releasePin(t, func(*model.Book) {}, nil)
	book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
	if err != nil {
		t.Fatalf("BookAtLock: %v", err)
	}
	e := book.Identity.Extends
	if e == nil || !strings.HasPrefix(e.Source, "https://") {
		t.Fatalf("the release extends %+v; want a parent with an https:// source", e)
	}
	w.SeedRelease(e.Source, "v"+e.Version, map[string]string{format.RulebookFile: "{}"})
	_, err = coreapi.ResolvedOf(t.Context(), w.Ports(), ask, book)
	if _, ok := errors.AsType[*coreapi.ParentError](err); !ok {
		t.Fatalf("the parent not fetched: %v, want a *ParentError", err)
	}
	for _, want := range []string{e.Rulebook + " " + e.Version, e.Source, "does not fetch a release's parent in a project"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the parent not fetched: %v, want it to say %q", err, want)
		}
	}
	if next := coreapi.NextOf(err, ""); strings.Contains(err.Error()+next, "gragas fetch") {
		t.Errorf("the parent not fetched: %v, next %q; want no gragas fetch named", err, next)
	}
}
