package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/core/link"
	coreplugins "github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// chosenPlugins opens the plugins installed under root and keeps one of each
// tool, by tool: the one place a tool's plugin is chosen, for the rankers,
// the listing, the preset, import and audit alike. Of several versions of one
// plugin the newest alone is opened (newestOf): one that is refused or does not
// open ends the read, and no older version answers in its place. Of several
// plugins of one tool the kept one is the one whose range serves the version of
// the tool the tested set names, else the first in the order List gives. Two that both serve the tested version are
// an error, for which one answers is not the engine's to pick. What a chosen
// plugin has no op for is unanswered: no other plugin of the tool takes its
// place. A plugin that is refused, fails to open or fails to close ends the
// read, with every one opened closed; the caller closes each of the map.
func chosenPlugins(ctx context.Context, plugins port.Plugins, root model.Root, tested *model.Tested) (map[string]port.Plugin, error) {
	by, _, err := choosePlugins(ctx, plugins, root, tested)
	return by, err
}

// choosePlugins is chosenPlugins with the ref each kept plugin was opened by,
// by tool: the ref its bundle is read by (Bundles.Read).
func choosePlugins(ctx context.Context, plugins port.Plugins, root model.Root, tested *model.Tested) (map[string]port.Plugin, map[string]model.PluginRef, error) {
	by, refOf := map[string]port.Plugin{}, map[string]model.PluginRef{}
	if plugins == nil {
		return by, refOf, nil
	}
	fail := func(err error) (map[string]port.Plugin, map[string]model.PluginRef, error) {
		return nil, nil, errors.Join(err, closePresetPlugins(by))
	}
	refs, err := plugins.List(ctx, string(root))
	if err != nil {
		return fail(fmt.Errorf("the plugins installed under %s could not be listed: %w", root, err))
	}
	opening, unread := newestRefs(refs)
	opened, failed := openAll(ctx, plugins, root, refs, opening)
	// failFrom is fail with the plugins opened past the one being read closed
	// too, which by does not hold yet. Those that did not open stay on the
	// error (eachFailure).
	failFrom := func(next int, err error) (map[string]port.Plugin, map[string]model.PluginRef, error) {
		rest := append(slices.Clone(failed[next:]), unread...)
		return fail(withRest(errors.Join(err, closeOpened(opened[next:])), rest))
	}
	for i, ref := range opening {
		pl := opened[i]
		// A harness serves no tool, so what looks for tools passes it over.
		switch {
		case errors.Is(failed[i], pluginbundle.ErrHarness):
			if err := harnessThroughout(ctx, plugins, root, refs, ref); err != nil {
				return failFrom(i+1, err)
			}
			continue
		case failed[i] != nil:
			return failFrom(i+1, failed[i])
		}
		m := pl.Manifest()
		kept, taken := by[m.Tool]
		if !taken {
			by[m.Tool], refOf[m.Tool] = pl, ref
			continue
		}
		drop := pl
		var clash error
		switch held := servesTested(tested, kept.Manifest()); {
		case held && servesTested(tested, m):
			k := kept.Manifest()
			clash = fmt.Errorf("the plugins %s %s and %s %s both serve %s %s, the version the tested set names, so which of them answers for it is not known; keep one installed (gragas plugin list lists them)",
				k.Name, k.Version, m.Name, m.Version, m.Tool, testedVersionOf(tested, m.Tool))
		case !held && servesTested(tested, m):
			by[m.Tool], refOf[m.Tool], drop = pl, ref, kept
		}
		if err := drop.Close(); err != nil {
			d := drop.Manifest()
			clash = errors.Join(clash, fmt.Errorf("the plugin %s %s could not be closed: %w", d.Name, d.Version, err))
		}
		if clash != nil {
			return failFrom(i+1, clash)
		}
	}
	if len(unread) > 0 {
		return fail(withRest(unread[0], unread[1:]))
	}
	return by, refOf, nil
}

// laterFailures is a failure to open with those of the plugins behind it. It
// reads as the first one alone.
type laterFailures struct {
	error
	rest []error
}

func (e laterFailures) Unwrap() error { return e.error }

// withRest is first with what rest holds, a harness passed over aside.
func withRest(first error, rest []error) error {
	var held []error
	for _, err := range rest {
		if err != nil && !errors.Is(err, pluginbundle.ErrHarness) {
			held = append(held, err)
		}
	}
	if len(held) == 0 {
		return first
	}
	return laterFailures{first, held}
}

// eachFailure is why each plugin did not open, by the error chosenPlugins gave.
func eachFailure(err error) []error {
	l, ok := errors.AsType[laterFailures](err)
	if !ok {
		return []error{err}
	}
	return append([]error{err}, l.rest...)
}

// brokenBy is whether a plugin of failed did not open for another cause than
// that it is not installed, a harness aside.
func brokenBy(failed []error) bool {
	return slices.ContainsFunc(failed, func(err error) bool {
		return !errors.Is(err, port.ErrNotInstalled) && !errors.Is(err, pluginbundle.ErrHarness)
	})
}

// newestRefs is the newest installed version of each plugin of refs, in the
// order refs gives. A plugin whose newest cannot be told is left out, with why,
// once.
func newestRefs(refs []model.PluginRef) ([]model.PluginRef, []error) {
	var out []model.PluginRef
	var unread []error
	told := map[string]bool{}
	for _, ref := range refs {
		newest, err := newestOf(refs, ref.Name)
		switch {
		case err != nil:
			if !told[ref.Name] {
				told[ref.Name], unread = true, append(unread, err)
			}
		case ref == newest:
			out = append(out, ref)
		}
	}
	return out, unread
}

// openAll opens each ref of opening side by side, by openChosen: what opened,
// and why one did not, at the ref's own place.
func openAll(ctx context.Context, plugins port.Plugins, root model.Root, refs, opening []model.PluginRef) ([]port.Plugin, []error) {
	opened := make([]port.Plugin, len(opening))
	failed := make([]error, len(opening))
	sideBySide(len(opening), func(i int) {
		opened[i], failed[i] = openChosen(ctx, plugins, root, refs, opening[i])
	})
	return opened, failed
}

// closeOpened closes every plugin of opened that is one, and answers what
// failed.
func closeOpened(opened []port.Plugin) error {
	var errs []error
	for _, pl := range opened {
		if pl != nil {
			errs = append(errs, pl.Close())
		}
	}
	return errors.Join(errs...)
}

// openChosen opens ref, the newest installed version of its plugin, and says
// why one did not open.
func openChosen(ctx context.Context, plugins port.Plugins, root model.Root, refs []model.PluginRef, ref model.PluginRef) (port.Plugin, error) {
	pl, err := plugins.Open(ctx, string(root), ref)
	switch {
	case err == nil:
		return atFirstCall(pl, refs, ref), nil
	case errors.Is(err, port.ErrNotApproved):
		if un, ok := errors.AsType[*UnapprovedLock](err); ok {
			return nil, un
		}
		return nil, &UnapprovedPlugin{Ref: ref, Err: err}
	case ctx.Err() == nil && len(versionsOf(refs, ref.Name)) > 1:
		return nil, newestNotOpened(ref, err)
	}
	return nil, fmt.Errorf("the plugin %s %s could not be opened: %w", ref.Name, ref.Version, err)
}

// harnessThroughout is nil where every installed version of the harness ref is
// one too. A lock two branches merged can hold a tool under its name, which
// passing the name over would drop without a word.
func harnessThroughout(ctx context.Context, plugins port.Plugins, root model.Root, refs []model.PluginRef, ref model.PluginRef) error {
	for _, v := range versionsOf(refs, ref.Name) {
		if v == ref.Version {
			continue
		}
		other := model.PluginRef{Name: ref.Name, Version: v}
		pl, err := plugins.Open(ctx, string(root), other)
		switch {
		case errors.Is(err, pluginbundle.ErrHarness):
			continue
		case err == nil:
			err = pl.Close()
		case errors.Is(err, port.ErrNotApproved):
			err = nil
		}
		if err != nil {
			return fmt.Errorf("the plugin %s %s could not be opened: %w", ref.Name, v, err)
		}
		return fmt.Errorf("the lock holds %s %s as a harness plugin and %s as a tool plugin; remove one of the two: %w", ref.Name, ref.Version, v, coreplugins.ErrOtherKind)
	}
	return nil
}

// testedVersionOf is the version of tool the tested set names, "" for none.
func testedVersionOf(tested *model.Tested, tool string) string {
	if tested == nil {
		return ""
	}
	for _, v := range tested.Tools {
		if v.Name == tool {
			return v.Version
		}
	}
	return ""
}

// servesTested says whether the plugin of m serves the version of its tool the
// tested set names; false where the set names none or the range cannot be
// read, which a rank reports when it asks.
func servesTested(tested *model.Tested, m plugin.Tool) bool {
	v := testedVersionOf(tested, m.Tool)
	if v == "" {
		return false
	}
	vr, err := link.ParseRange(m.ToolVersions)
	if err != nil {
		return false
	}
	in, err := link.InRange(vr, v)
	return err == nil && in
}
