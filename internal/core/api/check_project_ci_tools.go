package coreapi

import (
	"context"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// A must rule a tool holds is enforced only where CI runs that tool with the
// words that point it at its placed file: a hook can be passed by, and a run
// without the words takes another config. The command is looked for as the CI
// line is (seeCI), in the steps of the workflows, and then below what those
// call (project.ReadCICalls). A tool run by a call that is not followed is
// cleared by a waiver of the rule at the path of the file that holds its line.

// ciTools is what the CI look for each tool's command is made from.
type ciTools struct {
	book      model.Book
	inPlay    []audit.Binding
	manifests map[string]plugin.Tool
	// stood, where given, takes each rule that waived cleared and what by.
	stood map[model.RuleID]string
	// waived says whether a row of the exemptions file clears a rule, and skips
	// are the pin's, on the day today.
	waived func(rule string) (string, bool)
	skips  []model.Skip
	today  string
	// words are what the pinned release fills a run line with.
	words runWords
	// notHeldRuns are the findings of the tools whose line runs a copy that was
	// not held to the lock (installedRead).
	notHeldRuns func(tools []string) []model.GateFinding
	// others are the tools of other parts than every unit's, and shipped are the
	// manifests the release ships of a tool and why each other was not read.
	others  map[string]bool
	shipped func(tool string) ([]plugin.Tool, []error)
	// judged is what a manifest's wiring.judges is held against.
	judged toJudge
	// off are the tools built to no file, which hold no rule CI has to run.
	off map[string]bool
}

// commandInCI is the command a CI job runs for tool over the whole tree, ""
// where its plugin gives none: its run line, or else its program with the words
// of its setting. A run line that reads the staged files alone would pass in CI
// without having looked. A run line with {table} is filled from the release as
// init prints it, and "" where it cannot be, with the reason the release gives,
// its names hidden by mask.
func commandInCI(tool string, m plugin.Tool, from runWords, mask func(string) string) (command, why string) {
	setting := []string{}
	if s := m.Setting; s != nil && s.Argv != nil {
		words, err := filled(s.Argv.Argv, map[string]string{plugin.HoleFile: project.PlaceFile{Tool: tool, Name: s.Argv.File}.Path()})
		if err != nil {
			return "", ""
		}
		setting = words
	}
	if takesTable(m) {
		return tabledInCI(tool, m, from, setting, mask)
	}
	if w := m.Wiring; w != nil && w.RunLine != nil {
		line, err := plugin.FillLine(*w.RunLine, map[string]string{"tool": tool})
		if err != nil || slices.Contains(strings.Fields(line), "--staged") {
			return "", ""
		}
		if holdsSetting(line, setting) {
			return line, ""
		}
	}
	if len(setting) == 0 || len(m.Programs) == 0 {
		return "", ""
	}
	name := programName(m.Programs[0])
	if name == "" {
		return "", ""
	}
	return name + " " + strings.Join(setting, " "), ""
}

// tabledInCI is commandInCI for a run line with {table}, held to the plugin's
// setting as every other line is. No other line stands in for it. An error is
// masked before it is escaped: mask doesn't find a name that an escape changed.
func tabledInCI(tool string, m plugin.Tool, from runWords, setting []string, mask func(string) string) (command, why string) {
	line, unfilled, err := filledRunLine(tool, m, from.saying(mask))
	switch {
	case err != nil:
		return "", plugin.Shown(mask(err.Error()))
	case line == "":
		return "", unfilled
	case slices.Contains(strings.Fields(line), "--staged"):
		return "", ""
	case !holdsSetting(line, setting):
		return "", "no run line: it leaves out the words that point the tool at its setting"
	}
	return line, ""
}

// holdsSetting says that line holds the words of a setting, where there are any.
func holdsSetting(line string, setting []string) bool {
	return len(setting) == 0 || strings.Contains(" "+line+" ", " "+strings.Join(setting, " ")+" ")
}

// programName is the id of p, the name its command line starts with.
func programName(p plugin.Program) string {
	switch {
	case p.Found != nil:
		return p.Found.ID
	case p.At != nil:
		return p.At.ID
	case p.Script != nil:
		return p.Script.ID
	}
	return ""
}

// ownName is the name a file that runs tool holds: its program's, or else the
// tool's. The first word of a run line may be a runner's, such as npx, which
// every script that runs anything through it holds. A program that is not the
// tool, such as go for go-vet, is named with the word its run line puts next.
func ownName(tool string, m plugin.Tool) string {
	name := tool
	if len(m.Programs) > 0 {
		name = firstSaid(programName(m.Programs[0]), tool)
	}
	if name != tool && m.Wiring != nil && m.Wiring.RunLine != nil {
		if words := strings.Fields(*m.Wiring.RunLine); len(words) > 1 && words[0] == name {
			return name + " " + words[1]
		}
	}
	return name
}

// unwaived are the rules of must that no row for the whole project (waived)
// and no skip at the path of a file that names program clears.
func (c ciTools) unwaived(ctx context.Context, in wiredProject, program string, must []model.RuleID) []model.RuleID {
	return slices.DeleteFunc(slices.Clone(must), func(rule model.RuleID) bool {
		if by, ok := c.waived(string(rule)); ok {
			if c.stood != nil {
				c.stood[rule] = by
			}
			return true
		}
		return slices.ContainsFunc(c.skips, func(s model.Skip) bool {
			return slices.ContainsFunc(s.In, func(named string) bool {
				if !project.SkippedAt(c.skips, rule, named, c.today) {
					return false
				}
				// a file git tracks, itself and by no link, that names the program;
				// a skip's path starts at the project's folder
				file := path.Join(in.l.Folder, named)
				if program == "" || linkedAt(in.repo, file) || !tracked(ctx, in, []string{file}) {
					return false
				}
				text, err := readCapped(in.repo, file)
				return err == nil && project.NamesTool(text, program)
			})
		})
	})
}

// kept are the must rules of tool that no skip of the whole project leaves out.
func (c ciTools) kept(tool string) []model.RuleID {
	return mustHeldBy(c.book, c.inPlay, []string{tool}, orSkipped(noRow, c.skips, c.today))
}

// asked are the must rules of tool that CI has to run its command for: none
// where the tool is built to no file or has nothing to judge. A line that holds
// {table} and stands is held to its place then too.
func (c ciTools) asked(tool string) []model.RuleID {
	if c.off[tool] || c.judged.nothing(c.manifests[tool]) != "" {
		return nil
	}
	return c.kept(tool)
}

// check adds to out, for each tool that holds a must rule in force, whether a
// CI job runs its command; the rules of one that none runs are returned as not
// judged. A tool whose line holds {table} is held to its place besides,
// whatever its rules, and with none in play too (tabled).
func (c ciTools) check(ctx context.Context, in wiredProject, mask func(string) string, out model.ProjectCheck) (model.ProjectCheck, []unjudgedRule) {
	out, nothing := c.nothingHere(ctx, in, mask, out)
	places := in.ask.Tiers.table.Wired[string(model.WiringCI)]
	if len(places) == 0 || in.ask.Readers.Words.Missing() != "" {
		out.MustNotInCI = unknownMust(out, nothing)
		return out, nil
	}
	var unjudged []unjudgedRule
	out, unknown := c.unplugged(ctx, in, places, mask, out)
	unknown = append(unknown, nothing...)
	out = c.ofOthers(in, places, mask, out)
	for _, tool := range slices.Sorted(maps.Keys(c.manifests)) {
		must := c.asked(tool)
		switch m := c.manifests[tool]; {
		case takesTable(m):
			var open []model.RuleID
			var rows []unjudgedRule
			out, open, rows = c.tabled(ctx, in, tabledTool{tool, m, must, places, mask}, out)
			unknown = append(unknown, open...)
			unjudged = append(unjudged, rows...)
			continue
		case len(must) == 0:
			continue
		}
		command, unfilled := commandInCI(tool, c.manifests[tool], c.words, mask)
		if command == "" {
			why := firstSaid(mask(unfilled), "its plugin gives no command that reads the whole tree")
			var open []model.RuleID
			out, open = c.noCommand(ctx, in, mask(tool), why, must, out)
			unknown = append(unknown, open...)
			continue
		}
		seen, called := followedCI(in, places, command)
		if seen.held != "" {
			out.Wiring = append(out.Wiring, model.WiringSeen{Line: shownWiring(mask, command), File: seen.held, Present: true})
			continue
		}
		open := c.unwaived(ctx, in, ownName(tool, c.manifests[tool]), must)
		if len(open) == 0 {
			out.Exempt = append(out.Exempt, "the CI step of "+mask(tool)+": waived")
			continue
		}
		if at, ok := unknownInCI(in.ask.Readers.Words.read, in.repo, in.l.Folder, seen.read, ownName(tool, c.manifests[tool])); ok {
			found := len(out.Findings)
			if out = cannotTell(ctx, in, mask, untold{tool, command, open, places, at}, out); len(out.Findings) == found {
				unknown = append(unknown, open...)
			}
			continue
		}
		var missed []model.RuleID
		var rows []unjudgedRule
		out, missed, rows = c.notHeld(ctx, in, mask, unheld{tool, command, open, seen, called, places}, out)
		unknown = append(unknown, missed...)
		unjudged = append(unjudged, rows...)
	}
	out.MustNotInCI = unknownMust(out, unknown)
	return out, unjudged
}

// unplugged says of each tool that holds a must rule, and has no approved
// plugin to say how it is run, that CI was not looked at for it. A tool whose
// rules are said to be unchecked already is not said again. unknown are the
// rules of the rows it adds that no waiver clears.
func (c ciTools) unplugged(ctx context.Context, in wiredProject, places []string, mask func(string) string, out model.ProjectCheck) (_ model.ProjectCheck, unknown []model.RuleID) {
	files, _ := wiredFiles(in.repo, in.l.Folder, places)
	flows := slices.ContainsFunc(files, isWorkflow)
	var tools []string
	for _, b := range c.inPlay {
		if _, ok := c.manifests[b.Tool]; !ok && b.Tool != audit.Program {
			tools = append(tools, b.Tool)
		}
	}
	slices.Sort(tools)
	for _, tool := range slices.Compact(tools) {
		must := c.kept(tool)
		if len(must) == 0 {
			continue
		}
		open := c.unwaived(ctx, in, "", must)
		if len(open) == 0 {
			continue
		}
		unknown = append(unknown, open...)
		if said := slices.ContainsFunc(out.NotChecked, func(n model.NotChecked) bool { return n.Tool == tool }); flows && !said {
			out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: "whether CI runs " + mask(tool) + ", which holds " + joinRules(open) + ", was not checked: no approved plugin of it says how it is run"})
		}
	}
	return out, unknown
}

// followedCI is what the steps of the files show of command, and then what the
// calls of those steps show.
func followedCI(in wiredProject, places []string, command string) (seen ciSeen, called project.CICalled) {
	seen = seeCI(in.ask.Readers.Words.read, in.repo, in.l.Folder, places, command)
	if seen.held == "" {
		seen.held, called = calledInCI(in.ask.Readers.Words.read, in.repo, in.l.Folder, seen.read, command)
	}
	return seen, called
}
