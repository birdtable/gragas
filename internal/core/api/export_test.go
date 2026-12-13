package coreapi

import (
	"context"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	mc "github.com/birdtable/gragas/internal/model/contract"
	"github.com/birdtable/gragas/internal/port"
)

// MaxRead is the most a repository run reads of one tracked file, for the
// tests of the capped read.
const MaxRead = maxRead

// RuleMapCompare is ruleMapCompare for the golden of the fixture's map; no
// operation publishes a map yet, and none carries a domain's type.
func RuleMapCompare(rank func(tool string) link.Rank) release.Compare {
	return ruleMapCompare(rank)
}

// Shown is the guard's show function, for the table test of it.
func Shown(v any) string { return shown(v) }

// LoadBookComposed is the book load over the parent and the imports handed
// in, for a test of the contract checks apart from the fetch.
func LoadBookComposed(ctx context.Context, p port.Ports, root model.Root, c format.Composed) (BookReport, error) {
	return loadBookComposed(ctx, p, root, "", nil, func(model.Book) (format.Composed, error) { return c, nil })
}

// LiveRowsAt is the per-file lookup of the exemptions file's live rows, which
// gragas check's os-files reader waives by.
func LiveRowsAt(src fs.ReadFileFS, today string) func(rule, file string) (string, bool) {
	return liveRowsAt(src, today)
}

// PartsIn is the part names of a parts file's text, for the test of its separators.
func PartsIn(raw string) []string { return partsIn(raw) }

// ReadFSOf is src as the repository checks of the project check are handed
// it (check_project_repo.go): the view wrapped in readFS.
func ReadFSOf(src fs.FS) fs.ReadFileFS { return readFS{src} }

// PluginAuditEntries is the check's audit.Entries over a, for the tests of the
// plugin read.
func PluginAuditEntries(a AuditPlugins, tested *model.Tested) audit.Entries { return a.entries(tested) }

// ReadRevTree reads each of paths, in order, through the Tree of root at rev
// that the guard judges a commit by, for the test of how it reads the history.
func ReadRevTree(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev string, paths []string) ([][]byte, error) {
	t, err := newRevTree(ctx, tree, h, root, rev, false)
	if err != nil {
		return nil, err
	}
	out := make([][]byte, 0, len(paths))
	for _, p := range paths {
		b, err := t.Read(root, p)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// EmptiedTreeListing lists the tree of rev first, as the merge guard's
// format.Find does, then lists the tree emptied from it: what the emptied tree
// lists and what it says of the folder named by stat.
func EmptiedTreeListing(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev, stat string) ([]model.Entry, error, error) {
	t, err := newRevTree(ctx, tree, h, root, rev, false)
	if err != nil {
		return nil, err, nil
	}
	if _, err := t.List(root, "", model.Every); err != nil {
		return nil, err, nil
	}
	e := t.empty()
	got, err := e.List(root, "", model.Every)
	_, serr := e.Stat(root, stat)
	return got, err, serr
}

// RowsAt is the rows an explain of a path asks, from the working folder here
// below root, over rows, for the tests of the path's reading.
func RowsAt(p port.Ports, root model.Root, here string, rows []project.IndexRow, asked string) ([]project.IndexRow, bool, error) {
	r := &projectRead{p: p, l: project.Loaded{Root: root}, here: here, idx: project.Index{Rows: rows}}
	return r.rowsAt(asked)
}

// PluginsInstalled is the key part a config set takes from the plugins
// installed under a's root.
func PluginsInstalled(ctx context.Context, a AuditPlugins) (string, error) { return a.installed(ctx) }

// RevTreeOver is the Tree of root at rev that a replay is handed, over tree,
// for the tests of what it answers itself and what it passes to tree.
func RevTreeOver(ctx context.Context, tree port.Tree, h port.History, root model.Root, rev string) (port.Tree, error) {
	return newRevTree(ctx, tree, h, root, rev, false)
}

// ErrNotAtRev is what a rev tree's root refuses a call it has no answer to
// with: a host path's place in it, a root below it, its walk as an fs.FS.
var ErrNotAtRev = errNotAtRev

// HeldToLock is the check AtLock makes of a cached release against lock's
// bundle_digest, for the tests of what it refuses.
func HeldToLock(tree port.Tree, lock *model.ProjectLock, book model.Root) error {
	return heldToLock(tree, lock)(book)
}

// BundleBook is the book a release's bundle says, for the tests of what it
// carries.
func BundleBook(doc mc.BundleDocument) model.Book { return bundleBook(doc) }

// WithParentSource is the parent's source given to a bundle's book from the
// held copy's own extends, for the tests of what it refuses.
func WithParentSource(book *model.Book, held *model.Extends) error {
	return withParentSource(book, held)
}

// BookAtLock is the book explain and tools read for l, for the tests of where
// a release pin's book comes from.
func BookAtLock(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk) (model.Book, error) {
	return bookAtLock(ctx, p, l, ask)
}

// PreviousFor is the previous release's bundle, for the tests of what it reads
// and refuses.
func PreviousFor(ctx context.Context, p port.Ports, rs Releases, root model.Root, first bool) (*model.Bundle, error) {
	return previousFor(ctx, p, rs, root, first)
}

// TowardBooks are the rulebooks the book's rule maps are made toward, for the
// tests of what it reads and refuses.
func TowardBooks(ctx context.Context, p port.Ports, rs Releases, b model.Book) ([]release.Toward, error) {
	return towardBooks(ctx, p, rs, b, nil)
}

// LastReleaseTag is the tag the previous bundle is read at.
func LastReleaseTag(tags []model.Tag) (model.Tag, bool) { return lastReleaseTag(tags) }

// ProjectPresetOf is the join and the comparison of ReadProjectPreset over a
// given preset, for the tests of what it answers without a release.
func ProjectPresetOf(p port.Ports, l project.Loaded, base []byte, at, tool string) (ProjectPreset, error) {
	return projectPresetOf(p, l, renderedLint{Data: base, Path: at, Tool: tool}, ProjectNames{})
}

// ProjectPresetWith is ProjectPresetOf with the names of the engine's own
// project files, for the tests of the names a preset refuses.
func ProjectPresetWith(p port.Ports, l project.Loaded, base []byte, at, tool string, files ProjectNames) (ProjectPreset, error) {
	return projectPresetOf(p, l, renderedLint{Data: base, Path: at, Tool: tool}, files)
}

// SoleLintOf is the choice lintRender makes among the presets a release makes,
// given the path each one gives, for the tests of what it refuses.
func SoleLintOf(release string, paths ...string) (string, error) {
	var out []renderedLint
	for _, at := range paths {
		out = append(out, renderedLint{Path: at})
	}
	got, err := soleLint(release, out)
	return got.Path, err
}

// SuppressionLines is the suppression section of waive's plan, for the test
// of each tool's comment.
func SuppressionLines(ctx context.Context, plugins port.Plugins, root model.Root, g project.Waived) ([]string, error) {
	return suppressionLines(ctx, plugins, root, g)
}

// PlaceFiles is the files a wiring places as a project init writes them,
// read from got, for the tests of the check at the write.
func PlaceFiles(t port.Tree, got release.Fetched, placed []model.WiringPlaced) ([]model.Target, []model.Digested, error) {
	targets, copied, _, err := placeFiles(t, got, placed)
	return targets, copied, err
}
