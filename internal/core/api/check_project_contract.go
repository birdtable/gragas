package coreapi

import (
	"context"
	"errors"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// whyNotOpened says why one plugin did not open, with the line that approves it
// where one may be given.
func (p *pluginTools) whyNotOpened(err error) string {
	why := p.show(err.Error())
	if unapproved, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		// The approval is the person's: it is said and never run.
		if line, given := approveLine(unapproved.Ref, p.show); given {
			why += "; to approve it, run: " + line
		}
	}
	return why
}

// whyEach is why each plugin of failed did not open, each said once: a lock not
// approved is every plugin's reason.
func (p *pluginTools) whyEach(failed []error) []string {
	var out []string
	for _, err := range failed {
		if why := p.whyNotOpened(err); !slices.Contains(out, why) {
			out = append(out, why)
		}
	}
	return out
}

// namingUnopened are the rows for where no rule of a tool is left to name a
// plugin under: each one that did not open is still named. One that is only not
// approved ends no run, since an approval is a person's act on each machine and
// no rule needs the plugin. One that is only not installed is not named: a
// plugin of another language need not be. Any other ends the run, for it cannot
// be told from a tampered one, or no approval opens it. A module is compiled at
// its plugin's first call, so one the host would refuse is not among failed:
// where no rule calls its plugin it is not noticed.
func (p *pluginTools) namingUnopened(ctx context.Context, root model.Root, bs []audit.Binding, failed []error, older string) []model.NotChecked {
	var out, unapproved []model.NotChecked
	said := map[string]bool{}
	for _, err := range failed {
		if errors.Is(err, port.ErrNotInstalled) {
			continue
		}
		msg := unreadAs(err) + p.whyNotOpened(err)
		if olderThanReads(err) != "" {
			msg += older
		}
		if said[msg] {
			continue
		}
		said[msg] = true
		if !errors.Is(err, port.ErrNotApproved) {
			out = append(out, model.NotChecked{Tool: audit.Program, Contract: true, Msg: msg})
			continue
		}
		if p.unneeded(ctx, root, bs, err) {
			msg += "; no rule of this project needs it"
		}
		unapproved = append(unapproved, model.NotChecked{Msg: msg})
	}
	return append(out, unapproved...)
}

// leftUnnamed are the rows that name the plugins which did not open where every
// row of unopened with rules bound, which said why, is of a tool gone says is of
// no unit's parts. A row with none bound names no plugin.
func (p pluginTools) leftUnnamed(unopened []model.NotChecked, gone map[string]bool) []model.NotChecked {
	if p.naming == nil || slices.ContainsFunc(unopened, func(n model.NotChecked) bool { return n.Bindings > 0 && !gone[n.Tool] }) {
		return nil
	}
	return p.naming()
}

// installedTools are the tools of the plugins installed under root, read from
// their manifests: no code of a plugin runs. unnamed is true where the tool of
// one cannot be read.
func (p *pluginTools) installedTools(ctx context.Context, root model.Root) (tools map[string]bool, unnamed bool) {
	tools = map[string]bool{}
	if p.bundles == nil {
		return tools, true
	}
	refs, err := p.bundles.List(ctx, string(root))
	if err != nil {
		return tools, true
	}
	refs, unread := newestRefs(refs)
	unnamed = len(unread) > 0
	for _, ref := range refs {
		b, readErr := p.bundles.Read(ctx, string(root), ref)
		if errors.Is(readErr, port.ErrNotInstalled) {
			continue
		}
		if readErr != nil {
			unnamed = true
			continue
		}
		m, judged := pluginbundle.Installable(ref, b)
		switch {
		case judged != nil:
			unnamed = true
		case m.Tool != nil:
			tools[m.Tool.Tool] = true
		}
	}
	return tools, unnamed
}

// unreadAs opens the row of a failure of namingUnopened.
func unreadAs(err error) string {
	switch {
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return "the run was stopped before the installed plugins were read: "
	case slices.ContainsFunc([]error{port.ErrNotApproved, port.ErrManifest, port.ErrDigest, port.ErrContract, port.ErrFeature, port.ErrModule},
		func(of error) bool { return errors.Is(err, of) }):
		return "an installed plugin was not read: "
	}
	return "the installed plugins were not read: "
}

// unneeded is whether no binding of bs is of the tool of any plugin err says is
// not approved. It is false where a tool cannot be read from its manifest: the
// bytes are read and no code of the plugin runs.
func (p *pluginTools) unneeded(ctx context.Context, root model.Root, bs []audit.Binding, err error) bool {
	var refs []model.PluginRef
	if one, ok := errors.AsType[*UnapprovedPlugin](err); ok {
		refs = []model.PluginRef{one.Ref}
	}
	if lock := (*UnapprovedLock)(nil); errors.As(err, &lock) {
		refs = lock.Plugins
	}
	if p.bundles == nil || len(refs) == 0 {
		return false
	}
	for _, ref := range refs {
		b, readErr := p.bundles.Read(ctx, string(root), ref)
		if readErr != nil {
			return false
		}
		m, judged := pluginbundle.Installable(ref, b)
		if judged != nil {
			return false
		}
		if m.Tool != nil && slices.ContainsFunc(bs, func(bound audit.Binding) bool { return bound.Tool == m.Tool.Tool }) {
			return false
		}
	}
	return true
}
