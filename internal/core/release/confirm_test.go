package release_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// TestOnlyATagThatStatesTheHashConfirmsARelease: ConfirmTag answers the tag
// where it states the content hash that is wanted. A tag that states another,
// or another rulebook's, is refused; one that states none, and a versions
// folder, are not ready; a source not reached and a run with no git keep their
// error; and none of these answers a commit.
//
// Risk: a release the source never had, or has with other files, is taken from
// a folder a pull request commits. Planted: a tag that states nothing answered
// as a yes; the stated hash not compared.
func TestOnlyATagThatStatesTheHashConfirmsARelease(t *testing.T) {
	t.Parallel()
	hash, other := release.TreeHash+strings.Repeat("a", 64), release.TreeHash+strings.Repeat("d", 64)
	commit := strings.Repeat("b", 40)
	says := func(first, print string) model.TagInfo {
		return model.TagInfo{Commit: commit, Annotated: true, Message: first + "\n\n" + print + "\n"}
	}
	unreached := errors.New("the host did not answer")
	for _, c := range []struct {
		name     string
		info     model.TagInfo
		err      error
		refused  release.Cause
		notReady bool
	}{
		{name: "the hash", info: says("release rules 1.0.0", "fingerprint: "+hash)},
		{name: "another hash", info: says("release rules 1.0.0", "fingerprint: "+other), refused: release.HashMismatch},
		{name: "another rulebook", info: says("release other 1.0.0", "fingerprint: "+hash), refused: release.TagMessageBad},
		{name: "a release's message with no hash", info: says("release rules 1.0.0", "notes"), notReady: true},
		{name: "a lightweight tag", info: model.TagInfo{Commit: commit}, notReady: true},
		{name: "a versions folder", info: model.TagInfo{Folder: true}, notReady: true},
		{name: "a source not reached", err: unreached},
		{name: "no git", err: port.ErrUnavailable, notReady: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			want := release.Want{Source: "https://example.test/rules", Version: "1.0.0", Name: "rules", ContentHash: hash}
			info, err := release.ConfirmTag(t.Context(), tagSays{info: c.info, err: c.err}, want)
			if c.err == nil && c.refused == "" && !c.notReady {
				if err != nil || info != c.info {
					t.Errorf("ConfirmTag = %+v, %v; want %+v", info, err, c.info)
				}
				return
			}
			if err == nil || info != (model.TagInfo{}) {
				t.Fatalf("ConfirmTag = %+v, %v; want an error and no answer", info, err)
			}
			if r, ok := errors.AsType[*release.Refused](err); ok != (c.refused != "") || ok && r.Cause != c.refused {
				t.Errorf("ConfirmTag's error = %v; want the refusal %q", err, c.refused)
			}
			if _, ok := errors.AsType[*release.NotReady](err); ok != c.notReady {
				t.Errorf("ConfirmTag's error = %v; want not ready %t", err, c.notReady)
			}
			if c.err != nil && !errors.Is(err, c.err) {
				t.Errorf("ConfirmTag's error = %v; want it to match %v", err, c.err)
			}
		})
	}
	if _, err := release.ConfirmTag(t.Context(), tagSays{info: says("release rules 1.0.0", "notes")}, release.Want{Source: "https://example.test/rules", Version: "1.0.0", Name: "rules"}); err == nil {
		t.Error("ConfirmTag with no content hash: no error; want one, since nothing could be confirmed")
	}
}
