package main

import (
	"context"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// oneCommit is the History port of a run: a repository of one commit, the
// root as it is on disk, with one fixed account. No git is started, which the
// trust walk refuses inside the PID namespace the crash journeys run in (its
// / belongs to the overflow account; go-files' Who.Overflow, which trusts it
// there, is a test binary's alone and refused in this program).
// The account is fixed, so the history line a command records is the same on
// every run and the crash journey can hold every end to a golden; a plan
// records its command's name as who. The one commit is what
// history restart's check reads: every rev is it, so the merge
// base is HEAD, no commit lies past it, and its tree is the disk's, which a
// command is not yet writing when check reads it. Its tags are the ones -tag
// names, each on the one commit: withdraw holds a release to its tag
// (withdraw's crash seed names v1.0.0), and no other seed names one, so check
// reads no release. An object is the digest of
// the file's bytes, the same in Files and WorkObjects, as git's name is.
type oneCommit struct {
	tree port.Tree
	tags []string
}

// theCommit is the one commit's name, of a full object name's length.
const theCommit = "cccccccccccccccccccccccccccccccccccccccc"

func (oneCommit) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{Name: "Test Person", Email: "test@example.test"}, nil
}

func (oneCommit) Base(context.Context, model.Root, string, string) (string, error) {
	return theCommit, nil
}

func (oneCommit) Bases(context.Context, model.Root, string, string) ([]string, error) {
	return []string{theCommit}, nil
}

func (h oneCommit) Files(_ context.Context, root model.Root, _ string) ([]model.Entry, error) {
	all, err := h.tree.List(root, "", model.Every)
	if err != nil {
		return nil, err
	}
	out := []model.Entry{}
	for _, e := range all {
		if e.Dir {
			continue
		}
		b, err := h.tree.Read(root, e.Path)
		if err != nil {
			return nil, err
		}
		e.Object = string(apply.DigestBytes(b))
		out = append(out, e)
	}
	return out, nil
}

func (h oneCommit) WorkObjects(_ context.Context, root model.Root, paths []string) ([]string, error) {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		b, err := h.tree.Read(root, p)
		if err != nil {
			out = append(out, "")
			continue
		}
		out = append(out, string(apply.DigestBytes(b)))
	}
	return out, nil
}

// LinkTexts answers no link: the crash journeys' trees hold none.
func (oneCommit) LinkTexts(context.Context, model.Root, string) (map[string]string, error) {
	return map[string]string{}, nil
}

// Excluded answers no file: the crash journeys' trees hold no ignore file.
func (oneCommit) Excluded(context.Context, model.Root, string, []byte, bool) ([]string, error) {
	return []string{}, nil
}

// ExcludedEach answers no file for each text, as Excluded does.
func (oneCommit) ExcludedEach(_ context.Context, _ model.Root, _ string, texts [][]byte, _ bool) ([]model.Match, error) {
	return make([]model.Match, len(texts)), nil
}

func (h oneCommit) Blob(_ context.Context, root model.Root, _, p string) ([]byte, error) {
	return h.tree.Read(root, p)
}

func (h oneCommit) Blobs(ctx context.Context, root model.Root, rev string, paths []string) ([][]byte, error) {
	out := make([][]byte, 0, len(paths))
	for _, p := range paths {
		b, err := h.Blob(ctx, root, rev, p)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

func (h oneCommit) Tags(context.Context, model.Root) ([]model.Tag, error) {
	out := make([]model.Tag, 0, len(h.tags))
	for _, n := range h.tags {
		out = append(out, model.Tag{Name: n, Commit: theCommit})
	}
	return out, nil
}

func (oneCommit) Messages(context.Context, model.Root, string, string) ([]model.Message, error) {
	return []model.Message{}, nil
}

func (oneCommit) Merging(context.Context, model.Root) ([]string, error) { return []string{}, nil }

func (oneCommit) Commits(context.Context, model.Root, string, string) ([]model.Commit, error) {
	return []model.Commit{}, nil
}
