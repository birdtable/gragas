package coreapi

// What the project's own lines make of the release's file for a tool, as the
// tool's plugin compares the two (spec S14, S42): a rule the built file does not
// give the linter is a finding, and each own line is listed.

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// compare asks the plugin of tool to compare the project's own files with built,
// the files placed for it with those lines in them. What could not be compared
// is a row; the error is a run that halts the check. It says whether the
// plugin read and saw whole every file it was handed.
func (c *placedCheck) compare(ctx context.Context, tool string, built []project.PlaceFile, configs []unitConfig) (bool, error) {
	row := "the own lines of " + tool + " were not held to release " + c.l.Pin.Version + "'s: "
	req, own, err := c.compareRequest(ctx, tool, built, filesOf(configs))
	if err != nil {
		c.failedBy(tool, row, err.Error(), err, nil)
		return false, notHeld(err)
	}
	chosen, err := chosenPlugins(ctx, c.ask.Plugins.Plugins, c.ask.Plugins.Root, c.from.tested)
	if err != nil {
		c.failedBy(tool, row, err.Error(), err, nil)
		return false, notHeld(err)
	}
	pl := c.ask.Plugins.Reads.once(chosen[tool])
	answers, all, err := c.answersOf(ctx, tool, pl, req, own, configs)
	if err = errors.Join(err, closePresetPlugins(chosen)); err != nil {
		c.failedBy(tool, row, err.Error(), err, nil)
		return false, notHeld(err)
	}
	// a folder that was not compared may hold a line nobody saw
	if !all {
		c.gap(tool)
	}
	return c.judgeAll(tool, built, answers, all), nil
}

// judgeCompared adds what got says of tool to the check. A rule that is
// missing, a file that was not read, a weaker line, and a line that may be
// weaker since the plugin can't tell which value is looser are findings. own is
// the path of the project's own file, and files are the own files compared.
func (c *placedCheck) judgeCompared(tool, own string, files []plugin.File, got plugin.CompareResponse) {
	show := maskedShown(c.names)
	fix := "take out of " + own + " what loosens or turns off the rule, then type " + presetLine + "; a rule is turned off by an exemption in gragas"
	release := "release " + c.l.Pin.Version
	found := func(rule, file string, at int, msg string) {
		f := gateFinding(model.GateToolConfig, tool+" "+show(rule), file, at, msg, fix)
		c.out.Findings = append(c.out.Findings, ruleFinding(rule, f))
	}
	for _, u := range got.Unread {
		c.out.Findings = append(c.out.Findings, gateFinding(model.GateToolConfig, tool+" "+u.File, u.File, 0,
			u.File+" is not judged: the plugin of "+tool+" did not read it: "+c.say(u.Why), "mend "+u.File))
	}
	// a file that was read and not seen whole ends no run: its row names no
	// tool, so no rule of the tool is counted unjudged
	for _, u := range got.Unseen {
		c.unchecked(u.File + " is not judged whole: the plugin of " + tool + " could not see all of it: " + c.say(u.Why))
	}
	c.noteGaps(tool, got)
	missed, weak := len(c.missed), len(c.weak)
	for _, m := range got.Missing {
		c.missed = append(c.missed, missedRule{rule: builtEntry{tool: tool, rule: m.Rule}, folders: m.Folders, onFinding: len(c.out.Findings)})
		in := inFolders(m.Folders, show)
		found(m.Rule, own, 0, own+" leaves "+tool+" without what "+release+" gives it for "+show(m.Rule)+in)
		c.noteLocked(ownWeaker{rule: m.Rule, file: own, without: tool + in})
	}
	for _, line := range got.Lines {
		where := line.File + ":" + strconv.Itoa(line.Line) + ": " + tool + " " + show(line.Rule)
		switch {
		case line.Verdict == plugin.VerdictWeaker:
			found(line.Rule, line.File, line.Line, where+" is weaker than "+release+"'s")
			c.noteWeaker(tool, files, line)
		case line.Looser == nil && line.Verdict != plugin.VerdictCovered && line.Verdict != plugin.VerdictExtra:
			found(line.Rule, line.File, line.Line, where+" is not judged: the plugin can't tell whether it is weaker than "+release+"'s")
			c.noteLocked(ownWeaker{rule: line.Rule, file: line.File, line: line.Line, unsure: true})
		}
		if e := c.ownLine(tool, line); !slices.Contains(c.out.Own, e) {
			c.out.Own = append(c.out.Own, e)
		}
	}
	for i := missed; i < len(c.missed); i++ {
		for at := weak; at < len(c.weak); at++ {
			if c.weak[at].rule == c.missed[i].rule.rule {
				c.missed[i].lines = append(c.missed[i].lines, at)
			}
		}
	}
}

// builtEntry is the entries a tool holds for one rule in one config file.
type builtEntry struct{ tool, rule, file string }

// noteStricter takes the entries of tool that the project's own lines make
// stricter, say again or add to, and nothing else, in each placed file that is
// as built. The difference of such an entry from the release's is the
// project's own, and no finding. One that may be looser stays one.
func (c *placedCheck) noteStricter(tool string, built []project.PlaceFile, got plugin.CompareResponse) {
	if c.stricter == nil || len(got.Unread) > 0 || len(got.Unseen) > 0 {
		return
	}
	only := map[string]bool{}
	for _, l := range got.Lines {
		noLooser := l.Verdict == plugin.VerdictCovered || l.Verdict == plugin.VerdictExtra || l.Verdict == plugin.VerdictStricter && l.Looser != nil
		before, seen := only[l.Rule]
		only[l.Rule] = noLooser && (before || !seen)
	}
	for _, m := range got.Missing {
		only[m.Rule] = false
	}
	for _, f := range built {
		at := path.Join(c.l.Folder, f.Path())
		if !c.asBuilt[at] {
			continue
		}
		for rule, ok := range only {
			if ok {
				c.stricter[builtEntry{tool, rule, at}] = true
			}
		}
	}
}

// compareRequest is what compare is handed for tool, without its version, and
// the path of the project's own file, from the root. linters are the configs
// that extend what is placed, which are the project's own lines too.
func (c *placedCheck) compareRequest(ctx context.Context, tool string, built []project.PlaceFile, linters []plugin.File) (plugin.CompareRequest, string, error) {
	req := plugin.CompareRequest{Built: []plugin.File{}, Own: []plugin.File{}, Results: []plugin.Result{}}
	own := ""
	for _, f := range built {
		req.Built = append(req.Built, plugin.File{Path: path.Join(c.l.Folder, f.Path()), Data: bytesOfFile(f.Data)})
		if f.Own == "" {
			continue
		}
		kept, there, err := c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{again: presetLine, say: c.say}).read(tool, c.from.owns[tool], c.l.Records.Lock.Tools)
		if err != nil {
			return req, "", err
		}
		if there && own == "" {
			own = kept.path
			// own lines are counted from it, so it is of the record
			c.ask.read.noteBytes(kept.path, kept.data)
			req.Own = append(req.Own, plugin.File{Path: kept.path, Data: bytesOfFile(kept.data)})
		}
	}
	req.Own = append(req.Own, linters...)
	if own == "" && len(linters) > 0 {
		own = linters[0].Path
	}
	leftOut := pinLeftOut(c.read.book(), c.l.Folder, project.TakeOf(c.l.Pin, c.read.book().Rules), c.l.Pin.Skips, dateOf(c.ask.Today))
	entries, _, err := completedWith(ctx, c.ask.Plugins.Plugins, c.ask.Plugins.Root, projectBooked{book: c.read.book(), pinned: c.l.Pin.Places, units: c.units, modules: c.modules, leftOut: leftOut},
		plugin.Tool{Tool: tool, Targets: c.from.targets[tool]})
	if err != nil {
		return req, "", err
	}
	packages, err := buildPackages(c.read.book(), tool, c.units, entries)
	if err != nil {
		return req, "", err
	}
	// the built file has the globs as frameFor's tool counts them (frame.ask), so
	// compare is handed the same; check names the rules of a glob that could not
	// be written so (fromTheRoot)
	f, err := c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{say: c.say}).frameFor(tool)
	if err != nil {
		return req, "", err
	}
	if f.below != "" {
		for i := range packages {
			packages[i].Entries, _ = f.globs(packages[i], nil)
		}
	}
	waits, day := c.in.waits, dateOf(c.ask.Today)
	packages, _, err = heldBack(waits, ownBound(ownRules(c.read.book()), entries), leftOutWhole(leftOut), trialRules(c.read.book()), tool, packages)
	if err != nil {
		return req, "", err
	}
	packages, err = c.comparedChanged(tool, packages, err)
	packages, levels, _ := levelled(c.read.book(), c.l.Folder, project.WaitingLevels(c.l.Levels(), waits, day), day, packages)
	parted := partedBy(c.read.book(), c.l.Folder, project.TakeOf(c.l.Pin, c.read.book().Rules), c.l.Pin.Skips, day)
	req.Packages = parted.apply(withoutLeftOut(asDecided(packages, levels), leftOut))
	if err == nil {
		m := c.from.manifests[tool]
		_, err = c.ask.own(c.tree, c.l.Root, c.l.Folder, placeWords{again: presetLine, say: c.say}).placeCheckers(ctx, m, c.in, entries, req.Packages)
	}
	return req, own, err
}

// linterFiles are the files of linterConfigs that were read, and all as it says.
func (c *placedCheck) linterFiles(tool string, built []project.PlaceFile) ([]plugin.File, bool) {
	configs, all := c.linterConfigs(tool, built)
	return filesOf(configs), all
}

// linterConfigs are the configs of tool that the project's packages keep of
// their own, where what is placed is extended: each file a config's name finds
// in a unit's folder that gragas does not place, a unit at a time. What could
// not be read is a row, and then all is false.
func (c *placedCheck) linterConfigs(tool string, built []project.PlaceFile) (out []unitConfig, all bool) {
	all = true
	names := c.from.spellings(tool, c.from.linters[tool])
	for _, u := range c.units {
		dir := u.dir
		if dir == "." {
			dir = ""
		}
		for _, name := range c.diskNames(dir, names) {
			at := path.Join(dir, name)
			if slices.ContainsFunc(built, func(f project.PlaceFile) bool { return path.Join(c.l.Folder, f.Path()) == at }) {
				continue
			}
			data, there, why, err := readPlaced(c.tree, c.l.Root, at)
			switch {
			case err != nil:
				why = ": " + err.Error()
			case why != "":
				why = ": " + plugin.Shown(at) + " " + why
			case there:
				c.ask.read.noteBytes(at, data)
				out = append(out, unitConfig{dir: dir, name: name, data: data})
			}
			if why != "" {
				all = false
				c.failed(tool, "a config of "+tool+" was not compared"+why)
				out = append(out, unitConfig{dir: dir, name: name, unread: true})
			}
		}
	}
	return out, all
}

// ownLine is line as one of the project's own.
func (c *placedCheck) ownLine(tool string, line plugin.CompareLine) model.OwnEntry {
	e := model.OwnEntry{File: line.File, Line: line.Line, Tool: tool, Key: line.Rule, On: true, Value: canonText(line.Theirs)}
	show := maskedShown(c.names)
	says := ""
	switch line.Verdict {
	case plugin.VerdictCovered:
		e.Word, says = model.OwnCovered, "the same as the release's"
	case plugin.VerdictStricter:
		e.Word, says = model.OwnDiffers, "differs from the release's"
	case plugin.VerdictWeaker:
		e.Word, says = model.OwnWeaker, "weaker than release "+show(c.l.Pin.Version)+"'s"
	case plugin.VerdictExtra:
		e.Word, says = model.OwnAdded, "added"
	case plugin.VerdictTwice:
		e.Word, says = model.OwnTwice, "set twice"
	}
	// as judgeCompared finds it: neither side is known to be the looser
	if line.Looser == nil && line.Verdict == plugin.VerdictStricter {
		e.Word, says = model.OwnUnjudged, "not judged"
	}
	e.Msg = line.File + ":" + strconv.Itoa(line.Line) + ": " + tool + " " + show(line.Rule) + ": " + says
	if value := maskedValue(c.names, e.Value); value != "" {
		e.Msg += ", value " + show(onceQuoted(value))
	}
	return e
}

// onceQuoted is value, the canonical text of what a plugin answered, with one
// pair of quotes: a plugin may answer a text it has quoted already.
func onceQuoted(value string) string {
	var inner string
	if json.Unmarshal([]byte(value), &inner) == nil && len(inner) > 1 && inner[0] == '"' && json.Valid([]byte(inner)) {
		return inner
	}
	return value
}

// say is text as a finding of c says it.
func (c *placedCheck) say(text string) string { return textSaid(c.names, text) }

// entriesOf asks the installed plugin of tool for the entries of data, a
// config at name, which must be text, or with no config where name is "".
func (a ProjectAsk) entriesOf(ctx context.Context, tested *model.Tested, tool string, target plugin.Target, name string, data []byte) ([]plugin.Entry, error) {
	call, version, why := a.Plugins.entries(tested, sourcesOf(a.Readers.Rows))(tool)
	if why != "" {
		return nil, errors.New(why)
	}
	req := plugin.PlanRequest{ToolVersion: version, Config: []plugin.Config{}, Have: []plugin.Result{}, For: plugin.ForConfig, Target: target}
	if name != "" {
		text := string(data)
		if strings.ToValidUTF8(text, "") != text {
			return nil, errors.New(name + " is not UTF-8 text, so it is not given to the plugin")
		}
		req.Config = []plugin.Config{{Path: name, Data: &plugin.Bytes{Text: &text}}}
	}
	got, err := call(ctx, req)
	return got.Entries, err
}
