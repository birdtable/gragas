package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestOnlyTheTagVouchesForAPackage: VouchTag answers the fingerprint the tag
// states, with the tag, whether that hash was given or none was. A tag that
// states none vouches for nothing under a hash that was given, and is refused
// as no built release under none; a versions folder vouches for nothing; and a
// tag that states another hash than the one given, or names another rulebook,
// is refused.
//
// Risk: a hash somebody typed stands in for the source, and a package is taken
// that the source never vouched for. Planted: the given hash answered for a
// silent tag; the stated hash not compared with the given one.
func TestOnlyTheTagVouchesForAPackage(t *testing.T) {
	t.Parallel()
	hash, other := release.TreeHash+strings.Repeat("a", 64), release.TreeHash+strings.Repeat("d", 64)
	commit := strings.Repeat("b", 40)
	says := func(first, print string) model.TagInfo {
		return model.TagInfo{Commit: commit, Annotated: true, Message: first + "\n\n" + print + "\n"}
	}
	stated, silent := says("release rules 1.0.0", "fingerprint: "+hash), says("release rules 1.0.0", "notes")
	light, folder := model.TagInfo{Commit: commit}, model.TagInfo{Folder: true}
	unreached := errors.New("the host did not answer")
	for _, c := range []struct {
		name    string
		info    model.TagInfo
		err     error
		given   string
		hash    string // what is vouched for, "" for nothing
		refused release.Cause
		// notBuilt and ofGiven are what the refusal says of itself
		notBuilt, ofGiven bool
	}{
		{name: "none given, one stated", info: stated, hash: hash},
		{name: "the one stated is given", info: stated, given: hash, hash: hash},
		{name: "another is given", info: stated, given: other, refused: release.HashMismatch, ofGiven: true},
		{name: "none given, none stated", info: silent, refused: release.HashEmpty, notBuilt: true},
		{name: "none given, a lightweight tag", info: light, refused: release.TagNotAnnotated, notBuilt: true},
		{name: "one given, none stated", info: silent, given: hash},
		{name: "one given, a lightweight tag", info: light, given: hash},
		{name: "a versions folder", info: folder},
		{name: "a versions folder, one given", info: folder, given: hash},
		{name: "another rulebook", info: says("release other 1.0.0", "fingerprint: "+hash), refused: release.TagMessageBad},
		{name: "a source not reached", err: unreached},
		{name: "no git", err: port.ErrUnavailable, given: hash},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			want := release.Want{Source: "https://example.test/rules", Version: "1.0.0", Name: "rules", ContentHash: c.given, Field: "--content-hash"}
			got, err := release.VouchTag(t.Context(), tagSays{info: c.info, err: c.err}, want)
			if c.err == nil && c.refused == "" {
				if want := (release.Vouch{Tag: c.info, Hash: c.hash}); err != nil || got != want {
					t.Errorf("VouchTag = %+v, %v; want %+v", got, err, want)
				}
				return
			}
			if err == nil || got != (release.Vouch{}) {
				t.Fatalf("VouchTag = %+v, %v; want an error and no answer", got, err)
			}
			r, ok := errors.AsType[*release.Refused](err)
			if ok != (c.refused != "") || ok && (r.Cause != c.refused || r.NotBuilt != c.notBuilt || r.Given != c.ofGiven) {
				t.Errorf("VouchTag's error = %#v; want the refusal %q, not built %t, of the given hash %t", err, c.refused, c.notBuilt, c.ofGiven)
			}
			if c.err != nil && !errors.Is(err, c.err) {
				t.Errorf("VouchTag's error = %v; want it to match %v", err, c.err)
			}
		})
	}
}
