package coreapi

// The ways round a locked rule (project.LockedRules): not taking it, a skip or
// a waiver, a lower level, a looser change, a weaker own line, a wait and an
// own rule in its place. Each is a finding of its own that fails whatever the
// rule's strength, unless the rulebook's line of allow opens the rule.

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
	"github.com/birdtable/gragas/internal/port"
)

// ownWeaker is one weaker line a comparison named, as the locked rules read it.
type ownWeaker struct {
	rule, file string
	line       int
	// unsure says the plugin can't tell which of the two is looser.
	unsure bool
	// without is the tool the file leaves without the rule, and the folders it
	// does so in, "" for a line that is weaker.
	without string
}

// lockedCheck is what the locked rules are held against.
type lockedCheck struct {
	l        project.Loaded
	book     model.Book
	replaced []replacedRule
	weaker   map[ownWeaker]bool
	repo     fs.FS
	plugins  port.Plugins
	root     model.Root
	today    string
	mask     func(string) string
	// rulebook says the lines are a rulebook's on its base, not a project's.
	rulebook bool
}

// lockedChecks is out with a finding for each way round a locked rule, and a
// listed line for each rule a line of allow opens.
func lockedChecks(ctx context.Context, c lockedCheck, out model.ProjectCheck) (model.ProjectCheck, error) {
	rules := slices.Clone(c.book.Rules)
	for _, r := range c.replaced {
		rules = append(rules, r.rule)
	}
	locked := project.LockedRules(c.l.Pin, c.book, rules, c.today)
	if len(locked) == 0 {
		return out, nil
	}
	changes, err := changesOf(c.l.PinPath, c.l.Pin, c.book, c.today)
	if err != nil {
		return out, err
	}
	worded, err := wordedBy(c.l.PinPath, c.l.Pin, c.book, c.today)
	if err != nil {
		return out, err
	}
	ranks := newRankers(c.plugins, c.root).reading(c.book.Identity)
	ways := lockedWays{
		lockedCheck: c, take: project.TakeOf(c.l.Pin, rules), changed: project.ChangedRules(changes, c.book.Rules), worded: worded,
		waived: waivedRows(c.repo, c.today, project.CurrentIDs(rules)), rank: ranks.of(ctx),
		asked: func(tool string) bool { return ranks.err == nil && !slices.Contains(ranks.unserved, tool) },
	}
	for _, k := range locked {
		id := string(k.Rule.ID)
		head := id + " is locked by the rulebook " + model.Shown(k.Rulebook)
		if k.Open != nil {
			out.Exempt = append(out.Exempt, head+" and opened for this project until "+k.Open.Until+": "+c.mask(k.Open.Reason))
			continue
		}
		for _, w := range ways.round(k.Rule) {
			f := gateFinding(model.GateLockedRule, id, w.file, w.line, head+", and "+c.mask(w.how), w.fix+", or have the rulebook "+model.Shown(k.Rulebook)+" open it with a line of allow")
			f.Rule = k.Rule.ID
			out.Findings = append(out.Findings, f)
		}
	}
	// a plugin that is missing or failed is said by the finding of each line it
	// could not rank, so it does not end the whole check
	answered := ranks.err == nil && len(ranks.unserved) == 0
	if err := ranks.close(); err != nil && answered {
		return out, err
	}
	return out, nil
}

// lockedWays is what the ways round one rule are read from.
type lockedWays struct {
	lockedCheck
	take    []model.Take
	changed map[model.RuleID][]project.Changed
	worded  map[model.RuleID]model.PinChange
	waived  map[model.RuleID]string
	rank    func(tool string) link.Rank
	// asked says the plugin of tool answered each rank asked of it.
	asked func(tool string) bool
}

// wayRound is one way a project goes round a locked rule: where it is written,
// what it does and how to end it.
type wayRound struct {
	file     string
	line     int
	how, fix string
}

// round are the ways the project goes round r. A rule an own rule replaces is
// out of the book, so that is all there is to say of it.
func (w lockedWays) round(r model.Rule) []wayRound {
	for _, x := range w.replaced {
		if x.rule.ID == r.ID {
			return []wayRound{{w.l.PinPath, 0, "the own rule " + string(x.by) + " replaces it", "take replaces out of " + string(x.by)}}
		}
	}
	out := w.left(r)
	out = append(out, w.lowered(r)...)
	out = append(out, w.loosened(r)...)
	out = append(out, w.reworded(r)...)
	out = append(out, w.weakened(r)...)
	return append(out, w.waiting(r)...)
}

// left are the lines that leave r out: take, skip and waiver.
func (w lockedWays) left(r model.Rule) []wayRound {
	var out []wayRound
	if in, whole := project.TakenOnlyIn(w.take, r); !whole {
		who, whole := "this project", "take it in the whole project in "
		if w.rulebook {
			who, whole = "this rulebook", "take it in "
		}
		how := who + " does not take it"
		if len(in) > 0 {
			how = who + " takes it only in " + strings.Join(in, ", ")
		}
		out = append(out, wayRound{w.l.PinPath, 0, how, whole + w.l.PinPath})
	}
	for _, s := range w.l.Pin.Skips {
		named := project.SkipCovering(s, project.ImplicationsOf(w.book.Vocabulary), r, w.today)
		// a package's lift takes a skip back: it leaves nothing out
		if named == "" || s.Lift {
			continue
		}
		file := w.l.PinPath
		if s.Package != "" {
			file = s.File
		}
		how := "the line of skip for " + named + " leaves it out"
		if len(s.In) > 0 {
			how += " in " + strings.Join(s.In, ", ")
		}
		out = append(out, wayRound{file, s.Line, how, "take that line of skip out of " + file})
	}
	if until, ok := w.waived[r.ID]; ok {
		out = append(out, wayRound{project.ExemptionsFile, 0, "a row of " + project.ExemptionsFile + " waives it until " + until, "take the row out of " + project.ExemptionsFile})
	}
	return out
}

// reworded is the line of change that gives r another sentence or other
// examples, which agents and reviewers read in place of the release's. No
// plugin can say that words are as strict. Its reason_text stands beside the
// release's rule and replaces nothing.
func (w lockedWays) reworded(r model.Rule) []wayRound {
	k, ok := w.worded[r.ID]
	if !ok || k.Sentence == "" && k.Examples == nil {
		return nil
	}
	return []wayRound{{w.l.PinPath, k.Line, "the line of change words it anew, and nobody can say that the new words are as strict", "take sentence and examples out of that line of change in " + w.l.PinPath}}
}

// lowered are the places where a line of level has r lower than the release
// does. Where the release has r at a level, that is the measure; where not,
// report is always lower, and warn is where the rule fails a run.
func (w lockedWays) lowered(r model.Rule) []wayRound {
	fails := r.Strength == model.Must || slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return b.Severity == model.SeverityError })
	var out []wayRound
	for _, said := range project.LevelsSaid(w.l.Levels(), r, w.today) {
		k := said.Line
		quiet := k.Is == model.LoudReport || k.Is == model.LoudWarn && fails
		if r.Level != "" {
			quiet = k.Is.Rank() < r.Level.Rank()
		}
		if !quiet {
			continue
		}
		file, how := w.l.PinPath, "the line of level for "+k.For+" has it at "+string(k.Is)
		if k.Package != "" {
			file = k.File
		}
		if said.At != "" {
			how += " in " + said.At
		}
		out = append(out, wayRound{file, k.Line, how, "take that line of level out of " + file})
	}
	return out
}

// loosened are the lines of change that give a setting of r a value that is not
// as strict as the release's, or that nobody can say is.
func (w lockedWays) loosened(r model.Rule) []wayRound {
	var out []wayRound
	for _, c := range w.changed[r.ID] {
		for _, b := range r.Bindings {
			if b.Tool != c.Tool || b.Key != c.Key || b.Severity == model.SeverityOff || b.Value == nil && len(b.Options) == 0 {
				continue
			}
			next := b
			if b.Value != nil {
				next.Value = c.Line.Value
			} else if options, ok := c.Line.Value.(map[string]any); ok {
				next.Options = options
			}
			if _, against := link.Tighten(w.rank(c.Tool), b, next); against == nil {
				continue
			}
			setting := model.Shown(c.Tool) + " " + model.Shown(c.Key)
			same, against := link.Tighten(w.rank(c.Tool), next, b)
			how := "the line of change gives " + setting + " a looser value"
			switch {
			case !w.asked(c.Tool):
				how = model.Shown(c.Tool) + " could not be asked, so the line of change for " + setting + " is not held"
			case same || against != nil:
				how = model.Shown(c.Tool) + " can't say the line of change gives " + setting + " a value as strict, so it is not held"
			}
			out = append(out, wayRound{w.l.PinPath, c.Line.Line, how, "take that line of change out of " + w.l.PinPath})
			break
		}
	}
	return out
}

// weakened are the project's own lines that are weaker than r, recorded ones
// too.
func (w lockedWays) weakened(r model.Rule) []wayRound {
	var lines []ownWeaker
	for k := range w.weaker {
		if k.rule == string(r.ID) || slices.Contains(r.Aliases, model.RuleID(k.rule)) {
			lines = append(lines, k)
		}
	}
	slices.SortFunc(lines, func(a, b ownWeaker) int {
		if c := strings.Compare(a.file, b.file); c != 0 {
			return c
		}
		return a.line - b.line
	})
	out := make([]wayRound, 0, len(lines))
	for _, k := range lines {
		how := k.file + " has a weaker line for it"
		switch {
		case k.without != "":
			// a weaker line of the file for the rule already says why
			if slices.ContainsFunc(lines, func(l ownWeaker) bool { return l.file == k.file && l.without == "" }) {
				continue
			}
			how = k.file + " leaves " + k.without + ", without it"
			if !strings.Contains(k.without, " ") {
				how = k.file + " leaves " + k.without + " without it"
			}
		case k.unsure:
			how = k.file + " has a line for it that may be weaker, so it is not held"
		}
		fix := "take that line out of " + k.file
		if k.without != "" {
			fix = "take out of " + k.file + " what turns the rule off"
		}
		out = append(out, wayRound{k.file, k.line, how, fix})
	}
	return out
}

// waiting is the row of the lock that holds r while what the release holds
// waits. The row's own mark of which of the two is looser is not read, since a
// hand can write it: a row passes only where the plugin ranks what is held at
// least as strict as what waits. Under an id r had before a row holds no value
// in force, and counts where it still has r at report.
func (w lockedWays) waiting(r model.Rule) []wayRound {
	if w.l.Records.Lock == nil {
		return nil
	}
	waits := w.l.Records.Lock.Waits
	levels := project.WaitingLevels(nil, waits, w.today)
	for _, row := range waits {
		if row.Rule != r.ID && (!slices.Contains(r.Aliases, row.Rule) ||
			!slices.ContainsFunc(levels, func(k model.PinLevel) bool { return k.For == model.LevelForRule+string(row.Rule) })) {
			continue
		}
		how := "it waits since " + row.Since
		if held := row.Held; held != nil && held.Severity != model.SeverityOff {
			as := func(s model.LockSetting) model.Binding {
				return model.Binding{Tool: row.Tool, Target: row.Target, Key: row.Key, Severity: s.Severity, Value: s.Value, Options: s.Options}
			}
			rank := w.rank(row.Tool)
			if _, against := link.Tighten(rank, as(row.Waiting), as(*held)); against == nil {
				continue
			}
			setting := model.Shown(row.Tool) + " " + model.Shown(row.Key)
			same, against := link.Tighten(rank, as(*held), as(row.Waiting))
			switch {
			case !w.asked(row.Tool):
				how = model.Shown(row.Tool) + " could not be asked, so what holds " + setting + " while it waits is not held"
			case same || against != nil:
				how = model.Shown(row.Tool) + " can't say what holds " + setting + " while it waits is as strict, so it is not held"
			}
		}
		return []wayRound{{path.Join(w.l.Folder, project.LockPath), 0, how, fmt.Sprintf("type gragas raise %s", r.ID)}}
	}
	return nil
}

// waivedRows are the rules a live row of the exemptions file waives, anywhere
// in the project, each with the latest day of one. A row under an id the rule
// had before is the rule's, under the id current gives it.
func waivedRows(repo fs.FS, today string, current func(string) string) map[model.RuleID]string {
	out := map[model.RuleID]string{}
	if data, err := fs.ReadFile(repo, project.ExemptionsFile); err == nil {
		eachLive(data, today, func(rule, until string, _ *ordered.Map) {
			id := model.RuleID(current(rule))
			out[id] = max(out[id], until)
		})
	}
	return out
}
