package release_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tagSays is a Medium that answers Tag alone, with info or err.
type tagSays struct {
	port.Medium
	info model.TagInfo
	err  error
}

func (m tagSays) Tag(context.Context, string, string) (model.TagInfo, error) { return m.info, m.err }

// TestATagsMessageThatNamesAnotherReleaseIsRefused: AskTag answers the commit
// and the fingerprint of the tag of the release asked for. A message of
// another rulebook or version, and one whose fingerprint is none, are refused;
// a tag that states no fingerprint is answered with none; and a refusal, a
// source that is not reached and a run with no git answer no commit.
func TestATagsMessageThatNamesAnotherReleaseIsRefused(t *testing.T) {
	t.Parallel()
	hash := release.TreeHash + strings.Repeat("a", 64)
	commit := strings.Repeat("b", 40)
	says := func(first, print string) model.TagInfo {
		return model.TagInfo{Commit: commit, Annotated: true, Message: first + "\n\n" + print + "\n"}
	}
	unreached := errors.New("the host did not answer")
	for _, c := range []struct {
		name, stated string
		info         model.TagInfo
		err          error
		refused      bool
	}{
		{name: "the release", info: says("release rules 1.0.0", "fingerprint: "+hash), stated: hash},
		{name: "a lightweight tag", info: model.TagInfo{Commit: commit}},
		{name: "a rulebook's source", info: says("one", "a tag of the source")},
		{name: "a versions folder", info: model.TagInfo{Folder: true}},
		{name: "another rulebook", info: says("release other 1.0.0", "fingerprint: "+hash), refused: true},
		{name: "another version", info: says("release rules 1.0.1", "fingerprint: "+hash), refused: true},
		{name: "no fingerprint's form", info: says("release rules 1.0.0", "fingerprint: t2:abc"), refused: true},
		{name: "a source not reached", err: unreached},
		{name: "no git", err: port.ErrUnavailable},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			want := release.Want{Source: "https://example.test/rules", Version: "1.0.0", Name: "rules"}
			info, stated, err := release.AskTag(t.Context(), tagSays{info: c.info, err: c.err}, want)
			if c.refused || c.err != nil {
				if err == nil || info != (model.TagInfo{}) || stated != "" {
					t.Fatalf("AskTag = %+v, %q, %v; want an error and no answer", info, stated, err)
				}
				if r, ok := errors.AsType[*release.Refused](err); ok != c.refused || ok && r.Cause != release.TagMessageBad {
					t.Errorf("AskTag's error = %v; want refused %v", err, c.refused)
				}
				if c.err != nil && !errors.Is(err, c.err) {
					t.Errorf("AskTag's error = %v; want it to match %v", err, c.err)
				}
				return
			}
			if err != nil || info != c.info || stated != c.stated {
				t.Errorf("AskTag = %+v, %q, %v; want %+v, %q", info, stated, err, c.info, c.stated)
			}
		})
	}
	if _, _, err := release.AskTag(t.Context(), tagSays{}, release.Want{Source: "https://example.test/rules", Version: "1.0.0"}); err == nil {
		t.Error("AskTag with no rulebook's name: no error; want one, since no message could be held to it")
	}
}
