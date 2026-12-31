package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestABaseIsReadHeldToItsFingerprint: the base's release is fetched and held
// to the fingerprint rulebook.json gives; with none the refusal gives the
// fetched one, and with another it shows both. Planted failure: a base is
// taken with no fingerprint written.
func TestABaseIsReadHeldToItsFingerprint(t *testing.T) {
	t.Parallel()
	w, _ := completed(t)
	book := func(hash string) model.Book {
		return model.Book{Identity: model.RulebookIdentity{Base: &model.Base{Name: parentSource, Version: "0.9.0", Fingerprint: model.Digest(hash)}}}
	}
	rs := parentReleases(w)
	rs.Fetch = true
	read := func(hash string) string {
		got, err := coreapi.ReadBase(t.Context(), w.Ports(), rs, book(hash))
		if err != nil {
			return err.Error()
		}
		if !got {
			return "no base"
		}
		return ""
	}
	files, _ := parentRelease(standIn(t))
	has := w.SeedAnnotatedRelease(parentSource, parentTag, parentSource, files)
	if said := read(""); !strings.Contains(said, "base.fingerprint is empty") || !strings.Contains(said, has) {
		t.Errorf("no fingerprint: %q", said)
	}
	other := "t2:" + strings.Repeat("0", 64)
	if said := read(other); !strings.Contains(said, other) || !strings.Contains(said, has) {
		t.Errorf("another fingerprint: %q", said)
	}
	if said := read(has); said != "" {
		t.Errorf("the base's own fingerprint: %q", said)
	}
}
