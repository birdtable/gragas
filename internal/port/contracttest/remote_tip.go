package contracttest

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The lists the suite commits at From's tip, each withdrawing more.
const (
	listNone = "{\"withdrawn\": []}\n"
	listV1   = "{\"withdrawn\": [\"v1\"]}\n"
	listV2   = "{\"withdrawn\": [\"v1\", \"v2\"]}\n"
)

// remoteTip: two commits after the tag v1 on From's default branch, the
// second withdrawing v1; the read answers the second's list and names its
// commit, not cached. v1 still holds no list, so the read was not the
// tag's, and Fetch(v1) is answered as it was. A read again is the same; a
// later commit moves both the bytes and the commit; another file of the
// tip is read at that same commit.
func remoteTip(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Tip(TipList, listNone)
	s.Tip(TipList, listV1)
	got, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || string(got.Bytes) != listV1 || got.Cached || !isName(got.Commit) {
		t.Fatalf("TipFile(%s) = %q at %q, cached %v, %v; want %q at a commit's full name, not cached", TipList, got.Bytes, got.Commit, got.Cached, err, listV1)
	}
	root, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1) after the tip moved: %v", err)
	}
	if b, err := s.Read(root, TipList); err == nil {
		t.Errorf("the tag v1 holds %s = %q; want none, as it was tagged", TipList, b)
	}
	if b, err := s.Read(root, "rules.yaml"); err != nil || b != TheRelease()["rules.yaml"] {
		t.Errorf("the tag v1's rules.yaml = %q, %v; want the release's", b, err)
	}
	again, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || string(again.Bytes) != listV1 || again.Commit != got.Commit || again.Cached {
		t.Errorf("TipFile(%s) again = %q at %q, cached %v, %v; want %q at %q", TipList, again.Bytes, again.Commit, again.Cached, err, listV1, got.Commit)
	}
	s.Tip(TipList, listV2)
	moved, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || string(moved.Bytes) != listV2 || moved.Commit == got.Commit || !isName(moved.Commit) || moved.Cached {
		t.Fatalf("TipFile(%s) after one more commit = %q at %q, cached %v, %v; want %q at a commit other than %q", TipList, moved.Bytes, moved.Commit, moved.Cached, err, listV2, got.Commit)
	}
	other, err := s.R.TipFile(t.Context(), s.From, "presets/a.json")
	if err != nil || string(other.Bytes) != TheRelease()["presets/a.json"] || other.Commit != moved.Commit {
		t.Errorf("TipFile(presets/a.json) = %q at %q, %v; want %q at %q", other.Bytes, other.Commit, err, TheRelease()["presets/a.json"], moved.Commit)
	}
}

// remoteTipOffline: a read that reached From keeps its tip; From then
// moves and goes offline, and the read answers the kept tip's list,
// cached, naming the kept commit, not the commit From moved to.
func remoteTipOffline(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Tip(TipList, listV1)
	live, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || live.Cached {
		t.Fatalf("TipFile(%s) online = cached %v, %v; want a live read", TipList, live.Cached, err)
	}
	s.Tip(TipList, listV2)
	s.Offline()
	got, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || string(got.Bytes) != listV1 || got.Commit != live.Commit || !got.Cached {
		t.Errorf("TipFile(%s) offline = %q at %q, cached %v, %v; want the kept %q at %q, cached", TipList, got.Bytes, got.Commit, got.Cached, err, listV1, live.Commit)
	}
}

// remoteTipOfflineMissing: a read that reached From keeps its tip; From
// then goes offline, and a path the kept tip holds no file at matches
// fs.ErrNotExist beside an answer marked cached, naming the kept commit and
// no bytes, so a caller never takes a kept tip with no file for a live one.
// Online, the same path answers nothing beside fs.ErrNotExist.
func remoteTipOfflineMissing(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Tip(TipList, listV1)
	live, err := s.R.TipFile(t.Context(), s.From, TipList)
	if err != nil || live.Cached {
		t.Fatalf("TipFile(%s) online = cached %v, %v; want a live read", TipList, live.Cached, err)
	}
	if got, err := s.R.TipFile(t.Context(), s.From, "nothing.yaml"); !errors.Is(err, fs.ErrNotExist) || !zeroTip(got) {
		t.Errorf("TipFile(nothing.yaml) online = %q at %q, cached %v, %v; want fs.ErrNotExist and nothing", got.Bytes, got.Commit, got.Cached, err)
	}
	s.Offline()
	got, err := s.R.TipFile(t.Context(), s.From, "nothing.yaml")
	if !errors.Is(err, fs.ErrNotExist) || got.Bytes != nil || got.Commit != live.Commit || !got.Cached {
		t.Errorf("TipFile(nothing.yaml) offline = %q at %q, cached %v, %v; want fs.ErrNotExist beside the kept commit %q, cached, no bytes", got.Bytes, got.Commit, got.Cached, err, live.Commit)
	}
}

// remoteTipNone: From offline before any read reached it is
// port.ErrNotFetched, with no bytes and no commit; reads refused for their
// path before that reached nothing and kept nothing.
func remoteTipNone(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Tip(TipList, listV1)
	for _, p := range badTipPaths() {
		if _, err := s.R.TipFile(t.Context(), s.From, p); err == nil {
			t.Errorf("TipFile(%q) = nil error; want a refusal", p)
		}
	}
	s.Offline()
	if got, err := s.R.TipFile(t.Context(), s.From, TipList); !errors.Is(err, port.ErrNotFetched) || !zeroTip(got) {
		t.Errorf("TipFile(%s) offline with no tip kept = %q at %q, cached %v, %v; want port.ErrNotFetched and nothing", TipList, got.Bytes, got.Commit, got.Cached, err)
	}
}

// remoteTipRefuses: with a list at the tip, a read is refused, with nothing
// answered, for no source, and for a path that is empty, absolute, climbs
// or names .git; and a path the tip holds no file at matches
// fs.ErrNotExist: a folder, a pattern that would match the list, and the
// list named as a tag's file is or with a revision before it, which no
// read takes as more than a name.
func remoteTipRefuses(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Tip(TipList, listV1)
	if got, err := s.R.TipFile(t.Context(), "", TipList); err == nil || !zeroTip(got) {
		t.Errorf("TipFile with no source = %q, %v; want an error and nothing", got.Bytes, err)
	}
	for _, p := range badTipPaths() {
		if got, err := s.R.TipFile(t.Context(), s.From, p); err == nil || !zeroTip(got) {
			t.Errorf("TipFile(%q) = %q, %v; want a refusal and nothing", p, got.Bytes, err)
		}
	}
	for _, p := range []string{"presets", "withdrawn.*", "*.yaml", "nothing.yaml"} {
		if got, err := s.R.TipFile(t.Context(), s.From, p); !errors.Is(err, fs.ErrNotExist) || !zeroTip(got) {
			t.Errorf("TipFile(%q) = %q, %v; want fs.ErrNotExist and nothing", p, got.Bytes, err)
		}
	}
	for _, p := range []string{"v1:" + TipList, "refs/tags/v1:" + TipList, "HEAD:" + TipList, "v1/" + TipList} {
		if got, err := s.R.TipFile(t.Context(), s.From, p); err == nil || !zeroTip(got) {
			t.Errorf("TipFile(%q), a tag's or a revision's file, = %q, %v; want a refusal and nothing", p, got.Bytes, err)
		}
	}
}

// badTipPaths are paths no tip read takes: empty, absolute, climbing, or
// naming .git.
func badTipPaths() []string {
	return []string{"", "/" + TipList, "../" + TipList, "presets/../" + TipList, ".git/config", ".git/HEAD"}
}

// zeroTip is whether f answers nothing.
func zeroTip(f model.TipFile) bool { return f.Bytes == nil && f.Commit == "" && !f.Cached }
