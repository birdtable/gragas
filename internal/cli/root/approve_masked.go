package root

import (
	"context"
	"errors"
	"fmt"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// hidesApproval is whether this run answers under --json and the mask of the names list
// changes doc, an approval or a list of them.
func (s *session) hidesApproval(doc any) bool {
	return s.json && coreapi.HidesApproval(s.p.World.Owned, s.p.Config.NamesFile, doc)
}

// withheld leaves the bundle's digest out of approvals where hidesApproval says so:
// what a person approves is what they read, so they read it on the screen. The
// grants' digest stays, since none is taken for --digest.
func (s *session) withheld(doc any, approvals ...*model.PluginApproval) {
	if !s.hidesApproval(doc) {
		return
	}
	for _, a := range approvals {
		a.Digest = ""
	}
	s.diag("approval: ", "the names list hides part of it, so its digest is not said; read the approval on the screen, without --json")
}

// unshown refuses, before anything is recorded, an approval under --json of
// what hidesApproval says was not shown whole: another command says the digest too.
func (s *session) unshown(doc any, err error) error {
	if err != nil || !s.hidesApproval(doc) {
		return err
	}
	return fmt.Errorf("%w: the names list hides part of this approval, so nothing is recorded under --json; read the approval on the screen, without --json", coreapi.ErrDigestGiven)
}

// approval is what an approval of the plugin ref names covers.
func (k kitSession) approval(ctx context.Context, ref string) (model.PluginApproval, error) {
	return listed(ctx, k, withRef(ref, coreapi.PluginApproval))
}

// each is the approvals of the lock with their digests withheld.
func (s *session) each(got []model.PluginApproval, err error) ([]model.PluginApproval, error) {
	all := make([]*model.PluginApproval, len(got))
	for i := range got {
		all[i] = &got[i]
	}
	s.withheld(got, all...)
	return got, err
}

// lockUnshown is unshown over the approvals of the lock.
func (k kitSession) lockUnshown(ctx context.Context) error {
	got, err := listed(ctx, k, coreapi.PluginLockApprovals)
	if errors.Is(err, coreapi.ErrNoSuchPlugin) {
		return nil
	}
	return k.s.unshown(got, err)
}

// releaseApprovals is the approvals of the plugins of the release from names.
func (k kitSession) releaseApprovals(ctx context.Context, from model.Pin) ([]model.PluginApproval, error) {
	world, err := k.withRemote("plugin approve")
	if err != nil {
		return nil, err
	}
	return listedBy(ctx, k, world, func(ctx context.Context, p port.Ports, r model.Root) ([]model.PluginApproval, error) {
		return coreapi.PluginReleaseApprovals(ctx, p, r, from, k.s.releases(false, ""))
	})
}

// PluginReleaseApprovals says what approving every tool plugin of the release
// from names covers.
func (k kitSession) PluginReleaseApprovals(ctx context.Context, from model.Pin) ([]model.PluginApproval, error) {
	return k.s.each(k.releaseApprovals(ctx, from))
}

// PluginReleaseApprove records the approval of every tool plugin of the release
// from names, or of none. It waits for the state folder's lock as PluginApprove
// does.
func (k kitSession) PluginReleaseApprove(ctx context.Context, from model.Pin, d model.Digest) ([]model.PluginApproval, error) {
	if k.s.json {
		if err := k.s.unshown(k.releaseApprovals(ctx, from)); err != nil {
			return nil, err
		}
	}
	world, err := k.withRemote("plugin approve")
	if err != nil {
		return nil, err
	}
	return listedBy(ctx, k, world, func(ctx context.Context, p port.Ports, r model.Root) ([]model.PluginApproval, error) {
		k.s.sayWaiting(p.Trust)
		return coreapi.PluginReleaseApprove(ctx, p, r, from, k.s.releases(false, ""), d)
	})
}
