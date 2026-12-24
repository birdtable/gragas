package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// ErrNoSuchPlugin is a reference that names no plugin the lock holds, and
// ErrManyVersions one that names a plugin the lock holds in more than one
// version, without saying which. Both end the run refused, with nothing read
// further and nothing recorded.
var (
	ErrNoSuchPlugin = errors.New("no such plugin")
	ErrManyVersions = errors.New("more than one version")
	// ErrDigestGiven is a digest the person gave that is not the installed
	// bundle's: the approval is of the bytes shown, and these are others.
	ErrDigestGiven = errors.New("the digest given is not the installed bundle's")
	// ErrApprovalHidden is an approval whose digest was withheld, since the names
	// list hides part of what it covers: it is read on the screen alone.
	ErrApprovalHidden = fmt.Errorf("%w: the names list hides part of this approval, so nothing is recorded under --json; read the approval on the screen, without --json", ErrDigestGiven)
)

// ShowPlugin is what an approval of the plugin ref names covers, read from its
// manifest alone. ref is a name, or a name and a version as name@version; a name the lock holds in more than one version needs the
// version (ErrManyVersions). A harness is also held to the places it names in
// the project at root, read through tree, which a tool's plugin never asks, and
// is said to be off where the project is not opted in to it.
// The bundle is judged first, by pluginbundle.Installable:
// a bundle that changed since it was locked or whose manifest is refused is
// that error, and no screen of grants is built for it, so a refused manifest is
// never shown for a yes. Every text is written by plugin.Shown. A record of
// approvals that cannot be read is an error, never "not approved".
func ShowPlugin(ctx context.Context, b port.Bundles, t port.Trust, tree port.Tree, root model.Root, ref string) (model.PluginApproval, error) {
	which, err := pluginRefOf(ctx, b, root, ref)
	if err != nil {
		return model.PluginApproval{}, err
	}
	held, err := heldOf(ctx, b, root)
	if err != nil {
		return model.PluginApproval{}, err
	}
	return showing{b: b, t: t, tree: tree, root: root, held: held}.plugin(ctx, which)
}

// showing is what approvals are shown from: the bundles and the record of
// approvals, the folder root read through tree, and the project it is of.
type showing struct {
	b    port.Bundles
	t    port.Trust
	tree port.Tree
	root model.Root
	held *projectHeld
	// released says that the plugins are those of a release named by itself,
	// which no project need hold.
	released bool
	// all says that every plugin is shown for one yes. The places of a harness
	// that is off are then not held: nothing is written to them before an opt-in,
	// which holds them itself, and until then they stop no other plugin's yes.
	all bool
}

// plugin is ShowPlugin for the plugin which.
func (s showing) plugin(ctx context.Context, which model.PluginRef) (model.PluginApproval, error) {
	var out model.PluginApproval
	t := s.t
	bundle, err := s.b.Read(ctx, string(s.root), which)
	if err != nil {
		return out, err
	}
	either, err := pluginbundle.Installable(which, bundle)
	if err != nil {
		return out, err //nolint:wrapcheck // the refusal's own words are what the person reads (plugin-add-refused-*, plugin-approve-refused-* and plugin-standin-wrong-contract goldens); a wrap would put its step in front of them
	}
	if either.Harness != nil {
		return s.harness(ctx, *either.Harness, bundle.Read)
	}
	m := *either.Tool
	g, err := pluginbundle.GrantsDigest(m)
	if err != nil {
		return out, fmt.Errorf("digest the grants: %w", err)
	}
	held, err := pluginbundle.GrantsHeld(m)
	if err != nil {
		return out, fmt.Errorf("list the grants held: %w", err)
	}
	ok, err := t.Approved(ctx, bundle.Read)
	if err != nil {
		return out, err
	}
	since, serr := grantsSince(ctx, t, m.Name, held)
	if serr != nil {
		return out, serr
	}
	out = model.PluginApproval{
		Name: modelplugin.Shown(m.Name), Version: modelplugin.Shown(m.Version),
		Digest: bundle.Read, GrantsDigest: g, Held: held, Since: since,
		Tool: modelplugin.Shown(m.Tool), ToolVersions: modelplugin.Shown(m.ToolVersions),
		Approved: ok,
	}
	for _, p := range m.Programs {
		out.Grants = append(out.Grants, grantOf(p))
	}
	for i, p := range plugins.PresetPaths(m) {
		if i == 0 {
			out.Preset = modelplugin.Shown(p)
			continue
		}
		out.PresetMore = append(out.PresetMore, modelplugin.Shown(p))
	}
	out.ResolveFrom, out.Install = linksShown(m)
	out.RunLine, out.RunLineAll = runShown(m), runAllShown(m)
	out.BaselineCommand, out.BaselineAt, out.BaselineValue = baselineShown(m)
	out.Reads = configReads(m.Config, func(s string) string { return s })
	return out, nil
}

// harness is ShowPlugin's answer for the harness h, whose bundle has the digest
// read.
func (s showing) harness(ctx context.Context, h modelplugin.Harness, read model.Digest) (model.PluginApproval, error) {
	off := isOff(s.held, h.Name, s.released)
	if !s.all || !off {
		if err := placesHeld(s.tree, s.root, h.Name, h.Version, h.Harness); err != nil {
			return model.PluginApproval{}, err
		}
	}
	out, err := approvalOfHarness(h)
	if err != nil {
		return model.PluginApproval{}, err
	}
	out.Digest, out.Harness.Off = read, off
	out.Approved, err = s.t.Approved(ctx, read)
	return out, err
}

// linksShown is what an approval shows of how a run reaches past the bundle:
// the folder it links in, "" for none, and the tool's install words, empty
// for none. Plugin upgrade compares the two of the old and the new manifest.
func linksShown(m modelplugin.Tool) (resolveFrom string, install []string) {
	install = []string{}
	if m.ResolveFrom != nil {
		resolveFrom = modelplugin.Shown(*m.ResolveFrom)
	}
	if m.Wiring != nil {
		for _, w := range m.Wiring.Install {
			install = append(install, modelplugin.Shown(w))
		}
	}
	return resolveFrom, install
}

// runShown is the command of the tool's own that init prints for a hook, "" for none: the person approving reads it
// word for word, since they or their script put it into a hook.
func runShown(m modelplugin.Tool) string {
	text, err := runLine(m.Tool, m.Wiring)
	if err != nil {
		return modelplugin.Shown(*m.Wiring.RunLine)
	}
	return text
}

// runAllShown is the command for CI as runShown gives the hook's.
func runAllShown(m modelplugin.Tool) string {
	if m.Wiring == nil {
		return ""
	}
	return filledShown(m.Tool, m.Wiring.RunLineAll)
}

// baselineShown is how the tool starts on old code, "" for what the manifest
// does not give: the command, or the settings key and the value.
func baselineShown(m modelplugin.Tool) (command, at, value string) {
	if m.Wiring == nil || m.Wiring.Baseline == nil {
		return "", "", ""
	}
	b := m.Wiring.Baseline
	if s := b.Setting; s != nil {
		at, value = modelplugin.Shown(s.At), modelplugin.Shown(s.Value)
	}
	return filledShown(m.Tool, b.Command), at, value
}

// filledShown is line with the tool's name filled, as shown text; a line that
// does not fill is shown as written, so no word of it is kept from the person.
func filledShown(tool string, line *string) string {
	if line == nil {
		return ""
	}
	text, err := modelplugin.Fill(*line, map[string]string{"tool": tool})
	if err != nil {
		text = *line
	}
	return modelplugin.Shown(text)
}

// PluginApprove records the approval of the plugin ref names through Trust
// of the ports the run was handed,
// when digest is the installed bundle's: the bytes the person read are the
// bytes approved. A digest that is not (ErrDigestGiven) changes nothing, and
// there is no default: an empty digest is the same refusal. It answers what
// ShowPlugin does, with Recorded and Approved true.
func PluginApprove(ctx context.Context, p port.Ports, root model.Root, ref string, digest model.Digest) (model.PluginApproval, error) {
	got, err := ShowPlugin(ctx, p.Bundles, p.Trust, p.Tree, root, ref)
	if err != nil {
		return got, err
	}
	if err := HeldToDigest(got, digest); err != nil {
		return got, err
	}
	err = p.Trust.Approve(ctx, model.Approval{Digest: got.Digest, Ref: got.Name + "@" + got.Version, Grants: got.GrantsDigest, Held: got.Held})
	if err != nil {
		return got, err
	}
	got.Approved, got.Recorded = true, true
	return got, nil
}

// PluginApproval is ShowPlugin over the ports the run was handed.
func PluginApproval(ctx context.Context, p port.Ports, root model.Root, ref string) (model.PluginApproval, error) {
	return ShowPlugin(ctx, p.Bundles, p.Trust, p.Tree, root, ref)
}

// pluginRefOf finds the one locked plugin ref names.
func pluginRefOf(ctx context.Context, b port.Bundles, root model.Root, ref string) (model.PluginRef, error) {
	refs, err := b.List(ctx, string(root))
	if err != nil {
		return model.PluginRef{}, err
	}
	name, version, versioned := strings.Cut(ref, "@")
	var hit []model.PluginRef
	for _, r := range refs {
		if r.Name == name && (!versioned || r.Version == version) {
			hit = append(hit, r)
		}
	}
	switch len(hit) {
	case 0:
		return model.PluginRef{}, fmt.Errorf("%w: the lock holds none called %s", ErrNoSuchPlugin, modelplugin.Shown(ShownWord(ref)))
	case 1:
		return hit[0], nil
	}
	vs := make([]string, len(hit))
	for i, r := range hit {
		vs[i] = modelplugin.Shown(r.Name + "@" + r.Version)
	}
	slices.Sort(vs)
	return model.PluginRef{}, fmt.Errorf("%w: the lock holds %s; say which", ErrManyVersions, strings.Join(vs, ", "))
}

// grantOf is one program of a manifest as the screen shows it.
func grantOf(p modelplugin.Program) model.PluginGrant {
	var g model.PluginGrant
	var pattern *string
	switch {
	case p.Found != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.Found.ID, p.Found.Versions, p.Found.VersionArgv, p.Found.VersionPattern
		g.Where, g.WholeLine = "pinned", true
	case p.At != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.At.ID, p.At.Versions, p.At.VersionArgv, p.At.VersionPattern
		g.Where, g.Path, g.WholeLine = "path", modelplugin.Shown(p.At.Path), true
	case p.Script != nil:
		g.ID, g.Versions, g.VersionArgv, pattern = p.Script.ID, p.Script.Versions, p.Script.VersionArgv, p.Script.VersionPattern
		g.Where = "script"
		g.Manifest, g.ScriptAt, g.Interpreter = modelplugin.Shown(p.Script.Manifest), modelplugin.Shown(p.Script.ScriptAt), modelplugin.Shown(p.Script.Interpreter)
	}
	g.ID, g.Versions = modelplugin.Shown(g.ID), modelplugin.Shown(g.Versions)
	argv := make([]string, len(g.VersionArgv))
	for i, a := range g.VersionArgv {
		argv[i] = modelplugin.Shown(a)
	}
	g.VersionArgv = argv
	if pattern != nil {
		g.VersionPattern = modelplugin.Shown(*pattern)
	}
	vars := p.CacheVars()
	g.CacheVars = make([]string, len(vars))
	for i, v := range vars {
		g.CacheVars[i] = modelplugin.Shown(v)
	}
	return g
}

// PluginRefused is whether err is a refusal of the person's request, with
// nothing recorded and nothing wrong with the machine: a plugin that is not
// meant, a digest that is not the bundle's or the lock's, a release named that
// is refused, a row of the lock whose plugin its release does not ship, or a
// bundle the judge refuses. Any
// other error is a failure: a record or a bundle that could not be read.
func PluginRefused(err error) bool {
	for _, target := range []error{ErrNoSuchPlugin, ErrManyVersions, ErrDigestGiven, ErrRowsDigest, ErrReleaseNamed, port.ErrDigest, port.ErrManifest, port.ErrModule, port.ErrContract, port.ErrFeature} {
		if errors.Is(err, target) {
			return true
		}
	}
	_, is := errors.AsType[*UnshippedPlugin](err)
	return is
}

// HeldToDigest refuses a digest that is not the one of the plugin shown. An
// empty one approves nothing, whatever the plugin's is. A plan is held to the
// digest it is given as an approval is, and one whose digest was withheld is
// ErrApprovalHidden.
func HeldToDigest(shown model.PluginApproval, digest model.Digest) error {
	switch {
	case shown.Digest == "":
		return ErrApprovalHidden
	case digest == "":
		return fmt.Errorf("%w: it is %s, and no digest was given", ErrDigestGiven, shown.Digest)
	case digest != shown.Digest:
		return fmt.Errorf("%w: it is %s, and %s was given", ErrDigestGiven, shown.Digest, modelplugin.Shown(ShownWord(string(digest))))
	}
	return nil
}
