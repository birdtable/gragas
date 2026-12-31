package coreapi

import (
	"context"
	"errors"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// headUnread is a History whose listing of HEAD fails.
type headUnread struct{ port.History }

func (h headUnread) Files(ctx context.Context, root model.Root, rev string) ([]model.Entry, error) {
	if rev != "" {
		return nil, errors.New("no listing")
	}
	return h.History.Files(ctx, root, rev)
}

// TestCommentFilesSayApartThatNothingWasEverTracked: noneTracked is said only
// where the index lists no entry and no commit holds a file.
//
// Risk: an upgrade goes on past comments that stand at a merge base, and one
// comes to name another rule unseen; or no new project can upgrade.
func TestCommentFilesSayApartThatNothingWasEverTracked(t *testing.T) {
	t.Parallel()
	file := map[string]string{"a.go": "package a //nolint\n"}
	for name, c := range map[string]struct {
		repo   porttest.Repo
		unread bool
		never  bool
	}{
		"no entry and no commit":          {repo: porttest.Repo{Index: map[string]string{}}, never: true},
		"no entry and an empty HEAD":      {repo: porttest.Repo{Index: map[string]string{}, Heads: map[string]porttest.Rev{"HEAD": {}}}, never: true},
		"no entry and a HEAD with a file": {repo: porttest.Repo{Index: map[string]string{}, Heads: map[string]porttest.Rev{"HEAD": {Files: file}}}},
		"a link alone":                    {repo: porttest.Repo{Index: map[string]string{}, IndexLinks: map[string]string{"l": "a.go"}}},
		"a submodule alone": {repo: porttest.Repo{Index: map[string]string{},
			IndexSubmodules: map[string]string{"sub": "0123456789012345678901234567890123456789"}}},
		"a HEAD listing that fails": {repo: porttest.Repo{Index: map[string]string{}}, unread: true},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("p", file)
		w.SeedRepo(root, c.repo)
		history := w.Ports().History
		if c.unread {
			history = headUnread{history}
		}
		_, _, why := commentFiles(t.Context(), commentsRead{tree: w.Ports().Tree, root: root,
			open: func() (port.History, error) { return history, nil }})
		if why == "" || (why == noneTracked) != c.never {
			t.Errorf("%s: %q, want never tracked %v", name, why, c.never)
		}
	}
}
