package root

import (
	"context"
	"fmt"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// NoRemote is the Remote port of a run whose settings name no git, and of a
// build with none: every method answers port.ErrUnavailable, so the port is
// never nil and no code tests it for nil (arch.ports.5, arch.ports.17).
type NoRemote struct{}

var _ port.Remote = NoRemote{}

func noGit(what string) error {
	return fmt.Errorf("%s: %w: %w", what, ErrNoGit, port.ErrUnavailable)
}

// Fetch answers port.ErrUnavailable.
func (NoRemote) Fetch(context.Context, string, string) (model.Root, error) {
	return "", noGit("fetch a release")
}

// Fetched answers port.ErrUnavailable.
func (NoRemote) Fetched(context.Context, string, string) (model.Root, error) {
	return "", noGit("read the releases cache")
}

// TipFile answers port.ErrUnavailable.
func (NoRemote) TipFile(context.Context, string, string) (model.TipFile, error) {
	return model.TipFile{}, noGit("read a source's tip")
}

// Sum answers port.ErrUnavailable.
func (NoRemote) Sum(context.Context, model.Root) (string, error) {
	return "", noGit("sum a release")
}

// Discard answers port.ErrUnavailable.
func (NoRemote) Discard(context.Context, model.Root) error {
	return noGit("remove a release")
}

// Commit answers port.ErrUnavailable.
func (NoRemote) Commit(context.Context, model.Root, []string, string) (string, error) {
	return "", noGit("commit")
}

// Tag answers port.ErrUnavailable.
func (NoRemote) Tag(context.Context, model.Root, string, string, string) error {
	return noGit("tag")
}

// NoGitRemote is the Remote maker of a build with no git: every run's
// settings name none.
func NoGitRemote(string) (port.Remote, error) { return nil, ErrNoGit }

// noHistory is the History port of a run whose history could not be opened
// (no git, or a repository that would not open): every method answers that
// error, so the port is never nil and no code tests it for nil.
type noHistory struct{ err error }

var _ port.History = noHistory{}

func (h noHistory) Base(context.Context, model.Root, string, string) (string, error) {
	return "", h.err
}
func (h noHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return nil, h.err
}
func (h noHistory) WorkObjects(context.Context, model.Root, []string) ([]string, error) {
	return nil, h.err
}
func (h noHistory) Blob(context.Context, model.Root, string, string) ([]byte, error) {
	return nil, h.err
}
func (h noHistory) Blobs(context.Context, model.Root, string, []string) ([][]byte, error) {
	return nil, h.err
}
func (h noHistory) Tags(context.Context, model.Root) ([]model.Tag, error) { return nil, h.err }
func (h noHistory) Messages(context.Context, model.Root, string, string) ([]model.Message, error) {
	return nil, h.err
}
func (h noHistory) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{}, h.err
}
func (h noHistory) Merging(context.Context, model.Root) ([]string, error) { return nil, h.err }
func (h noHistory) Commits(context.Context, model.Root, string, string) ([]model.Commit, error) {
	return nil, h.err
}
