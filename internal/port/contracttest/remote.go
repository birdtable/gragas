package contracttest

import (
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// RemoteSetup is the Remote under test and what the suite runs it on.
type RemoteSetup struct {
	R port.Remote
	// Root is a repository with a commit, whose file "rules.yaml" holds
	// "one\n" at that commit and in the work tree.
	Root model.Root
	// Write sets the file at the slash path p of Root's work tree to c.
	Write func(p, c string)
	// From is a source that holds the tags v1 and light, whose files are
	// TheRelease: v1 is an annotated tag whose message is TheTagMessage, and light
	// a lightweight tag. Both name a commit.
	From string
	// Read answers the file at the slash path p of a fetched root.
	Read func(root model.Root, p string) (string, error)
	// Plant sets the file at the slash path p of a fetched root to c, as a
	// hand on the disk would, past the adapter.
	Plant func(root model.Root, p, c string)
	// Tip makes a commit on From's default branch, after the tag v1, that
	// sets the file at the slash path p to c over what the branch held, as a
	// push to From does; v1 stays where it was. The branch holds TheRelease
	// before the first Tip.
	Tip func(p, c string)
	// Fetch brings the tag of From into the releases cache and answers its
	// root, as the storage medium's Release does for the version the tag
	// names; Fetched answers that root from the cache alone, or an error
	// matching port.ErrNotFetched; TagInfo answers what the tag says, from the
	// cache alone, or that error. The Remote port has none of the three: the
	// setup reaches them through the adapter's own, or through Medium.
	Fetch   func(from, tag string) (model.Root, error)
	Fetched func(from, tag string) (model.Root, error)
	TagInfo func(from, tag string) (model.TagInfo, error)
	// Versions lists the versions of From, as the storage medium's Versions
	// does, and answers its error.
	Versions func(from string) error
	// Offline makes From unreachable, as a host that is down is, for every
	// later call; what the releases cache holds stays.
	Offline func()
	// Folder makes a folder outside Root's work tree holding files, by
	// slash path, and answers its absolute path: a release folder TagFolder
	// stores. Root's repository has an identity to commit as.
	Folder func(files map[string]string) string
}

// TipList is the path of the file the suite reads at From's tip.
const TipList = "withdrawn.yaml"

// RemoteMaker makes the setup for one subtest.
type RemoteMaker func(t *testing.T) RemoteSetup

// TheTagMessage is the message of the annotated tag v1 of the suite's source.
const TheTagMessage = "release rules 1.0.0\n\nfingerprint: t2:" + "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef" + "\n"

// TheRelease is the files of the tag v1 of the suite's source.
func TheRelease() map[string]string {
	return map[string]string{"rules.yaml": "r: 1\n", "presets/a.json": "{}\n"}
}

// Remote runs the Remote suite against the port build answers: a fetch
// answers the tag's files, again the same, and refuses what it cannot
// fetch; a commit of a change is made once and refuses what is not one;
// a tag is made once on a commit and refuses what it lacks.
func Remote(t *testing.T, build RemoteMaker) {
	t.Helper()
	t.Run("a fetched tag is a root holding its files", func(t *testing.T) { remoteFetch(t, build(t)) })
	t.Run("a fetch with no source, no tag or a tag not there is an error", func(t *testing.T) { remoteFetchRefuses(t, build(t)) })
	t.Run("a tag is fetched only once Fetch has fetched it", func(t *testing.T) { remoteFetched(t, build(t)) })
	t.Run("a source in no form this machine fetches from is port.ErrSourceForm", func(t *testing.T) { remoteSourceForm(t, build(t)) })
	t.Run("a fetched tag answers its commit and message, annotated or not, and one not fetched is port.ErrNotFetched", func(t *testing.T) { remoteTagInfo(t, build(t)) })
	t.Run("a fetched tree's sum is t2: and 64 hex digits, and a byte planted in the cached copy moves it", func(t *testing.T) { remoteSum(t, build(t)) })
	t.Run("a discarded copy is fetched afresh, and a root outside the cache is refused", func(t *testing.T) { remoteDiscard(t, build(t)) })
	t.Run("a tip file is read at the default branch's latest commit, never at the tag", func(t *testing.T) { remoteTip(t, build(t)) })
	t.Run("offline, a tip file is read at the tip the cache kept, naming its commit", func(t *testing.T) { remoteTipOffline(t, build(t)) })
	t.Run("offline, a file the kept tip lacks is fs.ErrNotExist beside the kept commit, cached", func(t *testing.T) { remoteTipOfflineMissing(t, build(t)) })
	t.Run("offline with no tip kept, a tip file is port.ErrNotFetched", func(t *testing.T) { remoteTipNone(t, build(t)) })
	t.Run("a tip file at another path, a tag's or no file's, is refused", func(t *testing.T) { remoteTipRefuses(t, build(t)) })
	t.Run("a commit of a change answers its name, and the same again is an error", func(t *testing.T) { remoteCommit(t, build(t)) })
	t.Run("a commit with no path or no message is an error", func(t *testing.T) { remoteCommitRefuses(t, build(t)) })
	t.Run("a folder is tagged once, again is fs.ErrExist, and one with no message is an error", func(t *testing.T) { remoteTagFolder(t, build(t)) })
}

func remoteFetch(t *testing.T, s RemoteSetup) {
	t.Helper()
	root, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1): %v", err)
	}
	for p, want := range TheRelease() {
		if got, err := s.Read(root, p); err != nil || got != want {
			t.Errorf("the fetched %s = %q, %v; want %q", p, got, err, want)
		}
	}
	again, err := s.Fetch(s.From, "v1")
	if err != nil || again != root {
		t.Errorf("Fetch(v1) again = %q, %v; want %q", again, err, root)
	}
}

func remoteFetchRefuses(t *testing.T, s RemoteSetup) {
	t.Helper()
	for _, c := range [][2]string{{s.From, "v9"}, {s.From, ""}, {"", "v1"}} {
		if got, err := s.Fetch(c[0], c[1]); err == nil || got != "" {
			t.Errorf("Fetch(%q, %q) = %q, %v; want an error and no root", c[0], c[1], got, err)
		}
	}
}

func remoteFetched(t *testing.T, s RemoteSetup) {
	t.Helper()
	if got, err := s.Fetched(s.From, "v1"); !errors.Is(err, port.ErrNotFetched) || got != "" {
		t.Errorf("Fetched(v1) before a Fetch = %q, %v; want port.ErrNotFetched and no root", got, err)
	}
	root, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1): %v", err)
	}
	if got, err := s.Fetched(s.From, "v1"); err != nil || got != root {
		t.Errorf("Fetched(v1) after a Fetch = %q, %v; want %q", got, err, root)
	}
	if got, err := s.Fetched(s.From, "v9"); !errors.Is(err, port.ErrNotFetched) || got != "" {
		t.Errorf("Fetched(v9), a tag never fetched, = %q, %v; want port.ErrNotFetched and no root", got, err)
	}
}

func remoteSourceForm(t *testing.T, s RemoteSetup) {
	t.Helper()
	for _, from := range []string{"rules/book", "git.example:rules/book", "http://git.example/rules", "https://git.example"} {
		_, fetch := s.Fetch(from, "v1")
		_, fetched := s.Fetched(from, "v1")
		for call, err := range map[string]error{"Fetch": fetch, "Fetched": fetched, "Versions": s.Versions(from)} {
			if !errors.Is(err, port.ErrSourceForm) {
				t.Errorf("%s from %q = %v; want port.ErrSourceForm", call, from, err)
			}
		}
	}
}

func remoteTagInfo(t *testing.T, s RemoteSetup) {
	t.Helper()
	if _, err := s.TagInfo(s.From, "v1"); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("TagInfo(v1) before a Fetch = %v; want port.ErrNotFetched", err)
	}
	if _, err := s.Fetch(s.From, "v1"); err != nil {
		t.Fatalf("Fetch(v1): %v", err)
	}
	annotated, err := s.TagInfo(s.From, "v1")
	if err != nil {
		t.Fatalf("TagInfo(v1): %v", err)
	}
	if !annotated.Annotated || strings.TrimSpace(annotated.Message) != strings.TrimSpace(TheTagMessage) || !isCommit(annotated.Commit) {
		t.Errorf("TagInfo(v1) = %+v; want an annotated tag with the message %q and a commit of 40 lowercase hex digits", annotated, TheTagMessage)
	}
	if _, err := s.TagInfo(s.From, "light"); !errors.Is(err, port.ErrNotFetched) {
		t.Errorf("TagInfo(light), a tag not fetched, = %v; want port.ErrNotFetched", err)
	}
	if _, err := s.Fetch(s.From, "light"); err != nil {
		t.Fatalf("Fetch(light): %v", err)
	}
	light, err := s.TagInfo(s.From, "light")
	if err != nil {
		t.Fatalf("TagInfo(light): %v", err)
	}
	if light.Annotated || light.Message != "" || !isCommit(light.Commit) {
		t.Errorf("TagInfo(light) = %+v; want a lightweight tag, no message, and a commit", light)
	}
}

// isCommit is true for a full object name: 40 lowercase hex digits.
func isCommit(c string) bool {
	return len(c) == 40 && strings.Trim(c, "0123456789abcdef") == ""
}

func remoteSum(t *testing.T, s RemoteSetup) {
	t.Helper()
	root, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1): %v", err)
	}
	sum, err := s.R.Sum(t.Context(), root)
	hex, ok := strings.CutPrefix(sum, "t2:")
	if err != nil || !ok || len(hex) != 64 || strings.Trim(hex, "0123456789abcdef") != "" {
		t.Fatalf("Sum of the fetched tree = %q, %v; want t2: and 64 lowercase hex digits", sum, err)
	}
	if again, err := s.R.Sum(t.Context(), root); err != nil || again != sum {
		t.Errorf("Sum again = %q, %v; want %q", again, err, sum)
	}
	walked, err := s.R.SumFiles(t.Context(), root)
	if err != nil || walked.Root != root || walked.Fingerprint != sum {
		t.Errorf("SumFiles = %q of %q, %v; want Sum's %q of %q", walked.Fingerprint, walked.Root, err, sum, root)
	}
	want := map[string]string{}
	for p := range TheRelease() {
		text, err := s.Read(root, p)
		if err != nil {
			t.Fatalf("read %s of the fetched release: %v", p, err)
		}
		want[p] = digest.Hex([]byte(text))
	}
	if !maps.Equal(walked.Files, want) {
		t.Errorf("SumFiles lists %v, want each file of the release by the digest of its bytes, %v", walked.Files, want)
	}
	s.Plant(root, ".git/HEAD", "ref: refs/heads/planted\n")
	if beside, err := s.R.SumFiles(t.Context(), root); err != nil || beside.Fingerprint != sum || !maps.Equal(beside.Files, want) {
		t.Errorf("SumFiles beside a planted .git/HEAD = %q, %v, %v; want %q and the release's files alone", beside.Fingerprint, beside.Files, err, sum)
	}
	s.Plant(root, "rules.yaml", "r: 2\n")
	cached, err := s.Fetched(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetched(v1) after a planted byte: %v", err)
	}
	if planted, err := s.R.Sum(t.Context(), cached); err != nil || planted == sum {
		t.Errorf("Sum of the cached copy after a planted byte = %q, %v; want a sum other than %q", planted, err, sum)
	}
}

func remoteDiscard(t *testing.T, s RemoteSetup) {
	t.Helper()
	root, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1): %v", err)
	}
	// the repository, the cache's folder above the copy, a file in the copy,
	// and a folder whose name only begins as the cache's does, which a
	// check of the path's text alone takes as below it
	near := model.Root(filepath.Join(filepath.Dir(string(root))+"x", filepath.Base(string(root))))
	for _, outside := range []model.Root{s.Root, model.Root(filepath.Dir(string(root))), model.Root(filepath.Join(string(root), "rules.yaml")), near} {
		if err := s.R.Discard(t.Context(), outside); !errors.Is(err, port.ErrOutside) {
			t.Errorf("Discard(%s), no folder Fetch placed, = %v; want port.ErrOutside", outside, err)
		}
	}
	if got, err := s.Read(s.Root, "rules.yaml"); err != nil || got != "one\n" {
		t.Errorf("the repository's rules.yaml after the refused Discard = %q, %v; want it as it was", got, err)
	}
	if got, err := s.Read(root, "rules.yaml"); err != nil || got != TheRelease()["rules.yaml"] {
		t.Errorf("the copy's rules.yaml after the refused Discard = %q, %v; want the release's %q", got, err, TheRelease()["rules.yaml"])
	}
	if got, err := s.Fetched(s.From, "v1"); err != nil || got != root {
		t.Errorf("Fetched(v1) after the refused Discard = %q, %v; want %q still there", got, err, root)
	}
	s.Plant(root, "rules.yaml", "r: 2\n")
	if err := s.R.Discard(t.Context(), root); err != nil {
		t.Fatalf("Discard of the fetched root: %v", err)
	}
	if got, err := s.Fetched(s.From, "v1"); !errors.Is(err, port.ErrNotFetched) || got != "" {
		t.Errorf("Fetched(v1) after Discard = %q, %v; want port.ErrNotFetched", got, err)
	}
	if err := s.R.Discard(t.Context(), root); err != nil {
		t.Errorf("Discard of a root already gone = %v; want nil", err)
	}
	again, err := s.Fetch(s.From, "v1")
	if err != nil {
		t.Fatalf("Fetch(v1) after Discard: %v", err)
	}
	if got, err := s.Read(again, "rules.yaml"); err != nil || got != TheRelease()["rules.yaml"] {
		t.Errorf("rules.yaml fetched afresh = %q, %v; want the release's %q, not the planted byte", got, err, TheRelease()["rules.yaml"])
	}
}

// isName holds a commit's name to 40 or 64 lower-case hexadecimal digits.
func isName(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func remoteCommit(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Write("rules.yaml", "two\n")
	first, err := s.R.Commit(t.Context(), s.Root, []string{"rules.yaml"}, "two")
	if err != nil || !isName(first) {
		t.Fatalf("Commit(rules.yaml) = %q, %v; want a commit's full name", first, err)
	}
	if got, err := s.R.Commit(t.Context(), s.Root, []string{"rules.yaml"}, "two again"); err == nil || got != "" {
		t.Errorf("Commit of no change = %q, %v; want an error and no commit", got, err)
	}
	s.Write("rules.yaml", "three\n")
	second, err := s.R.Commit(t.Context(), s.Root, []string{"rules.yaml"}, "three")
	if err != nil || !isName(second) || second == first {
		t.Errorf("Commit(rules.yaml) again = %q, %v; want a commit's full name other than %s", second, err, first)
	}
}

func remoteCommitRefuses(t *testing.T, s RemoteSetup) {
	t.Helper()
	s.Write("rules.yaml", "two\n")
	cases := []struct {
		paths   []string
		message string
	}{{nil, "m"}, {[]string{}, "m"}, {[]string{"rules.yaml"}, ""}}
	for _, c := range cases {
		if got, err := s.R.Commit(t.Context(), s.Root, c.paths, c.message); err == nil || got != "" {
			t.Errorf("Commit(%q, %q) = %q, %v; want an error and no commit", c.paths, c.message, got, err)
		}
	}
	if _, err := s.R.Commit(t.Context(), s.Root, []string{"rules.yaml"}, "two"); err != nil {
		t.Errorf("Commit after the refusals: %v; want the change still there to commit", err)
	}
}

func remoteTagFolder(t *testing.T, s RemoteSetup) {
	t.Helper()
	folder := s.Folder(map[string]string{"rulebook.json": "{}\n", "rules/a.yaml": "a\n"})
	if made, err := s.R.TagFolder(t.Context(), s.Root, folder, "v2", ""); err == nil {
		t.Errorf("TagFolder with no message made %+v", made)
	}
	made, err := s.R.TagFolder(t.Context(), s.Root, folder, "v2", "release v2")
	if err != nil {
		t.Fatalf("TagFolder(v2): %v", err)
	}
	if made.Tag != "v2" || made.Object == "" || made.Commit == "" || made.Tree == "" ||
		made.Object == made.Commit || made.Commit == made.Tree {
		t.Errorf("TagFolder(v2) = %+v; want the tag v2 and three distinct objects", made)
	}
	again, err := s.R.TagFolder(t.Context(), s.Root, folder, "v2", "release v2 again")
	if !errors.Is(err, fs.ErrExist) {
		t.Errorf("TagFolder(v2) again = %+v, %v; want an error matching fs.ErrExist", again, err)
	}
}
