package plugin_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// releaseSession answers for the plugins of a release as session does for a
// lock's, and keeps each release it was asked for.
type releaseSession struct {
	*session
	from []model.NamedRelease
}

func (s *releaseSession) PluginReleaseApprovals(ctx context.Context, from model.NamedRelease) ([]model.PluginApproval, error) {
	s.from = append(s.from, from)
	return s.PluginLockApprovals(ctx)
}

func (s *releaseSession) PluginReleaseApprove(ctx context.Context, from model.NamedRelease, d model.Digest) ([]model.PluginApproval, error) {
	s.from = append(s.from, from)
	return s.PluginLockApprove(ctx, d)
}

// theRelease is the words that name a release, and releaseLine the plan's line
// of it as the fake session makes a line.
func theRelease() model.NamedRelease {
	return model.NamedRelease{Source: "a b", Version: "1.0.0", ContentHash: "t2:" + strings.Repeat("0", 64)}
}

const releaseLine = "<gragas><plugin><approve><--from><a b><--version><1.0.0><--content-hash><t2:0000000000000000000000000000000000000000000000000000000000000000>"

func ofTheRelease(more ...string) []string {
	return append([]string{"approve", "--from", theRelease().Source, "--version", theRelease().Version, "--content-hash", theRelease().ContentHash}, more...)
}

// TestApproveARelease: the dry run asks for the release named, shows its words
// and each plugin, and ends on a line that keeps each word one word and holds
// the one digest; --apply approves for the digest given and says that nothing
// in the project changed.
//
// Risk: the line approves another release than the one shown. Planted: the
// line made without the content hash.
func TestApproveARelease(t *testing.T) {
	t.Parallel()
	s := &releaseSession{session: &session{lock: lockOf("alpha", "beta")}}
	runOn(t, s, ofTheRelease()...)
	rows, err := coreapi.LockRows(s.lock)
	if err != nil {
		t.Fatal(err)
	}
	if want := releaseLine[:len(releaseLine)-1] + "><--digest><" + string(rows) + "><--apply>"; s.ending == nil || s.ending.Word != model.Done || s.ending.Next != want || s.lockApplied != 0 {
		t.Fatalf("ending %+v, applied %d; want done on %q", s.ending, s.lockApplied, want)
	}
	screen := fmt.Sprint(s.ending.Lead)
	for _, want := range []string{theRelease().Source, theRelease().Version, theRelease().ContentHash, "alpha@1.0.0", "beta@1.0.0"} {
		if !strings.Contains(screen, want) {
			t.Errorf("the plan lacks %q: %s", want, screen)
		}
	}
	a := &releaseSession{session: &session{lock: lockOf("alpha", "beta"), apply: true}}
	runOn(t, a, ofTheRelease("--digest", string(dig), "--apply")...)
	if a.lockApplied != 1 || len(a.lockGiven) != 1 || a.lockGiven[0] != dig || a.ending.Word != model.Done || !strings.Contains(a.ending.What, "nothing in the project changed") {
		t.Errorf("applied %d for %v, ending %+v; want the release approved once for the digest given", a.lockApplied, a.lockGiven, a.ending)
	}
	for _, got := range append(s.from, a.from...) {
		if got.Source != theRelease().Source || got.Version != theRelease().Version || got.ContentHash != theRelease().ContentHash {
			t.Errorf("asked for %+v, want %+v", got, theRelease())
		}
	}
}

// TestApproveSaysWhereAReleasesCopyCameFrom: the plan says once where the copy
// came from, where the approvals say it, and has no such line where they don't.
//
// Risk: a person approves what an installed package gave and takes it for a
// fetched release. Planted: the line left out of the plan.
func TestApproveSaysWhereAReleasesCopyCameFrom(t *testing.T) {
	t.Parallel()
	const said = "from a made-up place"
	for _, copied := range []string{"", said} {
		lock := lockOf("alpha", "beta")
		for i := range lock {
			lock[i].Copy = copied
		}
		s := &releaseSession{session: &session{lock: lock}}
		runOn(t, s, ofTheRelease()...)
		if s.ending == nil || s.ending.Word != model.Done {
			t.Fatalf("ending %+v; want done", s.ending)
		}
		want := 0
		if copied != "" {
			want = 1
		}
		if screen := fmt.Sprint(s.ending.Lead); strings.Count(screen, said) != want || strings.Count(screen, "copy  ") != want {
			t.Errorf("with the copy %q the plan is %s; want %d line of it", copied, screen, want)
		}
	}
}

// TestApproveAReleaseEndsAsItsErrorSays: a release that is refused is refused,
// a digest that is not its plugins' is refused on the plan's line, one that is
// not here is not ready, and a digest where it ships no plugin is refused.
//
// Risk: a release that was never read ends as an approval. Planted:
// ErrReleaseNamed left out of the refusals.
func TestApproveAReleaseEndsAsItsErrorSays(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		s    *session
		word model.Word
		next string
	}{
		"refused":        {&session{err: fmt.Errorf("%w: its hash is another", coreapi.ErrReleaseNamed)}, model.Refused, "gragas plugin list"},
		"another digest": {&session{lock: lockOf("alpha"), applyErr: fmt.Errorf("%w: another was given", coreapi.ErrRowsDigest)}, model.Refused, releaseLine},
		"not here":       {&session{err: fmt.Errorf("%w: it is not in the cache", coreapi.ErrNotReady)}, model.NotReady, "gragas plugin list"},
		"no plugin":      {&session{}, model.Refused, "gragas plugin list"},
	} {
		c.s.apply = true
		s := &releaseSession{session: c.s}
		runOn(t, s, ofTheRelease("--digest", string(dig), "--apply")...)
		if s.ending == nil || s.ending.Word != c.word || s.ending.Next != c.next || s.lockApplied != 0 {
			t.Errorf("%s: ending %+v, applied %d; want %v on %q", name, s.ending, s.lockApplied, c.word, c.next)
		}
	}
}

// TestApproveNamesOneThing: a release beside a name or --from-lock is refused,
// and so is one named by less than its three words. Nothing is asked for.
//
// Risk: of two things named, the one approved is not the one meant. Planted:
// the flags of a release left unread beside a name.
func TestApproveNamesOneThing(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{
		ofTheRelease("alpha"), ofTheRelease("--from-lock"),
		{"approve", "--from", "a"}, {"approve", "--from", "a", "--version", "1.0.0"}, {"approve", "--version", "1.0.0"},
		{"approve", "alpha", "--content-hash", theRelease().ContentHash}, {"approve", "--from", "", "--version", "1.0.0", "--content-hash", theRelease().ContentHash},
	} {
		s := &releaseSession{session: &session{lock: lockOf("alpha"), shown: shownPlugin()}}
		runOn(t, s, args...)
		if s.ending == nil || s.ending.Word != model.Refused || len(s.from) != 0 || s.lockApplied != 0 {
			t.Errorf("%v: ending %+v, asked for %v; want refused", args, s.ending, s.from)
		}
	}
}
