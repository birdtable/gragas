package coreapi

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ShowLock is what approving every plugin the lock of root names covers, one
// answer for each, in the lock's order. Every bundle is judged: the first that
// changed since it was locked, or whose manifest is refused, is that error and
// no answer, so nothing past it is shown for a yes. A root with no lock, or a
// lock that names none, is a nil list and no error.
func ShowLock(ctx context.Context, b port.Bundles, t port.Trust, tree port.Tree, root model.Root) ([]model.PluginApproval, error) {
	refs, err := b.List(ctx, string(root))
	if err != nil {
		return nil, err
	}
	var out []model.PluginApproval
	for _, r := range refs {
		got, err := ShowPlugin(ctx, b, t, tree, root, r.Name+"@"+r.Version)
		if err != nil {
			return nil, err
		}
		out = append(out, got)
	}
	return out, nil
}

// ApproveLock records the approval of every plugin the lock of root names,
// each for the digest its bundle has on disk, which ShowLock has judged to be
// the lock's. All are judged before one is recorded, so a lock with one bundle
// that differs from it, or one that is refused, approves nothing. It answers
// what ShowLock does, with Recorded and Approved true.
func ApproveLock(ctx context.Context, b port.Bundles, t port.Trust, tree port.Tree, root model.Root) ([]model.PluginApproval, error) {
	shown, err := ShowLock(ctx, b, t, tree, root)
	if err != nil {
		return nil, err
	}
	for i, a := range shown {
		err = t.Approve(ctx, model.Approval{Digest: a.Digest, Ref: a.Name + "@" + a.Version, Grants: a.GrantsDigest, Held: a.Held})
		if err != nil {
			return shown[:i], err
		}
		shown[i].Approved, shown[i].Recorded = true, true
	}
	return shown, nil
}

// PluginLockApprovals is ShowLock over the ports the run was handed.
func PluginLockApprovals(ctx context.Context, p port.Ports, root model.Root) ([]model.PluginApproval, error) {
	return ShowLock(ctx, p.Bundles, p.Trust, p.Tree, root)
}

// PluginLockApprove is ApproveLock over the ports the run was handed.
func PluginLockApprove(ctx context.Context, p port.Ports, root model.Root) ([]model.PluginApproval, error) {
	return ApproveLock(ctx, p.Bundles, p.Trust, p.Tree, root)
}
