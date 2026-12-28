package coreapi

import (
	"context"
	"errors"
	"fmt"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrReleaseNamed is a release named for an approval by words that name none,
// or one that is refused: no plugin of it is shown for a yes.
var ErrReleaseNamed = errors.New("no plugin of the release named can be approved")

// shippedBundles are the plugins of one release, each as it was read when
// the release was held to its fingerprint, so what is judged, shown, counted
// and approved is one read. The root asked about decides nothing.
type shippedBundles []releasedPlugin

var _ port.Bundles = shippedBundles{}

// List is the plugins the release ships, by name.
func (b shippedBundles) List(ctx context.Context, _ string) ([]model.PluginRef, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	out := make([]model.PluginRef, 0, len(b))
	for _, p := range b {
		out = append(out, model.PluginRef{Name: p.row.Name, Version: p.row.Version})
	}
	return out, nil
}

// Read is the bundle of ref, or port.ErrNotInstalled where the release ships
// none.
func (b shippedBundles) Read(ctx context.Context, _ string, ref model.PluginRef) (model.PluginBundle, error) {
	if err := ctx.Err(); err != nil {
		return model.PluginBundle{}, err
	}
	for _, p := range b {
		if p.row.Name == ref.Name && p.row.Version == ref.Version {
			return p.bundle, nil
		}
	}
	return model.PluginBundle{}, fmt.Errorf("the release ships no %s@%s: %w", ref.Name, ref.Version, port.ErrNotInstalled)
}

// PluginReleaseApprovals is what approving every plugin of the release from names
// covers, as ShowLock says it of a lock; a harness's is off where the project in
// root is not opted in to it. from holds the source, the version and the content
// hash, and all three are needed: the hash is never taken from the release
// itself. The release is read from the releases cache alone, and one it does not
// hold is ErrNotReady. For a copy an installed package filled the source is
// asked for the tag, each time, and each approval says so in Copy.
func PluginReleaseApprovals(ctx context.Context, p port.Ports, root model.Root, from model.NamedRelease, rs Releases) ([]model.PluginApproval, error) {
	b, filled, err := heldBundles(ctx, p, from, rs)
	if err != nil {
		return nil, err
	}
	held, err := heldOf(ctx, p.Bundles, root)
	if err != nil {
		return nil, err
	}
	shown, err := showing{b: b, t: p.Trust, tree: p.Tree, root: root, held: held, released: true, all: true}.lock(ctx)
	sayCopy(shown, filled)
	return shown, err
}

// PluginReleaseApprove records the approval of every plugin of the release
// from names, when want is the one digest over them, as ApproveLock does for a
// lock: all or none, over one read of the release. It writes approvals and
// nothing in the folder root.
func PluginReleaseApprove(ctx context.Context, p port.Ports, root model.Root, from model.NamedRelease, rs Releases, want model.Digest) ([]model.PluginApproval, error) {
	shown, err := PluginReleaseApprovals(ctx, p, root, from, rs)
	if err != nil {
		return nil, err
	}
	return approveShown(ctx, p.Trust, shown, want)
}

// heldBundles is the plugins of the release from names, as the releases cache
// holds it, held to from's content hash, and whether an installed package
// filled that copy, which is read only where the cache has no fetched one. No
// file of a release is fetched.
func heldBundles(ctx context.Context, p port.Ports, from model.NamedRelease, rs Releases) (b shippedBundles, filled bool, err error) {
	if from.ContentHash == "" {
		return nil, false, fmt.Errorf("%w: give the release's content hash with --content-hash, as the plan that names the release prints it", ErrReleaseNamed)
	}
	// The three words are held to the form init holds them to, before one of
	// them is said or looked up; the rulebook's name is a stand-in.
	form := ProjectInit{Rulebook: "any", Source: from.Source, Version: from.Version, ContentHash: from.ContentHash, say: rs.Say}
	if err := form.CheckRelease(p); err != nil {
		return nil, false, fmt.Errorf("%w: %w", ErrReleaseNamed, err)
	}
	if rs.Cache == "" {
		return nil, false, fmt.Errorf("%w: no cache folder is set, so no release is read", ErrNotReady)
	}
	// No name is held to the release's own: the words that name it give none.
	pin := pinned{role: "release", version: from.Version, source: from.Source, hash: from.ContentHash, field: "--content-hash", say: rs.Say}
	alone := Releases{Cache: rs.Cache, Say: rs.Say}
	got, err := heldCopy(ctx, p, alone, pin)
	if errors.Is(err, port.ErrNotFetched) {
		got, err = filledCopy(ctx, p, alone, pin)
	}
	if err != nil {
		return nil, false, heldRefused(from, causeOf(err))
	}
	shipped, err := releasedPlugins(p.Tree, got)
	if err != nil {
		return nil, false, heldRefused(from, err)
	}
	return shipped, got.Filled, nil
}

// causeOf is the cause a *ParentError holds, and any other error as it is: its
// own words name a pin of a rulebook, and no pin is read here.
func causeOf(err error) error {
	if pe, ok := errors.AsType[*ParentError](err); ok && pe.Err != nil {
		return pe.Err
	}
	return err
}

// heldRefused is err, of reading the release from names, as the caller ends on
// it: ErrNotReady for one that is not here or cannot be read yet,
// ErrReleaseNamed for one that is refused, and any other error as it is.
func heldRefused(from model.NamedRelease, err error) error {
	if errors.Is(err, port.ErrNotFetched) {
		return fmt.Errorf("%w: release %s is not in the releases cache, and this command fetches nothing: the plan of init or upgrade that names the release fetches it", ErrNotReady, from.Version)
	}
	if _, ok := errors.AsType[*release.NotReady](err); ok {
		return fmt.Errorf("%w: %w", ErrNotReady, err)
	}
	if _, ok := errors.AsType[*release.Refused](err); ok {
		return fmt.Errorf("%w: %w", ErrReleaseNamed, err)
	}
	return err
}
