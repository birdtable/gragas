package coreapi

// The plugins of a project that pins a release are approved once, all by one
// digest. A run that needs one this machine has not approved ends on that one
// step, whichever plugin it met first.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// UnapprovedLock is a run ended by plugins of the release a project pins that
// this machine has not approved: every one of the lock's, a harness's among them,
// since one approval covers them all. It matches port.ErrNotApproved, and the
// ending names the approval of the lock.
type UnapprovedLock struct {
	Plugins []model.PluginRef
	// Err is why an approval could not be read, nil where each was.
	Err error
}

func (e *UnapprovedLock) Error() string {
	names := make([]string, 0, len(e.Plugins))
	for _, ref := range e.Plugins {
		names = append(names, plugin.Shown(ref.Name)+" "+plugin.Shown(ref.Version))
	}
	said := "the plugins of the release this project pins are approved all at once, and on this machine these are not: " + strings.Join(names, ", ")
	if e.Err != nil {
		said += ": " + e.Err.Error()
	}
	return said
}

// Unwrap is port.ErrNotApproved, and why an approval could not be read.
func (e *UnapprovedLock) Unwrap() []error {
	if e.Err != nil {
		return []error{port.ErrNotApproved, e.Err}
	}
	return []error{port.ErrNotApproved}
}

// unapprovedLock is the UnapprovedLock of the project the folder root is of,
// nil where each plugin of its lock is approved and where the folder is no
// project of a pinned release. An approval that cannot be read is none. No
// bundle is read.
func unapprovedLock(ctx context.Context, b port.Bundles, t port.Trust, root model.Root) (*UnapprovedLock, error) {
	r, ok := b.(heldReader)
	if !ok {
		return nil, nil
	}
	at, err := r.at(ctx, string(root))
	if err != nil {
		return nil, fmt.Errorf("the plugins of the release the project pins: %w", err)
	}
	if !at.pinned {
		return nil, nil
	}
	out := &UnapprovedLock{}
	for _, row := range at.rows() {
		approved, err := t.Approved(ctx, model.Digest(row.Digest))
		if ended := ctx.Err(); ended != nil {
			return nil, ended
		}
		if err != nil || !approved {
			out.Plugins = append(out.Plugins, model.PluginRef{Name: row.Name, Version: row.Version})
			out.Err = errors.Join(out.Err, err)
		}
	}
	if len(out.Plugins) == 0 {
		return nil, nil
	}
	return out, nil
}

// lockApproved is nil where this machine has approved every plugin of a tool
// that the lock of the project at root names, the UnrowedLock where the lock
// lacks a row of its release, whose files own lists for the one check read, and
// the UnapprovedLock where one is not approved, so that a check ends once on the
// one step and not on a row for each tool.
// A harness's plugin alone ends none: a check opens none. Nor does a plugin whose
// bundle is refused, which no approval opens: what needs it says why.
func lockApproved(ctx context.Context, p port.Ports, root model.Root, own heldList) error {
	if root == "" {
		return nil
	}
	if err := wholeLock(ctx, p.Bundles, root, own); err != nil {
		return err
	}
	un, err := unapprovedLock(ctx, p.Bundles, p.Trust, root)
	if err != nil || un == nil {
		return err
	}
	for _, ref := range un.Plugins {
		b, err := p.Bundles.Read(ctx, string(root), ref)
		if err == nil {
			_, err = pluginbundle.Judge(ref, b)
		}
		if ended := ctx.Err(); ended != nil {
			return ended
		}
		if err == nil {
			return un
		}
	}
	return nil
}

// LockedPlugins is Plugins whose refusal of a plugin that is not approved is, in
// a project that pins a release, the UnapprovedLock of that project, or the
// UnrowedLock where its lock lacks a row; where that could not be compared, the
// refusal says so too. It approves nothing and opens nothing that Plugins does not.
type LockedPlugins struct {
	port.Plugins
	Bundles port.Bundles
	Trust   port.Trust
}

// Open is Plugins' Open.
func (l LockedPlugins) Open(ctx context.Context, root string, ref model.PluginRef) (port.Plugin, error) {
	pl, err := l.Plugins.Open(ctx, root, ref)
	if err == nil {
		return pl, nil
	}
	if !errors.Is(err, port.ErrNotApproved) {
		return nil, err
	}
	whole := wholeLock(ctx, l.Bundles, model.Root(root), heldList{})
	if gap, ok := errors.AsType[*UnrowedLock](whole); ok {
		return nil, gap
	}
	if ended := ctx.Err(); ended != nil {
		return nil, ended
	}
	if whole != nil {
		return nil, errors.Join(err, whole)
	}
	un, unread := unapprovedLock(ctx, l.Bundles, l.Trust, model.Root(root))
	if unread != nil {
		return nil, errors.Join(err, unread)
	}
	if un != nil {
		return nil, un
	}
	return nil, err
}
