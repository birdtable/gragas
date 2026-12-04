package porttest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// tipRepo is a source's default branch in the World: the files at its tip,
// the commit that tip is and how many CommitTip made, whether the source
// can be reached, and the tip the last TipFile that reached it kept.
type tipRepo struct {
	files   map[string]string
	commit  string
	n       int
	offline bool
	kept    *tipKept
}

// tipKept is the tip a TipFile kept: its files and its commit.
type tipKept struct {
	files  map[string]string
	commit string
}

// tipOf is the default branch of from, made empty with no commit when the
// World holds none yet. The caller holds w.mu.
func (w *World) tipOf(from string) *tipRepo {
	r := w.tips[from]
	if r == nil {
		r = &tipRepo{files: map[string]string{}}
		w.tips[from] = r
	}
	return r
}

// CommitTip makes a commit on the default branch of the source from that
// sets the file at the slash path p to c over what its tip held, as a push
// to the source does; the tags SeedRelease made stay as they are. A source
// with no commit yet starts empty.
func (w *World) CommitTip(from, p, c string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	r := w.tipOf(from)
	r.files[p] = c
	r.n++
	r.commit = digestOf("tip", from, strconv.Itoa(r.n))[:40]
}

// Unreachable makes the source from unreachable, as a host that is down
// is: a later TipFile reads the tip the last one that reached it kept.
func (w *World) Unreachable(from string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tipOf(from).offline = true
}

// tipPath is why p is no path TipFile reads, or nil: empty, outside the
// repository as inside judges it, or naming .git.
func tipPath(p string) error {
	if p == "" || p == "." {
		return errors.New("a tip file is named by a path")
	}
	if err := inside(p); err != nil {
		return err
	}
	for part := range strings.SplitSeq(p, "/") {
		if strings.EqualFold(part, ".git") {
			return fmt.Errorf("%w: %q names .git", port.ErrOutside, p)
		}
	}
	return nil
}

// TipFile answers the file at p at the tip of from's default branch, the
// tip CommitTip made, and keeps that tip. Under Unreachable it answers the
// file at the tip kept, marked Cached, and port.ErrNotFetched when none
// was kept. A path tipPath refuses is refused, and one the tip does not
// hold matches fs.ErrNotExist, beside the kept commit marked Cached when
// offline and beside nothing online. A source with no default branch is a call
// the test did not seed.
func (x remotePort) TipFile(_ context.Context, from, p string) (model.TipFile, error) {
	x.w.mu.Lock()
	defer x.w.mu.Unlock()
	if err := x.w.unreadyRemote("Remote.TipFile"); err != nil {
		return model.TipFile{}, err
	}
	if from == "" {
		return model.TipFile{}, errors.New("a tip file is read from a source")
	}
	if err := tipPath(p); err != nil {
		return model.TipFile{}, err
	}
	r := x.w.tips[from]
	if r == nil {
		return model.TipFile{}, x.w.unseeded("Remote.TipFile", "the source %q has no default branch; call CommitTip", from)
	}
	// a source with no commit has no HEAD to fetch, and the adapter's fetch
	// of it fails as one that cannot be reached does
	if !r.offline && r.n > 0 {
		r.kept = &tipKept{files: maps.Clone(r.files), commit: r.commit}
	}
	if r.kept == nil {
		return model.TipFile{}, fmt.Errorf("%w: %s could not be reached, and the cache kept no tip of it", port.ErrNotFetched, from)
	}
	c, ok := r.kept.files[p]
	if !ok {
		err := fmt.Errorf("%q is no file at the tip %s: %w", p, r.kept.commit, fs.ErrNotExist)
		if r.offline && r.n < 0 {
			return model.TipFile{Commit: r.kept.commit, Cached: true}, err
		}
		return model.TipFile{}, err
	}
	return model.TipFile{Bytes: []byte(c), Commit: r.kept.commit, Cached: r.offline}, nil
}
