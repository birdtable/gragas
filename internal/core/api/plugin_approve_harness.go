package coreapi

import (
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// placesHeld holds each place the harness name at version names to the project at
// root, with no link on the way: a harness writes nowhere a link leads. A place
// that does is port.ErrManifest.
func placesHeld(t port.Tree, root model.Root, name, version string, s modelplugin.HarnessSpec) error {
	places := []string{s.Folder, path.Join(s.Folder, s.Index)}
	if s.Hook != nil {
		places = append(places, s.Hook.File)
	}
	for _, at := range places {
		rel, err := t.Within(root, path.Join(string(root), at))
		switch {
		case errors.Is(err, port.ErrOutside), errors.Is(err, port.ErrLinked), err == nil && !strings.EqualFold(rel, at):
			return fmt.Errorf("%w: the harness plugin %s %s names %s, which is behind a link or outside the project", port.ErrManifest,
				modelplugin.Shown(name), modelplugin.Shown(version), modelplugin.Shown(at))
		case err != nil:
			return fmt.Errorf("where %s lies in the project could not be told: %w", modelplugin.Shown(at), err)
		}
	}
	return nil
}

// harnessShown is what an approval shows of the harness h.
func harnessShown(h modelplugin.Harness) *model.PluginHarness {
	s := h.Harness
	shown := &model.PluginHarness{Folder: modelplugin.Shown(s.Folder), Index: modelplugin.Shown(s.Index)}
	if s.FilePattern != nil {
		shown.FilePattern = &model.PluginFilePattern{Field: modelplugin.Shown(s.FilePattern.Field), Form: string(s.FilePattern.Form)}
	}
	if s.Hook != nil {
		hook := &model.PluginHook{File: modelplugin.Shown(s.Hook.File), Event: modelplugin.Shown(s.Hook.Event)}
		if s.Hook.Matcher != nil {
			hook.Matcher = modelplugin.Shown(*s.Hook.Matcher)
		}
		for _, w := range s.Hook.Argv {
			hook.Argv = append(hook.Argv, modelplugin.Shown(w))
		}
		shown.Hook = hook
	}
	return shown
}

// approvalOfHarness is ShowPlugin's answer for a harness: it holds no grant,
// so its grants' digest is that of none, and no earlier approval of its name
// is compared with it.
func approvalOfHarness(h modelplugin.Harness) (model.PluginApproval, error) {
	var none modelplugin.Tool
	none.Name = h.Name
	g, err := pluginbundle.GrantsDigest(none)
	if err != nil {
		return model.PluginApproval{}, fmt.Errorf("digest the grants: %w", err)
	}
	return model.PluginApproval{
		Name: modelplugin.Shown(h.Name), Version: modelplugin.Shown(h.Version),
		GrantsDigest: g, Held: []model.GrantHeld{}, Since: model.GrantsSince{Changes: []model.GrantChange{}},
		Grants: []model.PluginGrant{}, Install: []string{}, Harness: harnessShown(h),
	}, nil
}
