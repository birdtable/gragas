package main

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-files/filestest"

	"github.com/birdtable/gragas/internal/config"
	configtest "github.com/birdtable/gragas/internal/config/testing"
	coreapi "github.com/birdtable/gragas/internal/core/api"
	hostfs "github.com/birdtable/gragas/internal/host/fs"
	"github.com/birdtable/gragas/internal/host/git"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// world is the world main makes, over a Tree of its own.
// world is main's ports over a Tree the test closes: it holds each folder it
// opened until then, and Windows removes no folder that is held.
func world(t testing.TB, out port.Terminal, cfg config.Config) port.Ports {
	t.Helper()
	tree := newTree(t)
	tree.Mounts = cfg.Mounts
	return worldOver(tree, out, cfg)
}

// A releaseSource is a git repository whose tags are releases, with the git
// adapter and the Tree one run of gragas reads them through, as main wires the
// two.
type releaseSource struct {
	dir, cache string
	tree       *hostfs.Tree
	git        *git.Git
	ports      port.Ports
}

// newReleaseSource is an empty source and a run's adapters over a releases
// cache of its own.
func newReleaseSource(t *testing.T) releaseSource {
	t.Helper()
	cfg := lockConfig(t)
	cfg.CacheDir = filestest.Private(t)
	cfg.Settings.Programs.Git = configtest.Git(t)
	s := releaseSource{dir: filepath.Join(filestest.Private(t), "book"), cache: filepath.Join(cfg.CacheDir, config.ReleasesFolder), tree: newTree(t)}
	if err := os.Mkdir(s.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	s.run(t, "init", "-q")
	var err error
	if s.git, err = gitFor(cfg, s.tree, "run-1"); err != nil {
		t.Fatal(err)
	}
	s.ports = worldOver(s.tree, nil, cfg)
	s.ports.Medium, s.ports.Remote = s.git, s.git
	return s
}

// run is git in the source, with an identity and no config of this machine.
func (s releaseSource) run(t *testing.T, args ...string) {
	t.Helper()
	set := []string{"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "user.name=Ada Example", "-c", "user.email=ada@example.com"}
	configtest.MustGit(t, s.dir, []string{"GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}, append(set, args...)...)
}

// stated stands in a tag's message for the fingerprint of the tree tagged.
const stated = "<the tree's>"

// tag commits files as the whole tree and tags it v<version>, with message, or
// as a lightweight tag when there is none.
func (s releaseSource) tag(t *testing.T, version string, files map[string]string, message string) {
	t.Helper()
	s.run(t, "rm", "-r", "-q", "--ignore-unmatch", ".")
	for name, data := range files {
		p := filepath.Join(s.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		filestest.WriteFile(t, p, []byte(data))
	}
	s.run(t, "add", "-A", ".")
	s.run(t, "commit", "-q", "--no-verify", "--allow-empty", "-m", version)
	if message == "" {
		s.run(t, "tag", "v"+version)
		return
	}
	sum, err := s.git.Sum(t.Context(), model.Root(filepath.ToSlash(s.dir)))
	if err != nil {
		t.Fatal(err)
	}
	s.run(t, "tag", "-a", "-m", strings.ReplaceAll(message, stated, sum), "v"+version)
}

// read is one read of the release in this run, as init reads it for its form
// and again for its plan, and answers what it ends on.
func (s releaseSource) read(t *testing.T, version string) string {
	t.Helper()
	return s.readAs(t, version, true)
}

// readAs is read in a run that fetches, or in one that reads the cache alone.
func (s releaseSource) readAs(t *testing.T, version string, fetch bool) string {
	t.Helper()
	_, err := coreapi.ReadProjectChoices(t.Context(), s.ports, coreapi.ProjectInit{
		Rulebook: "example", Source: s.dir, Version: version,
		Releases: coreapi.Releases{Cache: s.cache, Contracts: s.ports.Schema, Fetch: fetch, Again: "gragas init"},
	}, nil)
	if err == nil {
		return ""
	}
	return err.Error()
}

// bundled is the files of a release this engine reads, and more over them.
func bundled(more map[string]string) map[string]string {
	out := map[string]string{"bundle.json": "{\"contract\":\"" + model.ContractVersion + "\",\"format\":3}\n", "rulebook.yaml": "rulebook: example\n"}
	maps.Copy(out, more)
	return out
}

// TestARefusedReleaseIsRefusedInTheSameWordsWhenReadAgain: a release refused
// for each cause is removed from the cache, and one run that reads it again
// refuses it for the same cause, in the same words. Planted failure: gitFor
// with no LetGo, after which the Tree answers for the folder removed, and the
// last three, refused by what the folder holds, end on one that is missing.
func TestARefusedReleaseIsRefusedInTheSameWordsWhenReadAgain(t *testing.T) {
	t.Parallel()
	s := newReleaseSource(t)
	none := map[string]string{"rulebook.yaml": "rulebook: example\n"}
	other := "t2:" + strings.Repeat("0", 64)
	old := bundled(map[string]string{"release/bundle.json": "{}\n"})
	malformed := bundled(map[string]string{"bundle.json": "not json\n"})
	for _, c := range []struct {
		version string
		files   map[string]string
		message string
		cause   string
		words   string
	}{
		{"1.0.1", bundled(nil), porttest.TagMessage("example", "1.0.1", other), "hash-mismatch", other},
		{"1.0.2", bundled(nil), "just a tag\n", "tag-message-bad", "just a tag"},
		{"1.0.3", bundled(nil), "", "tag-not-annotated", "lightweight"},
		{"1.0.4", bundled(nil), "release example 1.0.4\n", "hash-empty", "fingerprint"},
		{"1.0.5", old, porttest.TagMessage("example", "1.0.5", stated), "legacy-layout", "release entry"},
		{"1.0.6", none, porttest.TagMessage("example", "1.0.6", stated), "file-missing", "bundle.json"},
		{"1.0.7", malformed, porttest.TagMessage("example", "1.0.7", stated), "file-not-plain", "bundle.json"},
	} {
		s.tag(t, c.version, c.files, c.message)
		first := s.read(t, c.version)
		if !strings.Contains(first, "refused ("+c.cause+"): ") || !strings.Contains(first, c.words) {
			t.Errorf("%s: the first read = %s; want it refused as %s, saying %q", c.version, first, c.cause, c.words)
			continue
		}
		if again := s.read(t, c.version); again != first {
			t.Errorf("%s: read again = %s; want the first read's refusal, %s", c.version, again, first)
		}
	}
}

// TestAReleaseFetchedAgainIsReadFromItsNewFolder: a copy in the cache that a
// hand changed is removed and fetched afresh in the same run, and what the
// Tree then reads is the new folder's. The release's bundle holds no more than
// its two versions, so a read of it whole ends on the bundle's own fault, and
// the second does as the first. Planted failure: gitFor with no LetGo,
// after which the second ends on a folder that is missing.
func TestAReleaseFetchedAgainIsReadFromItsNewFolder(t *testing.T) {
	t.Parallel()
	s := newReleaseSource(t)
	files := bundled(nil)
	s.tag(t, "1.0.0", files, porttest.TagMessage("example", "1.0.0", stated))
	first := s.read(t, "1.0.0")
	if !strings.Contains(first, "the bundle of the project") {
		t.Fatalf("the first read = %s; want the release read as far as its bundle", first)
	}
	held, err := s.git.Held(t.Context(), s.dir, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	filestest.WriteFile(t, filepath.Join(filepath.FromSlash(string(held.Root)), "rulebook.yaml"), []byte("rulebook: changed\n"))
	if again := s.read(t, "1.0.0"); again != first {
		t.Fatalf("read again = %s; want what the first read ends on, %s", again, first)
	}
	root, err := s.tree.Open(string(held.Root))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := s.tree.Read(root, "rulebook.yaml"); err != nil || string(got) != files["rulebook.yaml"] {
		t.Errorf("the Tree reads %q, %v; want the new folder's %q", got, err, files["rulebook.yaml"])
	}
}

// TestAReleaseWhoseFolderIsEmptyIsNotFetchedAndNeverRefused: an empty folder
// left in the cache at a release's place is no copy of it. A run that fetches
// nothing says what it says of a release never fetched, one that fetches reads
// what the first read did, and with the source out of reach the release is not
// fetched. Planted failure: the empty folder held to the release's fingerprint,
// which refuses a good release.
func TestAReleaseWhoseFolderIsEmptyIsNotFetchedAndNeverRefused(t *testing.T) {
	t.Parallel()
	s := newReleaseSource(t)
	s.tag(t, "1.0.0", bundled(nil), porttest.TagMessage("example", "1.0.0", stated))
	never := s.readAs(t, "1.0.0", false)
	first := s.read(t, "1.0.0")
	held, err := s.git.Held(t.Context(), s.dir, "1.0.0")
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.FromSlash(string(held.Root))
	empty := func() {
		if err := s.git.Discard(t.Context(), held.Root); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(folder, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	empty()
	if got := s.readAs(t, "1.0.0", false); got != never || !strings.Contains(got, "is not in the releases cache") {
		t.Errorf("read over an empty folder with no fetch = %s; want what a release never fetched ends on, %s", got, never)
	}
	if again := s.read(t, "1.0.0"); again != first {
		t.Errorf("read over an empty folder = %s; want what the first read ends on, %s", again, first)
	}
	empty()
	if err := os.Rename(s.dir, s.dir+".gone"); err != nil {
		t.Fatal(err)
	}
	if gone := s.read(t, "1.0.0"); !strings.Contains(gone, "project not fetched") || strings.Contains(gone, "refused (") {
		t.Errorf("read over an empty folder with the source gone = %s; want it not fetched", gone)
	}
}
