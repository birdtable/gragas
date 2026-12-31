package coreapi_test

import (
	"slices"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestEveryReleaseOfAPinIsRead: the book of a pin of two releases holds the
// rules of both, a rule both give the same once and naming both, and a second
// release's other rules under its name, and a preset the two give differently
// refuses the read; a file is read from the
// release that has it. Risk: a rulebook a pin lists is left out of what a project
// is held to, or takes the first one's ids.
func TestEveryReleaseOfAPinIsRead(t *testing.T) {
	t.Parallel()
	const source, preset, own = "https://example.com/second.git", "presets/lint-a/a.json", "presets/lint-b/b.json"
	for name, second := range map[string]string{"one preset": `{"k":1}`, "two presets": `{"k":2}`} {
		w, l, ask := releasePin(t, func(*model.Book) {}, map[string]string{preset: `{"k":1}`})
		doc := releasedBook(t)
		other := releasedBook(t)
		other.Rules = slices.Clone(other.Rules[:2])
		other.Rules[1].Statement += " Apart."
		tag := map[string]string{format.RulebookFile: releaseJSON(bookText(t, other)), preset: second, own: `{"own":true}`}
		hash := porttest.TreeSum(tag)
		w.SeedRelease(source, "v1.0.0", tag)
		if _, err := release.Fetch(t.Context(), port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, w.Ports().Tree, releasesCache,
			release.Want{Source: source, Version: "1.0.0", ContentHash: hash}, nil); err != nil {
			t.Fatalf("Fetch the second release: %v", err)
		}
		l.Pin.More = []model.PinEntry{{Rulebook: "second", Source: source, Version: "1.0.0"}}
		l.Records.Lock.Rulebooks = append(l.Records.Lock.Rulebooks, model.LockRulebook{Release: "second", Version: "1.0.0", Fingerprint: hash})
		book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
		if name == "two presets" {
			if err == nil {
				t.Errorf("%s: the book is read", name)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: BookAtLock = %v", name, err)
		}
		for at, want := range map[string]string{preset: `{"k":1}`, own: `{"own":true}`} {
			if data, err := coreapi.ListedAtLock(t.Context(), w.Ports(), l, ask, at); err != nil || string(data) != want {
				t.Errorf("%s: %s = %q, %v; want the file of the release that has it", name, at, data, err)
			}
		}
		books := map[model.RuleID][]string{}
		for _, r := range book.Rules {
			books[r.ID] = r.Books
		}
		same, apart := doc.Rules[0].ID, doc.Rules[1].ID
		if len(book.Rules) != len(doc.Rules)+1 || !slices.Equal(books[same], []string{"example", "second"}) ||
			!slices.Equal(books[apart], []string{"example"}) || !slices.Equal(books["second:"+apart], []string{"second"}) {
			t.Errorf("%s: %d rules, %v, %v, %v", name, len(book.Rules), books[same], books[apart], books["second:"+apart])
		}
	}
}
