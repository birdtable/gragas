package journeys

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
)

// builtRelease is one release of the base fixture as gragas release wrote it
// and gragas release tag tagged it.
type builtRelease struct {
	name, version, fingerprint, folder string
	files                              map[string]string
}

// builtSource is a rulebook's work tree and the bare repository its tags are
// published to, as a pin's source spells it.
type builtSource struct {
	book, bare string
	env        map[string]string
}

// newBuiltSource is the base fixture in a repository of its own, and a bare
// clone of it that holds no tag yet. With placing, the book also locks the
// stand-in as golangci-lint's plugin, whose preset is placed in a project.
func newBuiltSource(t *testing.T, env map[string]string, placing bool) builtSource {
	t.Helper()
	dir := t.TempDir()
	s := builtSource{book: filepath.Join(dir, "book"), bare: filepath.ToSlash(filepath.Join(dir, "book.git")), env: env}
	put(t, s.book, releasable(t))
	gitIn(t, s.book, env, "init", "-q", "-b", "main")
	gittest.SetConfig(t, s.book, "gc.auto", "0")
	gittest.SetConfig(t, s.book, "maintenance.auto", "false")
	if placing {
		servePresetsWired(t, s.book, func(args ...string) result { return run(t, s.book, env, args...) }, placedWiring)
	}
	commitAll(t, s.book, env)
	gitIn(t, s.book, env, "clone", "-q", "--bare", s.book, s.bare)
	gittest.SetConfig(t, s.bare, "gc.auto", "0")
	gittest.SetConfig(t, s.bare, "maintenance.auto", "false")
	return s
}

// release builds the book as it stands with gragas release, from the release
// before it when there is one, tags the folder with gragas release tag, and
// publishes the tag to the bare repository.
func (s builtSource) release(t *testing.T, previous string) builtRelease {
	t.Helper()
	out := t.TempDir()
	args := []string{"release", "--releases", out, "--package", filepath.Join(s.book, "rulebook.yaml")}
	if previous != "" {
		args = append(args, "--previous", previous)
	}
	ends(t, "release --apply", run(t, s.book, s.env, append(args, "--apply")...), 0, "done")
	written, err := os.ReadDir(out)
	if err != nil || len(written) != 1 {
		t.Fatalf("%s holds %d entries (%v); want the one release folder", out, len(written), err)
	}
	folder := filepath.Join(out, written[0].Name())
	files := folderFiles(t, folder)
	var bundle struct {
		Identity struct{ Name, Version string }
	}
	if err := json.Unmarshal([]byte(files["bundle.json"]), &bundle); err != nil || bundle.Identity.Name == "" {
		t.Fatalf("the release's bundle.json names no release: %v", err)
	}
	ends(t, "release tag --apply", run(t, s.book, s.env, "release", "tag", folder, "--apply"), 0, "done")
	ref := "refs/tags/v" + bundle.Identity.Version
	gitIn(t, s.bare, s.env, "fetch", "-q", s.book, ref+":"+ref)
	return builtRelease{name: bundle.Identity.Name, version: bundle.Identity.Version, fingerprint: fingerprintOf(t, files), folder: folder, files: files}
}

// projectLock is what these journeys read of a project's lock.
type projectLock struct {
	Version, Fingerprint string
	Files, Tools         []struct{ Path, Digest string }
}

func projectLockOf(t *testing.T, dir string) projectLock {
	t.Helper()
	var l projectLock
	if err := json.Unmarshal([]byte(read(t, dir, filepath.Join(".gragas", "lock.json"))), &l); err != nil {
		t.Fatalf("read the lock: %v", err)
	}
	return l
}

// placedPreset is where a project keeps the golangci-lint preset gragas
// placed, and releasedPreset where a release ships it.
const (
	placedPreset   = ".gragas/presets/golangci-lint/" + presetFile
	releasedPreset = "presets/golangci-lint/" + presetFile
)
