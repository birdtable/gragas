package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// ErrRowsDigest is a digest given for the plugins of a lock or of a release that
// is not theirs, or none given: the approval is of the rows shown, and these are
// others.
var ErrRowsDigest = errors.New("the digest given is not the one over these plugins")

// ShowLock is what approving every plugin the lock of root names covers, one
// answer for each, in the lock's order. Every bundle is judged: the first that
// changed since it was locked, or whose manifest is refused, is that error and
// no answer, so nothing past it is shown for a yes. A row of a project's lock
// whose plugin the release does not ship is an UnshippedPlugin, never passed over.
// A root with no lock, or a lock that names none, is a nil list and no error; a
// lock that lacks the row of a plugin of its release is the UnrowedLock, and one
// whose release has no copy here to compare it with is ErrNotReady.
func ShowLock(ctx context.Context, b port.Bundles, t port.Trust, tree port.Tree, root model.Root) ([]model.PluginApproval, error) {
	if err := wholeLock(ctx, b, root, heldList{}); err != nil {
		return nil, err
	}
	held, err := heldOf(ctx, b, root)
	if err != nil {
		return nil, err
	}
	return showing{b: b, t: t, tree: tree, root: root, held: held, all: true}.lock(ctx)
}

// lock is ShowLock over every plugin the bundles list.
func (s showing) lock(ctx context.Context) ([]model.PluginApproval, error) {
	refs, err := s.b.List(ctx, string(s.root))
	if err != nil {
		return nil, err
	}
	var out []model.PluginApproval
	for _, r := range refs {
		got, err := s.plugin(ctx, r)
		if err != nil {
			return nil, unshipped(s.held, r, err)
		}
		out = append(out, got)
	}
	return out, nil
}

// LockRows is the one digest over the plugins shown, which a yes to all of them
// is given for. The rows are those that were judged and shown, never a second
// read of the lock. One that stands twice is refused (ErrRowsDigest).
func LockRows(shown []model.PluginApproval) (model.Digest, error) {
	rows := make([]model.LockPlugin, 0, len(shown))
	seen := map[string]bool{}
	for _, a := range shown {
		ref := a.Name + "@" + a.Version
		if seen[ref] {
			return "", fmt.Errorf("%w: %s stands among them twice", ErrRowsDigest, ref)
		}
		seen[ref] = true
		rows = append(rows, model.LockPlugin{Name: a.Name, Version: a.Version, Digest: string(a.Digest)})
	}
	is, err := pluginbundle.RowsDigest(rows)
	if err != nil {
		return "", fmt.Errorf("the digest over the plugins: %w", err)
	}
	return is, nil
}

// ApproveLock records the approval of every plugin the lock of root names,
// each for the digest its bundle has on disk, which ShowLock has judged to be
// the lock's, when want is the one digest over them (LockRows). All are judged
// before one is recorded, so a lock with one bundle that differs from it, or
// one that is refused, approves nothing, and neither does another digest or
// none (ErrRowsDigest). It answers what ShowLock does, with Recorded and
// Approved true.
func ApproveLock(ctx context.Context, b port.Bundles, t port.Trust, tree port.Tree, root model.Root, want model.Digest) ([]model.PluginApproval, error) {
	shown, err := ShowLock(ctx, b, t, tree, root)
	if err != nil {
		return nil, err
	}
	return approveShown(ctx, t, shown, want)
}

// approveShown records the approval of every plugin shown, when want is the one
// digest over them.
func approveShown(ctx context.Context, t port.Trust, shown []model.PluginApproval, want model.Digest) ([]model.PluginApproval, error) {
	if err := HeldToRows(shown, want); err != nil {
		return nil, err
	}
	for i, a := range shown {
		err := t.Approve(ctx, model.Approval{Digest: a.Digest, Ref: a.Name + "@" + a.Version, Grants: a.GrantsDigest, Held: a.Held})
		if err != nil {
			return shown[:i], err
		}
		shown[i].Approved, shown[i].Recorded = true, true
	}
	return shown, nil
}

// HeldToRows refuses a want that is not the digest over the plugins shown. It
// names those this machine has not approved, whose rows are new to it, and not
// the digest that would be right: that one is read where they are shown. A plan
// is held to the digest it is given as an approval is, and one whose digests
// were withheld is ErrApprovalHidden.
func HeldToRows(shown []model.PluginApproval, want model.Digest) error {
	if len(shown) == 0 {
		if want == "" {
			return nil
		}
		return fmt.Errorf("%w: there is no plugin to approve", ErrRowsDigest)
	}
	if slices.ContainsFunc(shown, func(a model.PluginApproval) bool { return a.Digest == "" }) {
		return ErrApprovalHidden
	}
	is, err := LockRows(shown)
	if err != nil {
		return err
	}
	if want == is {
		return nil
	}
	given := "another was given"
	if want == "" {
		given = "none was given"
	}
	var unapproved []string
	for _, a := range shown {
		if !a.Approved {
			unapproved = append(unapproved, a.Name+"@"+a.Version)
		}
	}
	if len(unapproved) > 0 {
		given += "; not approved on this machine: " + strings.Join(unapproved, ", ")
	}
	return fmt.Errorf("%w: %s; the plan of init or upgrade gives the line with the digest, and so does the plan of this approval", ErrRowsDigest, given)
}

// PluginLockApprovals is ShowLock over the ports the run was handed.
func PluginLockApprovals(ctx context.Context, p port.Ports, root model.Root) ([]model.PluginApproval, error) {
	return ShowLock(ctx, p.Bundles, p.Trust, p.Tree, root)
}

// PluginLockApprove is ApproveLock over the ports the run was handed.
func PluginLockApprove(ctx context.Context, p port.Ports, root model.Root, want model.Digest) ([]model.PluginApproval, error) {
	return ApproveLock(ctx, p.Bundles, p.Trust, p.Tree, root, want)
}
