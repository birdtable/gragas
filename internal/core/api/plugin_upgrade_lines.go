package coreapi

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
)

// upgradeLines are the plan's lines: the two digests, each grant that
// changed with what moved in it and the command that asks its version, each
// way past the bundle that moved, the files and the lock, what stays, and that
// the upgrade approves nothing. What changed is told from the manifests as they
// are, and each word is said as say lets it be.
func upgradeLines(u plugins.UpgradePlan, say func(string) string) ([]string, error) {
	if u.Nothing {
		return []string{"nothing to do: " + saidRef(u.Old, say) + " is installed at these files"}, nil
	}
	if u.NewHarness != nil {
		return harnessUpgradeLines(u, say), nil
	}
	ref := model.PluginRef{Name: u.NewManifest.Name, Version: u.NewManifest.Version}
	lines := []string{
		"from " + saidRef(u.Old, say) + ": " + string(u.OldDigest),
		"to " + saidRef(ref, say) + ": " + string(u.Digest),
	}
	if u.Older {
		lines = append(lines, saidRef(ref, say)+" is older than "+say(u.Old.Version)+", as named")
	}
	grants, err := grantLines(u.OldManifest, u.NewManifest, say)
	if err != nil {
		return nil, err
	}
	lines = append(lines, grants...)
	if u.NewManifest.NoProgram() {
		lines = append(lines, "programs: none, the plugin starts no program")
	}
	lines = append(lines, linkLines(u.OldManifest, u.NewManifest, say)...)
	return upgradeTail(lines, u, ref, say), nil
}

// harnessUpgradeLines are upgradeLines for a harness, which has no grant: the
// places it names and the hook's line, where either moved.
func harnessUpgradeLines(u plugins.UpgradePlan, say func(string) string) []string {
	ref := model.PluginRef{Name: u.NewHarness.Name, Version: u.NewHarness.Version}
	lines := []string{
		"from " + saidRef(u.Old, say) + ": " + string(u.OldDigest),
		"to " + modelplugin.Shown(saidRef(ref, say)) + ": " + string(u.Digest),
		"a harness plugin: it runs no program",
	}
	if u.Older {
		lines = append(lines, modelplugin.Shown(saidRef(ref, say))+" is older than "+say(u.Old.Version)+", as named")
	}
	// The plan before an upgrade judged the old one, so it is a harness too.
	was, is := u.OldHarness.Harness, u.NewHarness.Harness
	// A harness of one file has neither, which reads as nothing.
	wasPattern, isPattern := orZero(was.FilePattern), orZero(is.FilePattern)
	wasHook, isHook := orZero(was.Hook), orZero(is.Hook)
	for _, f := range []struct{ what, was, is, parts string }{
		{"the folder", was.Folder, is.Folder, "/"},
		{"the index", was.Index, is.Index, "/"},
		{"the rule files' pattern field", wasPattern.Field, isPattern.Field, " "},
		{"the rule files' pattern form", string(wasPattern.Form), string(isPattern.Form), " "},
		{"the hook's file", wasHook.File, isHook.File, "/"},
		{"the hook's event", wasHook.Event, isHook.Event, " "},
		{"the hook's matcher", orZero(wasHook.Matcher), orZero(isHook.Matcher), " "},
		{"the hook's command", strings.Join(wasHook.Argv, " "), strings.Join(isHook.Argv, " "), " "},
	} {
		if f.was != f.is {
			lines = append(lines, f.what+" changed: "+orNone(modelplugin.Shown(saidBy(f.parts, f.is, say)))+" (was "+orNone(modelplugin.Shown(saidBy(f.parts, f.was, say)))+")")
		}
	}
	return upgradeTail(lines, u, ref, say)
}

// orZero is what p points at, the zero value where it points at nothing.
func orZero[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// upgradeTail is lines with what every upgrade says after what changed.
func upgradeTail(lines []string, u plugins.UpgradePlan, ref model.PluginRef, say func(string) string) []string {
	for _, c := range u.Delta.Changes {
		of := saidEntity(c.Entity, say)
		switch {
		case c.After != "":
			lines = append(lines, of+": "+c.After)
		case c.Field == "lock":
			lines = append(lines, of+": lock entry removed")
		default:
			lines = append(lines, of+": removed")
		}
	}
	for _, s := range u.Stays {
		lines = append(lines, saidRef(s, say)+" stays: the lock names it")
	}
	approve, _ := approveLine(ref, say)
	return append(lines, "this approves nothing: "+modelplugin.Shown(saidRef(ref, say))+" is installed and not approved by this upgrade; "+approve+" shows what an approval covers")
}

// grantLines are the grants added, removed or changed between two manifests,
// compared as plugin approve compares an approval with a bundle
// (changesBetween), each with the command that asks its program's version.
func grantLines(old, now modelplugin.Tool, say func(string) string) ([]string, error) {
	before, err := pluginbundle.GrantsHeld(old)
	if err != nil {
		return nil, fmt.Errorf("list the grants held before: %w", err)
	}
	after, err := pluginbundle.GrantsHeld(now)
	if err != nil {
		return nil, fmt.Errorf("list the grants held after: %w", err)
	}
	changes := changesBetween(before, after)
	if len(changes) == 0 {
		return []string{"grants: none added, removed or changed"}, nil
	}
	was, is := grantsByID(old, say), grantsByID(now, say)
	lines := make([]string, 0, len(changes))
	for _, c := range changes {
		switch {
		case c.ID == pluginbundle.ConfigGrant && c.Change == model.GrantRemoved:
			lines = append(lines, "the read of the config removed")
		case c.ID == pluginbundle.ConfigGrant:
			lines = append(lines, "the read of the config "+c.Change+": "+strings.Join(configReads(now.Config, say), "; "))
		case c.Change == model.GrantRemoved:
			lines = append(lines, "grant "+was[c.ID].said.ID+" removed: its version was asked with "+argvShown(was[c.ID].said))
		case c.Change == model.GrantAdded:
			lines = append(lines, "grant "+is[c.ID].said.ID+" added: its version is asked with "+argvShown(is[c.ID].said))
		default:
			lines = append(lines, "grant "+is[c.ID].said.ID+" changed: "+grantMoved(was[c.ID], is[c.ID]))
		}
	}
	return lines, nil
}

// grantMoved is what moved in a grant that kept its id, read from the two
// grants as plugin approve shows them (grantOf): how its program is found,
// its place, its script's manifest, pointer and interpreter, its version
// range and pattern, each as it is now and as it was, and then the command
// that asks its version. A grant whose digest moved in nothing the approval
// shows by field says plugin approve shows the rest.
func grantMoved(was, is saidGrant) string {
	var parts []string
	for _, f := range []struct {
		what string
		of   func(model.PluginGrant) string
	}{
		{"found by", func(g model.PluginGrant) string { return g.Where }},
		{"path", func(g model.PluginGrant) string { return g.Path }},
		{"manifest", func(g model.PluginGrant) string { return g.Manifest }},
		{"script at", func(g model.PluginGrant) string { return g.ScriptAt }},
		{"interpreter", func(g model.PluginGrant) string { return g.Interpreter }},
		{"versions", func(g model.PluginGrant) string { return g.Versions }},
		{"version pattern", func(g model.PluginGrant) string { return g.VersionPattern }},
	} {
		if f.of(was.held) != f.of(is.held) {
			parts = append(parts, f.what+" "+orNone(f.of(is.said))+" (was "+orNone(f.of(was.said))+")")
		}
	}
	argv := "its version is asked with " + argvShown(is.said)
	same := slices.Equal(was.held.VersionArgv, is.held.VersionArgv)
	if !same {
		argv += " (was " + argvShown(was.said) + ")"
	}
	parts = append(parts, argv)
	if same && len(parts) == 1 {
		parts = append(parts, "plugin approve shows the rest")
	}
	return strings.Join(parts, "; ")
}

// linkLines are a line for each way a run reaches past the bundle that moved
// between two manifests, as plugin approve shows them (linksShown): the folder
// a run links in, where the tool is installed, its install words, hook line, CI line and baseline, and the config the project's
// config is wired to extend.
func linkLines(old, now modelplugin.Tool, say func(string) string) []string {
	var lines []string
	saidOld, saidNow := saidTool(old, say), saidTool(now, say)
	saidWasFrom, saidWasInstall := linksShown(saidOld)
	saidIsFrom, saidIsInstall := linksShown(saidNow)
	wasFrom, wasInstall := linksShown(old)
	isFrom, isInstall := linksShown(now)
	if wasFrom != isFrom {
		lines = append(lines, "resolve_from changed: "+orNone(saidIsFrom)+" (was "+orNone(saidWasFrom)+")")
	}
	if !slices.Equal(old.InstalledAt, now.InstalledAt) {
		lines = append(lines, "installed_at changed: "+orNone(strings.Join(installedShown(saidNow), ", "))+" (was "+orNone(strings.Join(installedShown(saidOld), ", "))+")")
	}
	for _, member := range []struct {
		name            string
		was, is         *string
		saidWas, saidIs *string
	}{
		{"installed_link", old.InstalledLink, now.InstalledLink, saidOld.InstalledLink, saidNow.InstalledLink},
		{"version_ends_at", old.VersionEndsAt, now.VersionEndsAt, saidOld.VersionEndsAt, saidNow.VersionEndsAt},
	} {
		if shownOr(member.was) != shownOr(member.is) {
			lines = append(lines, member.name+" changed: "+orNone(shownOr(member.saidIs))+" (was "+orNone(shownOr(member.saidWas))+")")
		}
	}
	if !slices.Equal(wasInstall, isInstall) {
		lines = append(lines, "the install words changed: "+orNone(strings.Join(saidIsInstall, " "))+" (was "+orNone(strings.Join(saidWasInstall, " "))+")")
	}
	if goModuleShown(old) != goModuleShown(now) {
		lines = append(lines, "go module changed: "+orNone(goModuleShown(now))+" (was "+orNone(goModuleShown(old))+")")
	}
	if runShown(old) != runShown(now) {
		title := "the hook line"
		if takesTable(now) {
			title = "the line of a CI job"
		}
		lines = append(lines, title+" changed: "+orNone(runShown(saidNow))+" (was "+orNone(runShown(saidOld))+")")
	}
	if runAllShown(old) != runAllShown(now) {
		lines = append(lines, "the CI line changed: "+orNone(runAllShown(saidNow))+" (was "+orNone(runAllShown(saidOld))+")")
	}
	if shownLineShown(old) != shownLineShown(now) {
		lines = append(lines, "the line with the second file changed: "+orNone(shownLineShown(saidNow))+" (was "+orNone(shownLineShown(saidOld))+")")
	}
	if configLineShown(old) != configLineShown(now) {
		lines = append(lines, "the package line changed: "+orNone(configLineShown(saidNow))+" (was "+orNone(configLineShown(saidOld))+")")
	}
	if baselineText(old) != baselineText(now) {
		lines = append(lines, "the baseline changed: "+orNone(baselineText(saidNow))+" (was "+orNone(baselineText(saidOld))+")")
	}
	return lines
}

// baselineText is a manifest's baseline in one line, "" for none.
func baselineText(m modelplugin.Tool) string {
	command, at, value := baselineShown(m)
	if at != "" || value != "" {
		return "set " + at + " to " + value
	}
	return command
}

// saidGrant is one grant as the manifest holds it, which tells what moved, and
// as a plan says it.
type saidGrant struct{ held, said model.PluginGrant }

// grantsByID is each grant of m as the screen shows it, by its id as held.
func grantsByID(m modelplugin.Tool, say func(string) string) map[string]saidGrant {
	out := make(map[string]saidGrant, len(m.Programs))
	for _, p := range m.Programs {
		g := saidGrant{held: grantOf(p), said: grantOf(saidProgram(p, say))}
		out[g.held.ID] = g
	}
	return out
}

// argvShown is the arguments a grant's program is asked its version with, as
// one line.
func argvShown(g model.PluginGrant) string {
	if len(g.VersionArgv) == 0 {
		return "no arguments"
	}
	return strings.Join(g.VersionArgv, " ")
}
