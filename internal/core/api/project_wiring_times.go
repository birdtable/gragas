package coreapi

// Which hook a tool's own command goes to, and the lines that have no hook.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// hookTiers is the hook each tool's own command goes to, by the earliest run point among the tool's entries that are
// on, of the rules in force in a project of these scopes: the commit's, or one before it, is the pre-commit hook and the push's is pre-push. A tool that runs
// later only, or has no entry, has no hook and is not in the map.
func hookTiers(book model.Book, scopes []project.Scope) map[string]string {
	out := map[string]string{}
	for _, r := range book.Rules {
		if !project.InForce(r, scopes...) {
			continue
		}
		for _, b := range r.Bindings {
			if b.Severity == model.SeverityOff {
				continue
			}
			switch {
			case b.RunPoint == model.RunEdit || b.RunPoint == model.RunCommit:
				out[b.Tool] = model.TierPreCommit
			case b.RunPoint == model.RunPush && out[b.Tool] == "":
				out[b.Tool] = model.TierPrePush
			}
		}
	}
	return out
}

// usedTools are the tools the rules in force in a project of these scopes use, at any run point, in the order of
// their names, those the book gives to other parts aside: what init wires where --tools names none.
func usedTools(book model.Book, scopes []project.Scope) []string {
	return toolsOf(book, scopes, func(r model.Rule) bool { return project.InForce(r, scopes...) })
}

// trialTools are the tools that rules on trial that apply in these scopes use and no rule in force does: init places
// their files, and nothing asks for them yet.
func trialTools(book model.Book, scopes []project.Scope) []string {
	used := usedTools(book, scopes)
	onTrial := toolsOf(book, scopes, func(r model.Rule) bool {
		return r.Status == model.Trial && slices.ContainsFunc(scopes, func(s project.Scope) bool { return project.Applies(r, s) })
	})
	return slices.DeleteFunc(onTrial, func(tool string) bool { return slices.Contains(used, tool) })
}

// toolsOf are the tools of the bindings that are on of the rules holds takes, in the order of their names, those the
// book gives to other parts than the scopes' aside.
func toolsOf(book model.Book, scopes []project.Scope, holds func(model.Rule) bool) []string {
	var parts []string
	for _, s := range scopes {
		parts = append(parts, s.Parts...)
	}
	var out []string
	for _, r := range book.Rules {
		if !holds(r) {
			continue
		}
		for _, b := range r.Bindings {
			if b.Severity != model.SeverityOff && b.Tool != "" && !toolUnused(book.ToolParts, b.Tool, parts) {
				out = append(out, b.Tool)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Why a tool that is wired gets no hook line.
const (
	noCommand  = "its plugin gives no command of the tool's own"
	noHookTime = "the rulebook runs it at no commit and no push"
	noBin      = "the project uses Yarn PnP, which has no node_modules/.bin"
	noPreset   = "its command names a preset that gragas does not place"
	noStaged   = "its command reads the staged files, and its rules run at no commit"
	forCI      = "its command is the line of a CI job, which holds the table of one release"
)

// presetsAt is the folder the placed presets are in.
const presetsAt = ".gragas/presets/"

// hookCommand is the command a hook may run for one tool: the plugin's run line, but none that names a preset gragas
// does not place, since the file would not be there. why is "" where there is a command.
func hookCommand(tool string, m modelplugin.Tool) (command, why string, err error) {
	if takesTable(m) {
		return "", forCI, nil
	}
	if command, err = runLine(tool, m.Wiring); err != nil || command == "" {
		return "", noCommand, err
	}
	if strings.Contains(command, presetsAt) && m.Delivery != modelplugin.DeliveryPlace && m.Build == nil {
		return "", noPreset, nil
	}
	return command, "", nil
}

// hookLine is the line that runs tool's own command in its hook, or why there is none.
func hookLine(tool, command, tier string, files wired) (model.WiringLine, string) {
	switch {
	case command == "":
		return model.WiringLine{}, noCommand
	case tier == "":
		return model.WiringLine{}, noHookTime
	// at a push nothing is staged, so the command would pass without having looked
	case tier != model.TierPreCommit && slices.Contains(strings.Fields(command), "--staged"):
		return model.WiringLine{}, noStaged
	case strings.HasPrefix(command, "node_modules/") && files.holds(".pnp.cjs"):
		return model.WiringLine{}, noBin
	}
	return model.WiringLine{Kind: model.WiringHook, Tool: tool, Tier: tier, Text: command}, ""
}

// stopAtTheFirst puts the line that ends a hook script on its first failing command before the lines of each hook that
// is a script: a script ends with its last command's code, so a failing linter before a passing check would pass. A
// script that is not there yet gets the line that names its shell too. A hook manager runs each command as its own
// entry and gets neither. words hold that first line: without them a new script
// gets none, never an empty one (withoutFirstLine says so).
func stopAtTheFirst(lines []model.WiringLine, words project.Words) []model.WiringLine {
	for _, tier := range model.WiringTiers() {
		at := slices.IndexFunc(lines, func(l model.WiringLine) bool {
			return l.Kind == model.WiringHook && l.Tier == tier && l.Place.How == model.WiringAsLine
		})
		if at < 0 {
			continue
		}
		place := lines[at].Place
		line := func(how model.WiringHow, text, note string) model.WiringLine {
			place.How = how
			// check can only hold a script the repository carries to it
			unread := how == model.WiringAsHead || place.New || path.Dir(place.File) == gitHooks
			return atPlace(model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text, Optional: unread}, place, note)
		}
		first := []model.WiringLine{line(model.WiringAsFirst, "set -e", "so that a failing command fails the hook")}
		if place.New && words.Missing() == "" {
			first = slices.Insert(first, 0, line(model.WiringAsHead, words.HookFirstLine, "git skips a hook that may not be executed"))
		}
		lines = slices.Insert(lines, at, first...)
	}
	return lines
}

// withoutFirstLine are files with no whole hook script given where the words
// that hold its first line are missing, and each such file says why.
func withoutFirstLine(files []model.WiringFile, words project.Words) []model.WiringFile {
	why := words.Missing()
	for i, f := range files {
		if why != "" && f.Executable {
			files[i].Text, files[i].Unknown = "", "no whole hook file is given without its first line: "+why
		}
	}
	return files
}
