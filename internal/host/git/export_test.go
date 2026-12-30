package git

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-gitrun/gitenv"
	"github.com/birdtable/go-gitrun/gitrun"

	"github.com/birdtable/gragas/internal/model"
)

// Shown is runs as a failure prints them: each verb, argv, folder and code,
// and the variables of its environment by name alone, so no failure prints
// a value the environment holds.
func Shown(runs []Ran) string {
	out := make([]string, len(runs))
	for i, r := range runs {
		out[i] = fmt.Sprintf("{Verb:%s Argv:%q EnvNames:%q Dir:%q Code:%d}", r.Verb, r.Argv, envNames(r.Env), r.Dir, r.Code)
	}
	return "[" + strings.Join(out, " ") + "]"
}

// OpenCache opens the releases cache dir as Fetch does, and closes it.
func OpenCache(g *Git, dir string) error {
	cache, err := g.openCache(dir)
	if err != nil {
		return err
	}
	return cache.Close()
}

// FolderVersions is folderVersions, for an entry whose name not every system
// lets a folder have.
func FolderVersions(entries []fs.DirEntry) (versions, notes []string) {
	return folderVersions(nil, entries)
}

// CommitOn is Commit of paths in root as though HEAD were head when it was
// read, so a test can move HEAD between the read and the update.
func CommitOn(ctx context.Context, g *Git, root model.Root, head string, paths []string, message string) (_ string, err error) {
	dir := string(root)
	h, err := parseOID(nil, head)
	if err != nil {
		return "", err
	}
	if err := g.ready(ctx, dir); err != nil {
		return "", err
	}
	r, err := parseRev(head)
	if err != nil {
		return "", err
	}
	before, err := g.tree(ctx, dir, r)
	if err != nil {
		return "", err
	}
	before = regular(before)
	w, err := newWork(nil, "")
	if err != nil {
		return "", err
	}
	defer g.done(w, &err)
	changes, err := g.changes(ctx, dir, w, paths, before, len(head))
	if err != nil {
		return "", err
	}
	return g.commitOn(ctx, dir, w, h, changes, message)
}

// ErrNoChange is a commit whose named paths hold what HEAD holds.
var ErrNoChange = errNoChange

// ErrPastCap is a file or a print past its cap.
var ErrPastCap = gitrun.ErrPastCap

// MaxListing is the cap of a listing and of a file read whole.
const MaxListing = maxListing

// Opening sets what runs in a commit after the last check of a named path
// and before its open, with the name of the path in the root.
func Opening(g *Git, f func(name string)) { g.opening = f }

// WithCA is g handing an https fetch the CA file at path, so a test can
// fetch from its own loopback server (testCA): the one place the field is
// written.
func WithCA(g *Git, path string) *Git {
	g.ca = path
	return g
}

// ErrDeadline is a run that did not end before the deadline.
var ErrDeadline = gitrun.ErrDeadline

// WithWait is g with its deadline at wait, so a test can end a run at it
// without waiting the ten seconds every run is given: gitrun's
// WithDeadline, which takes no more than ten seconds, and a fetch and a
// listing of a host's refs twelve times it.
func WithWait(g *Git, wait time.Duration) *Git {
	g.wait, g.release, g.lockWait = wait, longRuns*wait, longRuns*wait
	if err := g.build(); err != nil {
		panic(err)
	}
	return g
}

// WithBound makes the most a fetch of g writes n bytes.
func WithBound(g *Git, n int64) *Git {
	g.bound = n
	return g
}

// PackBytes is packBytes.
func PackBytes(dir string) (int64, error) { return packBytes(dir) }

// WithLook makes a fetch of g look at what it has written every d.
func WithLook(g *Git, d time.Duration) *Git {
	g.look = d
	return g
}

// WithMeasure makes m say how much a fetch of g has written.
func WithMeasure(g *Git, m func(dir string) (int64, error)) *Git {
	g.measure = m
	return g
}

// WithLockWait makes a fetch of g wait d for another run's lock, and changes
// no other limit.
func WithLockWait(g *Git, d time.Duration) *Git {
	g.lockWait = d
	return g
}

// ReleaseTime is how long the fetch of a release of g may take.
func ReleaseTime(g *Git) time.Duration { return g.release }

// AfterEachRun is g with after called once each run of git has ended, with the
// run's verb, on the goroutine that ran it, so a test can end its process
// between two runs of one call.
func AfterEachRun(t *testing.T, g *Git, after func(verb string)) *Git {
	t.Helper()
	r, err := gitrun.New(filepath.FromSlash(g.cfg.Git),
		gitrun.WithCheck(func(ctx context.Context, _ string) (string, error) { return g.program(ctx) }),
		gitrun.WithDeadline(g.wait),
		gitrun.WithHome(g.cfg.Home),
		gitrun.WithOnRun(func(r gitrun.Ran) {
			g.record(r)
			after(r.Verb)
		}))
	if err != nil {
		t.Fatal(err)
	}
	g.gitrun = r
	return g
}

// UnmatchedValue is what a match answers for gitrun's ErrValue, asked with
// fold or by exact case.
func UnmatchedValue(g *Git, fold bool) error { return g.unmatched(gitrun.ErrValue, fold) }

// Walked is what the trust walk saw of path, which a test loosened, as the
// adapter walks it as, git or a fetch's source or the source's git dir:
// the words a refusal must hand on as they are, since go-files's detail is
// this system's own, mode bits on Unix and an access list on Windows.
// A walk that passes path fails the test.
func Walked(t testing.TB, path string, as Walk) string {
	t.Helper()
	return walked(t, map[Walk]subject{WalkGit: gitProgram(), WalkSource: fetchSource(), WalkGitDir: fetchGitDir()}[as], path).Observed
}

// Walk is the subject Walked names a path as.
type Walk int

// The subjects of Walked.
const (
	WalkGit Walk = iota
	WalkSource
	WalkGitDir
)

// WantGlobal is the GIT_CONFIG_GLOBAL entry gitenv's NoGlobalConfig gives,
// taken from its result and not spelled here, so a test says what the
// platform call says.
func WantGlobal(t *testing.T) string {
	t.Helper()
	kv := gitenv.NoGlobalConfig()
	if len(kv) != 1 || !strings.HasPrefix(kv[0], "GIT_CONFIG_GLOBAL=") {
		t.Fatalf("NoGlobalConfig gives %q, want GIT_CONFIG_GLOBAL alone", kv)
	}
	return kv[0]
}

// envNames is the variables env sets, in its order, and no value.
func envNames(env []string) []string {
	out := make([]string, len(env))
	for i, kv := range env {
		start := 0
		if strings.HasPrefix(kv, "=") {
			start = 1
		}
		out[i] = kv
		if j := strings.IndexByte(kv[start:], '='); j >= 0 {
			out[i] = kv[:start+j]
		}
	}
	return out
}

// Fetch, Fetched and TagInfo are the adapter's own reads of a tag, which the
// Remote port no longer has: the medium's Release and Held are made of them,
// and these tests, outside the package, still drive them directly.
func (g *Git) Fetch(ctx context.Context, from, tag string) (model.Root, error) {
	return g.fetch(ctx, from, tag)
}

// Fetched is the cache-only read of a fetched tag.
func (g *Git) Fetched(ctx context.Context, from, tag string) (model.Root, error) {
	return g.fetched(ctx, from, tag)
}

// TagInfo is what a fetched tag says.
func (g *Git) TagInfo(ctx context.Context, from, tag string) (model.TagInfo, error) {
	return g.tagInfo(ctx, from, tag)
}

// MaxWithdrawn is the cap a folder's withdrawn list is read to.
const MaxWithdrawn = maxWithdrawn
