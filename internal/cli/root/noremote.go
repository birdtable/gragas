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
type NoRemote struct{ SettingsFile string }

var _ port.Remote = NoRemote{}

func noGit(what, settingsFile string) error {
	return fmt.Errorf("%s: %w: %w", what, model.NoGit{SettingsFile: settingsFile}, port.ErrUnavailable)
}

// TipFile answers port.ErrUnavailable.
func (n NoRemote) TipFile(context.Context, string, string) (model.TipFile, error) {
	return model.TipFile{}, noGit("read a source's tip", n.SettingsFile)
}

// Sum answers port.ErrUnavailable.
func (n NoRemote) Sum(context.Context, model.Root) (string, error) {
	return "", noGit("sum a release", n.SettingsFile)
}

// SumFiles answers port.ErrUnavailable.
func (n NoRemote) SumFiles(context.Context, model.Root) (model.TreeSum, error) {
	return model.TreeSum{}, noGit("sum a release", n.SettingsFile)
}

// Discard answers port.ErrUnavailable.
func (n NoRemote) Discard(context.Context, model.Root) error {
	return noGit("remove a release", n.SettingsFile)
}

// TagFolder answers port.ErrUnavailable.
func (n NoRemote) TagFolder(context.Context, model.Root, string, string, string) (model.FolderTag, error) {
	return model.FolderTag{}, noGit("tag a release", n.SettingsFile)
}

// NoGitRemote is the Remote maker of a build with no git: every run's
// settings name none.
func NoGitRemote(string) (port.Remote, error) { return nil, ErrNoGit }

// NoHistory is the History port of a run whose history could not be opened
// (no git, or a repository that would not open), and of a world made before
// any run has opened one: every method answers Err, or ErrNoGit with
// port.ErrUnavailable when it is nil, so the port is never nil and no code
// tests it for nil (arch.ports.5, arch.ports.17). A command that weighs the
// tracked files opens its own for the run.
type NoHistory struct {
	Err          error
	SettingsFile string
}

var _ port.History = NoHistory{}

func (h NoHistory) fail() error {
	if h.Err != nil {
		return h.Err
	}
	return noGit("read the history", h.SettingsFile)
}

// Base answers the error of the history.
func (h NoHistory) Base(context.Context, model.Root, string, string) (string, error) {
	return "", h.fail()
}

// Files answers the error of the history.
func (h NoHistory) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return nil, h.fail()
}

// WorkObjects answers the error of the history.
func (h NoHistory) WorkObjects(context.Context, model.Root, []string) ([]string, error) {
	return nil, h.fail()
}

// Blob answers the error of the history.
func (h NoHistory) Blob(context.Context, model.Root, string, string) ([]byte, error) {
	return nil, h.fail()
}

// Blobs answers the error of the history.
func (h NoHistory) Blobs(context.Context, model.Root, string, []string) ([][]byte, error) {
	return nil, h.fail()
}

// LinkTexts answers the error of the history.
func (h NoHistory) LinkTexts(context.Context, model.Root, string) (map[string]string, error) {
	return nil, h.fail()
}

// Excluded answers the error of the history.
func (h NoHistory) Excluded(context.Context, model.Root, string, []byte, bool) ([]string, error) {
	return nil, h.fail()
}

// ExcludedEach answers the error of the history.
func (h NoHistory) ExcludedEach(context.Context, model.Root, string, [][]byte, bool) ([]model.Match, error) {
	return nil, h.fail()
}

// HooksHere answers the error of the history.
func (h NoHistory) HooksHere(context.Context, model.Root, []string) (model.HooksHere, error) {
	return model.HooksHere{}, h.fail()
}

// HeadTree answers the error of the history.
func (h NoHistory) HeadTree(context.Context, model.Root) (model.HeadTree, error) {
	return model.HeadTree{}, h.fail()
}

// Tags answers the error of the history.
func (h NoHistory) Tags(context.Context, model.Root) ([]model.Tag, error) { return nil, h.fail() }

// Messages answers the error of the history.
func (h NoHistory) Messages(context.Context, model.Root, string, string) ([]model.Message, error) {
	return nil, h.fail()
}

// Who answers the error of the history.
func (h NoHistory) Who(context.Context, model.Root) (model.Identity, error) {
	return model.Identity{}, h.fail()
}

// Merging answers the error of the history.
func (h NoHistory) Merging(context.Context, model.Root) ([]string, error) { return nil, h.fail() }

// Commits answers the error of the history.
func (h NoHistory) Commits(context.Context, model.Root, string, string) ([]model.Commit, error) {
	return nil, h.fail()
}

// NoMedium is the Medium port of a run whose settings name no git, and of a
// build with none: every method answers port.ErrUnavailable.
type NoMedium struct{ SettingsFile string }

var _ port.Medium = NoMedium{}

// Versions answers port.ErrUnavailable.
func (n NoMedium) Versions(context.Context, string) ([]string, []string, error) {
	return nil, nil, noGit("list the versions of a source", n.SettingsFile)
}

// Release answers port.ErrUnavailable.
func (n NoMedium) Release(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, noGit("fetch a release", n.SettingsFile)
}

// Held answers port.ErrUnavailable.
func (n NoMedium) Held(context.Context, string, string) (model.Placed, error) {
	return model.Placed{}, noGit("read a fetched release", n.SettingsFile)
}

// Filled answers port.ErrUnavailable.
func (n NoMedium) Filled(context.Context, string) (model.Root, error) {
	return "", noGit("read a release filled from an installed package", n.SettingsFile)
}

// Fill answers port.ErrUnavailable, and asks for no file.
func (n NoMedium) Fill(context.Context, string, func(put func(path string, data []byte) error) error) (model.Root, error) {
	return "", noGit("fill a release from an installed package", n.SettingsFile)
}

// Tag answers port.ErrUnavailable.
func (n NoMedium) Tag(context.Context, string, string) (model.TagInfo, error) {
	return model.TagInfo{}, noGit("read a release's tag", n.SettingsFile)
}

// Withdrawn answers port.ErrUnavailable.
func (n NoMedium) Withdrawn(context.Context, string) (model.TipFile, error) {
	return model.TipFile{}, noGit("read the withdrawn list", n.SettingsFile)
}

// NoGitMedium is the Medium maker of a build with no git: every run's
// answer is ErrNoGit.
func NoGitMedium(string) (port.Medium, error) { return nil, ErrNoGit }

// NoDependencies is the Dependencies port of a build with no reader of a
// project's manifests: every method answers port.ErrUnavailable.
type NoDependencies struct{}

var _ port.Dependencies = NoDependencies{}

// Module answers port.ErrUnavailable.
func (NoDependencies) Module(model.Root, string) (string, error) {
	return "", fmt.Errorf("read the module of a project: %w", port.ErrUnavailable)
}

// Read answers port.ErrUnavailable.
func (NoDependencies) Read(model.Root, string) ([]model.Dependency, error) {
	return nil, fmt.Errorf("read the dependencies of a project: %w", port.ErrUnavailable)
}

// Requires answers port.ErrUnavailable.
func (NoDependencies) Requires(string, []byte) (model.DependencyManifest, bool, error) {
	return model.DependencyManifest{}, false, fmt.Errorf("read what a manifest requires: %w", port.ErrUnavailable)
}
