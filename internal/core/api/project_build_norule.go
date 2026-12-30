package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// noteNoRule says of tool that its file holds none of the release's rules for
// it, where no package is given an entry, and that the project's parts have
// none where that is why. A rule bound to the tool decides whether the line is
// said, and only those at a target the plugin serves decide the reason.
func (o ownSettings) noteNoRule(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, to *toPlace) {
	if slices.ContainsFunc(packages, func(p plugin.BuildPackage) bool { return len(p.Entries) > 0 }) {
		return
	}
	tool := m.Tool
	if len(boundTo(in.book, tool, nil)) == 0 {
		return
	}
	served := boundTo(in.book, tool, m.Targets)
	var parts []string
	// with no rule at a served target the parts are not why
	have := len(served) == 0
	for _, u := range in.units {
		parts = append(parts, u.scope.Parts...)
		have = have || slices.ContainsFunc(served, func(r model.Rule) bool {
			part, _, _ := strings.Cut(string(r.ID), ".")
			return slices.Contains(u.scope.Parts, part)
		})
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	said := func(say func(string) string) string {
		line := "the file placed for " + say(tool) + " holds none of the release's rules for it"
		if have {
			return line
		}
		named := make([]string, len(parts))
		for i, p := range parts {
			named[i] = say(p)
		}
		return line + ", since the project's parts (" + strings.Join(named, ", ") + ") have none"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	to.lacking = append(to.lacking, lackingLine{tool: tool, msg: said(o.say)})
}

// noteNoFile says that no file of m's tool is placed, where a rule of the
// release binds it and nothing is on, and why. Where the lock holds a file of
// the tool, it says to take out the lines that run it too.
func (o ownSettings) noteNoFile(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, to *toPlace) {
	tool := m.Tool
	if len(boundTo(in.book, tool, nil)) == 0 {
		return
	}
	entries := slices.ContainsFunc(packages, func(p plugin.BuildPackage) bool { return len(p.Entries) > 0 })
	applies := slices.ContainsFunc(boundTo(in.book, tool, nil), func(r model.Rule) bool {
		return slices.ContainsFunc(in.units, func(u unit) bool { return u.scope.Applies(r).Verdict != project.OutOfScope })
	})
	why := "none of the release's rules for it applies here"
	switch {
	case anyOn(packages):
		why = "the pin leaves out every rule of it that is given an entry here"
	case entries:
		why = "every entry of it is off"
	case applies:
		// it waits for a place, is in a conflict or has a target not covered
		why = "no rule of it that applies here gives it an entry"
	}
	held := slices.ContainsFunc(in.held, func(h model.LockFile) bool { return project.PlacedTool(h.Path) == tool })
	said := func(say func(string) string) string {
		line := "no file is placed for " + say(tool) + ": " + why
		if held {
			line += "; take the lines that run " + say(tool) + " out of CI and the hooks"
		}
		return line
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	to.lacking = append(to.lacking, lackingLine{tool: tool, msg: said(o.say)})
}

// noteNoRuleUnbuilt says of each of tools no rule of which applies in the
// project that its file holds none, which the release's manifest is enough to
// tell: no plugin is opened.
func (o ownSettings) noteNoRuleUnbuilt(tools []string, in projectBooked, to *toPlace) error {
	var shipped map[string]plugin.Tool
	for _, tool := range tools {
		if len(boundTo(in.book, tool, nil)) == 0 {
			continue
		}
		if shipped == nil {
			var err error
			if shipped, err = releasedTools(o.tree, in.release); err != nil {
				return err
			}
		}
		m, found := shipped[tool]
		if found && !slices.ContainsFunc(boundTo(in.book, tool, m.Targets), func(r model.Rule) bool {
			return slices.ContainsFunc(in.units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope })
		}) {
			o.noteNoRule(m, in, nil, to)
		}
	}
	return nil
}
