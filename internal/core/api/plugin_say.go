package coreapi

import (
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// asIs says a text as it is: the lines of a plan that its digest names.
func asIs(text string) string { return text }

// saidBy is text as say lets it be said, each part between sep on its own, so
// the others stand, and then the whole, for a name that spans two.
func saidBy(sep, text string, say func(string) string) string {
	return project.SaidBy(sep, text, say)
}

// saidRef is a plugin's name and version as say lets them be said.
func saidRef(ref model.PluginRef, say func(string) string) string {
	return saidBy("@", ref.Name+"@"+ref.Version, say)
}

// saidEntity is what a change of a plugin's plan is of, a file or a plugin,
// with the word for which of the two as it is.
func saidEntity(entity string, say func(string) string) string {
	kind, of, _ := strings.Cut(entity, ":")
	if kind == "plugin" {
		return kind + ":" + saidBy("@", of, say)
	}
	return kind + ":" + saidBy("/", of, say)
}

// approveLine is the command that shows what an approval of ref covers, and
// whether it is given with the plugin it is of. A line that holds a listed
// name is not: a person would type the mask.
func approveLine(ref model.PluginRef, say func(string) string) (string, bool) {
	const bare = "gragas plugin approve"
	full := bare + " " + ref.Name + "@" + ref.Version
	if say(full) != full || saidRef(ref, say) != ref.Name+"@"+ref.Version {
		return bare, false
	}
	return full, true
}

// upgradeClosing is what an upgrade to ref ends on: what it did, and the
// command that approves the plugin where it may be given.
func upgradeClosing(ref model.PluginRef, say func(string) string) (what, next string) {
	what = saidRef(ref, say) + " is installed and not approved by this upgrade"
	next, given := approveLine(ref, say)
	if !given {
		return what + "; the command that approves it holds a name on the names list and is not given", ""
	}
	return what, next
}

// pluginSection is a plugin's plan in its two forms: the lines as they are,
// which the digest names, and beside them the ones a screen says, made by the
// same steps with each word masked before it is escaped.
func pluginSection(ref model.PluginRef, mask func(string) string, lines func(say func(string) string) ([]string, error)) (model.Section, error) {
	held, err := lines(asIs)
	if err != nil {
		return model.Section{}, err
	}
	said, err := lines(mask)
	if err != nil {
		return model.Section{}, err
	}
	return model.Section{
		Title: "Plugin " + saidRef(ref, asIs), Lines: held,
		Shown: &model.Section{Title: "Plugin " + saidRef(ref, mask), Lines: said},
	}, nil
}

// saidProgram is p with the words a plan says of it as say lets them be said,
// for grantOf to escape.
func saidProgram(p modelplugin.Program, say func(string) string) modelplugin.Program {
	var out modelplugin.Program
	switch {
	case p.Found != nil:
		g := *p.Found
		g.ID, g.Versions, g.VersionArgv, g.VersionPattern = say(g.ID), say(g.Versions), saidEach(g.VersionArgv, say), saidOpt(g.VersionPattern, say)
		out.Found = &g
	case p.At != nil:
		g := *p.At
		g.ID, g.Versions, g.VersionArgv, g.VersionPattern = say(g.ID), say(g.Versions), saidEach(g.VersionArgv, say), saidOpt(g.VersionPattern, say)
		g.Path = saidBy("/", g.Path, say)
		out.At = &g
	case p.Script != nil:
		g := *p.Script
		g.ID, g.Versions, g.VersionArgv, g.VersionPattern = say(g.ID), say(g.Versions), saidEach(g.VersionArgv, say), saidOpt(g.VersionPattern, say)
		g.Manifest, g.ScriptAt, g.Interpreter = saidBy("/", g.Manifest, say), saidBy("/", g.ScriptAt, say), say(g.Interpreter)
		out.Script = &g
	}
	return out
}

// saidTool is what linkLines reads of m, as say lets it be said.
func saidTool(m modelplugin.Tool, say func(string) string) modelplugin.Tool {
	out := modelplugin.Tool{Tool: m.Tool}
	if m.ResolveFrom != nil {
		from := saidBy("/", *m.ResolveFrom, say)
		out.ResolveFrom = &from
	}
	for _, p := range m.InstalledAt {
		out.InstalledAt = append(out.InstalledAt, saidBy("/", p, say))
	}
	if m.InstalledLink != nil {
		link := saidBy("/", *m.InstalledLink, say)
		out.InstalledLink = &link
	}
	out.VersionEndsAt = m.VersionEndsAt
	if m.Wiring == nil {
		return out
	}
	w := *m.Wiring
	w.Install = saidEach(w.Install, say)
	w.RunLine, w.RunLineAll, w.RunLineShown = saidOpt(w.RunLine, say), saidOpt(w.RunLineAll, say), saidOpt(w.RunLineShown, say)
	w.RunLineConfig = saidOpt(w.RunLineConfig, say)
	if w.Baseline != nil {
		b := *w.Baseline
		b.Command = saidOpt(b.Command, say)
		if b.Setting != nil {
			s := *b.Setting
			s.At, s.Value = saidBy("/", s.At, say), say(s.Value)
			b.Setting = &s
		}
		w.Baseline = &b
	}
	out.Wiring = &w
	return out
}

// saidEach is each of words as say lets it be said.
func saidEach(words []string, say func(string) string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = say(w)
	}
	return out
}

// saidOpt is the text word points at as say lets it be said, nil for none.
func saidOpt(word *string, say func(string) string) *string {
	if word == nil {
		return nil
	}
	said := say(*word)
	return &said
}
