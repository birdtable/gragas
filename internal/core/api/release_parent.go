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
// not that, by its rulebook.json, its commit's message or its parents, matches
// fs.ErrNotExist. A parent this clone cannot read is a refusal, never a tag
// left out.
func parentHistory(ctx context.Context, p port.Ports, root model.Root, t model.Tag, hist string) ([]byte, error) {
	none := &fs.PathError{Op: "blob", Path: hist, Err: fs.ErrNotExist}
	bundle, err := p.History.Blob(ctx, root, t.Commit, release.RulebookTable)
	// A bundle past what one read hands back grew with its book, and a tag
	// does not change: the commit's message answers for it.
	pastCap := errors.Is(err, port.ErrPastCap)
	switch {
	case errors.Is(err, fs.ErrNotExist) || errors.Is(err, port.ErrLinked):
		return nil, none
	case err != nil && !pastCap:
		return nil, fmt.Errorf("read %s of the tag %s: %w", release.RulebookTable, t.Name, err)
	}
	if v, ok := release.TableVersion(bundle); !pastCap && (!ok || "v"+v != t.Name) {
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
	// A commit HEAD holds is not in the walk, so its parent cannot be told:
	// a release commit merged into the branch, or HEAD on the tag.
	if i < 0 || len(commits[i].Parents) != 1 {
		return nil, none
	}
	if pastCap {
		stated, err := releaseStated(ctx, p, root, commits[i].Parents[0], t)
		if err != nil {
			return nil, parentUnread(t, err)
		}
		if "v"+stated != t.Name {
			return nil, none
		}
	}
	b, err := p.History.Blob(ctx, root, commits[i].Parents[0], hist)
	if errors.Is(err, port.ErrNoRev) {
		return nil, parentUnread(t, err)
	}
	return b, err
}

// releaseStated is the version the message of the tag's commit states, as
// gragas release writes it with its fingerprint, "" for any other message.
// parent is the commit's one parent, so the read is of that commit alone.
func releaseStated(ctx context.Context, p port.Ports, root model.Root, parent string, t model.Tag) (string, error) {
	messages, err := p.History.Messages(ctx, root, parent, t.Commit)
	if err != nil {
		return "", err
	}
	for _, m := range messages {
		if m.Commit != t.Commit {
			continue
		}
		if stated, perr := release.ParseTagMessage(m.Text); perr == nil && stated.Fingerprint != "" {
			return stated.Version, nil
		}
	}
	return "", nil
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
