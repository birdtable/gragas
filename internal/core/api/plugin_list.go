package coreapi

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// ListPlugins lists the plugins the lock of root names, each with the tool its
// manifest serves or that it is a harness, its digest as the bundle lies on disk and whether that
// digest is approved on this machine. It reads through
// Bundles.List and Bundles.Read and judges nothing it shows as fit to run: a
// bundle whose bytes are not its lock's, or whose manifest is refused, is a row
// with a note, and is not approved. A version of a plugin that no command uses,
// for a newer one is installed, has a note that says so. A bundle that cannot be read, a lock that
// cannot, and a record of approvals that cannot be read are errors; the listing
// never says a plugin is unapproved for a record it could not read.
func ListPlugins(ctx context.Context, b port.Bundles, t port.Trust, root model.Root) (model.PluginsListing, error) {
	var out model.PluginsListing
	refs, err := b.List(ctx, string(root))
	if err != nil {
		return out, err
	}
	for _, ref := range refs {
		bundle, err := b.Read(ctx, string(root), ref)
		if err != nil {
			return out, err
		}
		row := model.PluginRow{Name: ref.Name, Version: ref.Version, Digest: bundle.Read}
		m, err := pluginbundle.Installable(ref, bundle)
		judged := err == nil
		switch {
		case err != nil:
			row.Note = modelplugin.Shown(sayNoLogin(err.Error()))
		case m.Harness != nil:
			row.Harness = true
		default:
			row.Tool = m.Tool.Tool
		}
		if unused := notNewest(refs, ref); unused != "" {
			row.Note = strings.TrimPrefix(row.Note+"; "+modelplugin.Shown(unused), "; ")
		}
		ok, err := t.Approved(ctx, bundle.Read)
		if err != nil {
			return out, err
		}
		row.Approved = ok && judged && bundle.Read == bundle.Locked
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// PluginList is ListPlugins over the ports the run was handed: Bundles for the
// lock and its bundles, Trust for the approvals.
func PluginList(ctx context.Context, p port.Ports, root model.Root) (model.PluginsListing, error) {
	return ListPlugins(ctx, p.Bundles, p.Trust, root)
}
