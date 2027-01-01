package coreapi

// gragas waive: the plan that adds one skip line to the pin (spec 16.6),
// checked against the release the project's lock names. The line is the team's record of an exception, so it is recorded for any
// rule, a must rule too; gragas never writes the tool's own suppression. It
// prints it, for each tool entry the rule binds, in the words the tool's
// plugin gives (waive.comment), for the person to write.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// Waive is the change that adds the waiver rule asks for to the project
// la names. A request with a field missing or not what
// the waivers file holds is refused as usage, and a rule no id or alias of
// the locked release names is refused, as is a waivers file not in
// gragas's own form when a waiver is to be added; neither reads further. An active
// waiver of the same rule and path is a plan with nothing to do.
func Waive(ctx context.Context, p port.Ports, ask model.ChangeAsk, la LedgerAsk, rule model.WaiveRule) (*Change, *model.Refusal, error) {
	at := la.at(la.PinFile, "waive "+rule.Rule)
	// whether the plan made last changes a placed file
	stale := false
	return ledgerChange(ctx, p, ask, ledgerAsk[model.Pin, model.WaiveRule, project.Waived]{kind: skipLedger(p), at: at, req: rule,
		held: func(l project.Loaded) error { return waiveNested(p, l, ask, rule) }}, ledgerWrite[project.Waived]{
		plan: func(ctx context.Context, w ledgerRead[project.Waived], command string, mask func(string) string) (model.Plan, error) {
			// a pin --apply would not write is refused here, with no apply line
			if !w.got.Already {
				if _, err := project.AddSkip(w.data, w.got.Skip); err != nil {
					return model.Plan{}, pinRefused(err)
				}
			}
			var byFolder map[string]project.Said
			var still []model.Section
			stale = false
			if !w.got.Already {
				byFolder, still, stale = ownStillWins(ctx, p, la, w.got, mask)
			}
			lines, err := suppressionLines(ctx, p.Plugins, w.root, w.got, byFolder, mask)
			if err != nil {
				return model.Plan{}, err
			}
			out := planWaive(w, lines, command, mask)
			out.Sections = append(out.Sections, still...)
			if stale {
				out.Sections = append(out.Sections, model.Section{Title: "what you do next", Lines: []string{"once this is applied: " + presetApplyLine + ", which writes the placed files again"}})
			}
			return out, nil
		},
		render:    func(was []byte, g project.Waived) ([]byte, error) { return project.AddSkip(was, g.Skip) },
		unchanged: standingWithNoEnd,
		next: func() string {
			if stale {
				return presetApplyLine
			}
			return ""
		},
		closing: func(g project.Waived, say func(string) string) string {
			return "a skip of " + say(g.Skip.Rule) + " is written in the pin"
		},
	})
}

// standingWithNoEnd is what a waive with nothing to write says of a standing
// line that has no until, so that its own expiry is not read as recorded.
func standingWithNoEnd(w ledgerRead[project.Waived], mask func(string) string) string {
	x := w.got.Skip
	if !w.got.Already || x.Until != "" {
		return ""
	}
	return "the skip of " + mask(x.Rule) + " on line " + strconv.Itoa(x.Line) + " of " + mask(w.file) +
		" has no end, so it covers this until the line is changed; nothing was written"
}

// waiveNested refuses a waiver of a path that only a nested project holds, as
// no check of this project reads it, with the line that records it from there.
func waiveNested(p port.Ports, l project.Loaded, ask model.ChangeAsk, req model.WaiveRule) error {
	n := project.NestedAbove(p.Tree, p.FileNames, l, path.Join(l.Folder, req.Path))
	if len(n.Projects) == 0 {
		return nil
	}
	folder := n.Projects[len(n.Projects)-1]
	full := path.Join(l.Folder, req.Path)
	// the nested project's own folder is every file of it
	inner := strings.TrimPrefix(strings.TrimPrefix(full, folder), "/")
	if inner == "" {
		inner = "."
	}
	argv := []string{"gragas", "waive", req.Rule, "--path", inner, "--reason", req.Reason,
		"--waiver-owner", req.Owner, "--expiry", req.Expiry}
	in, err := maskNested(p.Owned, ask.NamesFile, &project.InNested{Path: full, Folder: folder, Line: argv})
	if err != nil {
		return err
	}
	way := advise("run gragas waive in " + in.Folder)
	if ask.Line != nil {
		if typed, err := ask.Line(in.Line); err == nil {
			way = toType(typed)
		}
	}
	return &ledgerStop{msg: in.Error(), wayOn: way, cause: in}
}

// planWaive is the plan of w for command, with the suppression lines: nothing
// to do when a skip covers the rule and the path already, and otherwise the one
// line added. The delta names the rule, never the path: a path names the
// project's files, and the delta is what the journal keeps (S13). Each word of
// the sections is shown as mask has it.
func planWaive(w ledgerRead[project.Waived], suppression []project.Said, command string, mask func(string) string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{w.input()}}
	if w.got.Already {
		return out
	}
	x := w.got.Skip
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "skip:" + x.Rule, Field: "rule", After: x.Rule}}}
	path := "."
	if len(x.In) > 0 {
		path = x.In[0]
	}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section {
		changes := []string{
			"skip: " + say(x.Rule) + " waived for " + saidBy("/", path, say),
			"owner " + say(x.Owner) + ", until " + x.Until,
		}
		if n := w.got.Standing; n > 0 {
			changes = append(changes, "line "+strconv.Itoa(n)+" of the pin has no end and already leaves out the rule's findings here: this one is for a finding about this path itself")
		}
		return []model.Section{
			{Title: "what changes", Lines: changes},
			{Title: "reason", Lines: []string{say(x.Reason)}},
			{Title: "suppression", Lines: eachSaid(suppression, say)},
			{Title: "what is written where", Lines: []string{ofFile("", w.file, ": one skip added")(say)}},
		}
	})
	return out
}

// suppressionLines are the lines the plan of g prints under suppression: for
// each tool entry the waived rule binds, once, the tool's own suppression
// comment as its plugin on this host gives it, with the entry and the
// waiver's id filled in. The comment is a plugin's answer, so it is printed
// through plugin.Shown and never written or run: gragas edits no file of the
// project but the pin. byFolder holds, by tool, what is said over its
// comments of a waived folder. A tool whose plugin gives no comment, or with
// no plugin on this host, or a key that would end the comment, is a line that
// says to write the suppression by hand. A plugin that cannot be opened ends
// the plan, as for every command that reads one. Which lines there are is told
// from the words as they are, never from how a screen says them.
func suppressionLines(ctx context.Context, plugins port.Plugins, root model.Root, g project.Waived, byFolder map[string]project.Said, mask func(string) string) ([]project.Said, error) {
	x := g.Skip
	if len(g.Bindings) == 0 {
		return []project.Said{func(say func(string) string) string {
			return say(x.Rule) + " binds no tool entry, so there is no suppression to write; cite " + say(x.Rule) + " where the exception is"
		}}, nil
	}
	by, _, err := choosePlugins(ctx, plugins, root, nil)
	if err != nil {
		return nil, fmt.Errorf("the plugins of this host could not be read for the suppression: %w", err)
	}
	var out []project.Said
	var lines []string
	seen, toldFolder := map[[2]string]bool{}, map[string]bool{}
	for _, b := range g.Bindings {
		if seen[[2]string{b.Tool, b.Key}] {
			continue
		}
		seen[[2]string{b.Tool, b.Key}] = true
		if said, ok := byFolder[b.Tool]; ok && !toldFolder[b.Tool] {
			toldFolder[b.Tool] = true
			out = append(out, said)
		}
		said, lerr := suppressionLine(by, b, x.Rule, mask)
		if lerr != nil {
			return nil, errors.Join(lerr, closePresetPlugins(by))
		}
		if line := said(asIs); !slices.Contains(lines, line) {
			out, lines = append(out, said), append(lines, line)
		}
	}
	return out, closePresetPlugins(by)
}

// suppressionLine is the one line for the binding b of the waiver id. A comment
// that holds a listed name is not given: a person would paste the mask. The
// error of one that cannot be filled in is said as mask has it.
func suppressionLine(by map[string]port.Plugin, b model.Binding, id string, mask func(string) string) (project.Said, error) {
	tool := func(say func(string) string) string { return modelplugin.Shown(say(b.Tool)) }
	byHand := func(why string) project.Said {
		return func(say func(string) string) string {
			return tool(say) + ": write its own suppression of " + modelplugin.Shown(say(b.Key)) + " by hand, citing " + say(id) + ", so a reader finds the skip (" + why + ")"
		}
	}
	pl, ok := by[b.Tool]
	if !ok {
		return func(say func(string) string) string { return byHand("no plugin on this host for " + tool(say))(say) }, nil
	}
	w := pl.Manifest().Waive
	if w == nil {
		return byHand("its plugin gives no suppression comment"), nil
	}
	rule := b.Key
	if sep := w.NameSeparator; sep != nil && *sep != "" {
		if i := strings.LastIndex(rule, *sep); i > 0 {
			rule = rule[:i]
		}
	}
	text, err := modelplugin.Fill(w.Comment, map[string]string{modelplugin.HoleEntry: b.Key, modelplugin.HoleRule: rule, modelplugin.HoleWaiver: id})
	if err != nil {
		why := saidSentence(err.Error(), mask)
		if saidSentence(w.Comment, mask) != w.Comment {
			why = "it cannot be filled in, and it holds a name on the names list and is not given"
		}
		return nil, &maskedError{err: err, text: "the suppression comment of " + tool(mask) + ": " + why}
	}
	// the marks that close a comment in some language before its line does
	for _, end := range []string{"*/", "-->", "-}", "*)", "#}"} {
		if n := strings.Count(w.Comment, end); n > 0 && strings.Count(text, end) > n {
			return byHand("its key holds the end of the tool's comment"), nil
		}
	}
	return func(say func(string) string) string {
		if say(text) != text {
			return byHand("the tool's comment holds a name on the names list and is not given")(say)
		}
		return tool(say) + ": " + modelplugin.Shown(text)
	}, nil
}
