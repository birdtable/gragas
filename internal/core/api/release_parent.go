package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// parentHistory is the history at hist of a release tag whose own tree holds
// none because it is the release folder alone, as gragas release tags it: read
// at the one parent of the tag's commit, and never further back. A tag that is
// not that, by its bundle's version or by its parents, matches fs.ErrNotExist.
// A parent this clone cannot read is a refusal, never a tag left out.
func parentHistory(ctx context.Context, p port.Ports, root model.Root, t model.Tag, hist string) ([]byte, error) {
	none := &fs.PathError{Op: "blob", Path: hist, Err: fs.ErrNotExist}
	bundle, err := p.History.Blob(ctx, root, t.Commit, BundlePath)
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrLinked) {
		return nil, none
	}
	if err != nil {
		return nil, fmt.Errorf("read %s of the tag %s: %w", BundlePath, t.Name, err)
	}
	if v, ok := release.BundleVersion(bundle); !ok || "v"+v != t.Name {
		return nil, none
	}
	head, err := p.History.Base(ctx, root, "HEAD", "HEAD")
	if err != nil {
		return nil, parentUnread(t, err)
	}
	// What the tag reaches and HEAD does not: the release commit, which is
	// on no branch, is among it with its parents.
	commits, err := p.History.Commits(ctx, root, head, t.Commit)
	if err != nil {
		return nil, parentUnread(t, err)
	}
	i := slices.IndexFunc(commits, func(c model.Commit) bool { return c.ID == t.Commit })
	if i < 0 {
		return nil, parentUnread(t, errors.New("its commit is in HEAD's own history, where a release's commit never is"))
	}
	if len(commits[i].Parents) != 1 {
		return nil, none
	}
	b, err := p.History.Blob(ctx, root, commits[i].Parents[0], hist)
	if errors.Is(err, port.ErrNoRev) {
		return nil, parentUnread(t, err)
	}
	return b, err
}

// parentRead is a release tag whose commit's parent could not be read.
type parentRead struct {
	msg, hint string
	err       error
}

// parentUnread names the tag over err, with git's own fix where err carries
// one.
func parentUnread(t model.Tag, err error) error {
	why, hint := err.Error(), "git fetch --unshallow --tags, then run again"
	if r, ok := AsRefusal(err); ok {
		why, hint = r.Observed(), r.Hint()
	}
	return &parentRead{msg: "the parent of the release tag " + t.Name + ", where its history is, cannot be read: " + why, hint: hint, err: err}
}

func (e *parentRead) Error() string { return e.msg }
func (e *parentRead) Unwrap() error { return e.err }

// Word is the word the run ends on: the clone is not ready for the count.
func (e *parentRead) Word() model.Word { return model.NotReady }

// Observed is what was seen.
func (e *parentRead) Observed() string { return e.msg }

// Hint is the fix.
func (e *parentRead) Hint() string { return e.hint }
