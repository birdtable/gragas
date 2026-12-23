package coreapi_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	mc "github.com/birdtable/gragas/internal/model/contract"
)

// digestList is the list of its files that a release of the old layout held:
// the header, then each file by its digest, in byte order of path.
func digestList(files map[string]string) string {
	out := "gragas-digests 1\n"
	for _, p := range slices.Sorted(maps.Keys(files)) {
		out += digest.Hex([]byte(files[p])) + "  " + p + "\n"
	}
	return out
}

// TestAnEditOfACachedReleaseIsNeverRead: a project pinned to a release whose
// cached copy was edited is refused, and the edit is never the answer: a rule
// file or the bundle edited, alone or with a list of the files' digests
// written into the copy to match. A release holds no such list: one written
// in is refused as the layout of old releases. The same copy unedited answers
// with its bundle's rules, the control.
// Risk: a release read from a copy that only a list in that copy holds is
// rewritten whole by whoever can write the cache.
func TestAnEditOfACachedReleaseIsNeverRead(t *testing.T) {
	t.Parallel()
	const edited = "edited in the cache"
	const listPath, rulePath = "release/digests.txt", "language/go/rules/errors.yaml"
	doc := fixtureBundleDoc(t)
	parentless(&doc)
	data, err := contract.Encode(contract.Bundle, doc)
	if err != nil {
		t.Fatalf("Encode the bundle: %v", err)
	}
	published := map[string]string{format.RulebookFile: releaseJSON(string(data)), rulePath: goRules(rule("go.errors.1", "active", "lint-a", "k"))}
	changed := doc
	changed.Rules = slices.Clone(doc.Rules)
	changed.Rules[0].Statement = mc.Text(edited)
	editedBundle, err := contract.Encode(contract.Bundle, changed)
	if err != nil {
		t.Fatalf("Encode the edited bundle: %v", err)
	}
	for _, c := range []struct {
		name, file, body string
		listed           bool
	}{
		{name: "a rule file", file: rulePath, body: goRules(rule("go.errors.1", "active", "lint-a", edited))},
		{name: "a rule file and the list", file: rulePath, body: goRules(rule("go.errors.1", "active", "lint-a", edited)), listed: true},
		{name: "the bundle", file: format.RulebookFile, body: releaseJSON(string(editedBundle))},
		{name: "the bundle and the list", file: format.RulebookFile, body: releaseJSON(string(editedBundle)), listed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w, l, ask := releasePin(t, parentless, map[string]string{rulePath: published[rulePath]})
			if _, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask); err != nil {
				t.Fatalf("BookAtLock of the copy unedited = %v, want its book", err)
			}
			files := maps.Clone(published)
			files[c.file] = c.body
			want := l.Pin.ContentHash
			if c.listed {
				files[listPath] = digestList(files)
				want = "release entry"
			}
			w.Seed(string(l.Rulebook), files)

			book, err := coreapi.BookAtLock(t.Context(), w.Ports(), l, ask)
			if err == nil {
				t.Fatalf("BookAtLock of the edited copy = a book whose first rule says %q, want a refusal", book.Rules[0].Statement)
			}
			if !strings.Contains(err.Error(), want) {
				t.Errorf("BookAtLock = %v, want %q named", err, want)
			}
		})
	}
}
