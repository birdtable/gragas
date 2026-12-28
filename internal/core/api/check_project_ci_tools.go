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
	// waived says whether an exception waives a rule, and waivers are the
	// project's own, on the day today.
	waived  func(rule string) (string, bool)
	waivers []model.Waiver
	today   string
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

// unwaived are the rules of must that no waiver clears: one of the whole
// project, or one at the path of a file that holds the line, which is a file
// that names program.
func (c ciTools) unwaived(ctx context.Context, in wiredProject, program string, must []model.RuleID) []model.RuleID {
	return slices.DeleteFunc(slices.Clone(must), func(rule model.RuleID) bool {
		if by, ok := c.waived(string(rule)); ok {
			if c.stood != nil {
				c.stood[rule] = by
			}
			return true
		}
		return slices.ContainsFunc(c.waivers, func(w model.Waiver) bool {
			if project.WaiverMisses(w, rule, "", c.today) == "" {
				return true
			}
			if !project.WaivedAt(c.waivers, rule, w.Path, c.today) {
				return false
			}
			// a file git tracks, itself and by no link, that names the program;
			// a waiver's path starts at the project's folder
			file := path.Join(in.l.Folder, w.Path)
			if program == "" || linkedAt(in.repo, file) || !tracked(ctx, in, []string{file}) {
				return false
			}
			text, err := readCapped(in.repo, file)
			return err == nil && project.NamesTool(text, program)
		})
	})
}

// unheld is a tool's command that no CI file holds, with the rules open over
// it and what the look for it read.
type unheld struct {
	tool, command string
	open          []model.RuleID
	seen          ciSeen
	called        project.CICalled
}

// notHeld adds to out what is said of a tool whose step no CI file holds and no
// waiver clears, and returns the rules whose run in CI is not known. A step
// held and a waiver stand whatever the folder holds: the module is asked about
// only here, where a step would be asked for.
func (c ciTools) notHeld(ctx context.Context, in wiredProject, mask func(string) string, u unheld, out model.ProjectCheck) (model.ProjectCheck, []model.RuleID) {
	tool, command, open, seen, called := u.tool, u.command, u.open, u.seen, u.called
	if why := noGoModule(mask(tool), c.manifests[tool], in.repo, in.l.Folder); why != "" {
		return c.noCommand(ctx, in, mask(tool), why, open, out)
	}
	f := missingStep(mask, tool, command, open, seen, called)
	// with no workflow gragas reads it is printed and not failed
	f.Advisory = !slices.ContainsFunc(seen.read, isWorkflow) && len(seen.broken) == 0
	out.Findings = append(out.Findings, ruleFinding(string(open[0]), f))
	if f.Advisory {
		return out, open
	}
	return out, nil
}

// check adds to out, for each tool that holds a must rule in force, whether a
// CI job runs its command. A project with no CI file gragas reads is told so
// and not failed. A tool whose line holds {table} is held to its place besides,
// whatever its rules, and with none in play too (tabled).
func (c ciTools) check(ctx context.Context, in wiredProject, mask func(string) string, out model.ProjectCheck) model.ProjectCheck {
	out, unjudged := c.nothingHere(ctx, in, mask, out)
	places := in.ask.Tiers.table.Wired[string(model.WiringCI)]
	if len(places) == 0 || in.ask.Readers.Words.Missing() != "" {
		out.MustNotInCI = unknownMust(out, unjudged)
		return out
	}
	out, unknown := c.unplugged(ctx, in, places, mask, out)
	unknown = append(unknown, unjudged...)
	out = c.ofOthers(in, places, mask, out)
	for _, tool := range slices.Sorted(maps.Keys(c.manifests)) {
		must := mustHeldBy(c.book, c.inPlay, []string{tool}, noRow)
		switch m := c.manifests[tool]; {
		case c.judged.nothing(m) != "":
			continue
		case takesTable(m):
			var open []model.RuleID
			out, open = c.tabled(ctx, in, tabledTool{tool, m, must, places, mask}, out)
			unknown = append(unknown, open...)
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
		out, missed = c.notHeld(ctx, in, mask, unheld{tool, command, open, seen, called}, out)
		unknown = append(unknown, missed...)
	}
	out.MustNotInCI = unknownMust(out, unknown)
	return out
}

// nothingHere says of each tool with nothing to judge that no line is asked
// for it. unknown are its must rules that no waiver clears, which nothing
// runs and so none counts as held.
func (c ciTools) nothingHere(ctx context.Context, in wiredProject, mask func(string) string, out model.ProjectCheck) (_ model.ProjectCheck, unknown []model.RuleID) {
	for _, tool := range slices.Sorted(maps.Keys(c.manifests)) {
		why := c.judged.nothing(c.manifests[tool])
		if why == "" {
			continue
		}
		sayNothing(&out, mask(tool), mask(why))
		must := mustHeldBy(c.book, c.inPlay, []string{tool}, noRow)
		unknown = append(unknown, c.unwaived(ctx, in, "", must)...)
	}
	return out, unknown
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
		must := mustHeldBy(c.book, c.inPlay, []string{tool}, noRow)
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

// joinRules is the ids as one list.
func joinRules(ids []model.RuleID) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = string(id)
	}
	return strings.Join(out, ", ")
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
