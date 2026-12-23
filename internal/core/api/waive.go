package coreapi

// gragas waive: the plan that adds one waiver to the project's waivers file
// (spec 16.6), checked against the release the project's lock names. The
// waiver is the team's record of an exception, so it is recorded for any
// rule, a must rule too; gragas never writes the tool's own suppression. It
// prints it, for each tool entry the rule binds, in the words the tool's
// plugin gives (waive.comment), for the person to write.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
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
	at := la.at(la.Project.Files.Waivers, "waive "+rule.Rule)
	return ledgerChange(ctx, p, ask, ledgerAsk[model.Waivers, model.WaiveRule, project.Waived]{kind: waiversLedger(), at: at, req: rule,
		held: func(l project.Loaded) error { return waiveNested(p, l, ask, rule) }}, ledgerWrite[project.Waived]{
		plan: func(ctx context.Context, w ledgerRead[project.Waived], command string, mask func(string) string) (model.Plan, error) {
			lines, err := suppressionLines(ctx, p.Plugins, w.root, w.got, mask)
			if err != nil {
				return model.Plan{}, err
			}
			return planWaive(w, lines, command, mask), nil
		},
		render: func(g project.Waived) ([]byte, error) { return project.RenderWaivers(g.Next) },
		closing: func(g project.Waived, say func(string) string) string {
			return "waiver " + say(g.Waiver.ID) + " is recorded for " + say(g.Waiver.Rule)
		},
	})
}

// waiveNested refuses a waiver of a path that only a nested project holds, as
// no check of this project reads it, with the line that records it from there.
// A pattern is judged by the folders before its first wildcard, so one that
// can match on both sides of a nested project's folder holds here.
func waiveNested(p port.Ports, l project.Loaded, ask model.ChangeAsk, req model.WaiveRule) error {
	steps := strings.Split(req.Path, "/")
	literal := slices.IndexFunc(steps, func(s string) bool { return strings.ContainsAny(s, "*?[{") })
	if literal < 0 {
		literal = len(steps)
	}
	n := project.NestedAbove(p.Tree, p.FileNames, l, path.Join(l.Folder, path.Join(steps[:literal]...)))
	if len(n.Projects) == 0 {
		return nil
	}
	folder := n.Projects[len(n.Projects)-1]
	full := path.Join(l.Folder, req.Path)
	// the nested project's own folder is every file of it
	inner := strings.TrimPrefix(strings.TrimPrefix(full, folder), "/")
	if inner == "" {
		inner = "**"
	}
	argv := []string{"gragas", "waive", req.Rule, "--path", inner, "--reason", req.Reason,
		"--waiver-kind", string(req.Kind), "--waiver-owner", req.Owner, "--expiry", req.Expiry}
	if req.Ticket != "" {
		argv = append(argv, "--ticket", req.Ticket)
	}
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

// planWaive is the plan of w for command, with the suppression lines: nothing to do when an active
// waiver covers the rule and the path already, and otherwise the one waiver
// added. The delta names the waiver by its id and rule, never its path: a
// path names the project's files, and the delta is what the journal keeps
// (S13). Each word of the sections is shown as mask has it.
func planWaive(w ledgerRead[project.Waived], suppression []project.Said, command string, mask func(string) string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{w.input()}}
	if w.got.Already {
		return out
	}
	x := w.got.Waiver
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "waiver:" + x.ID, Field: "rule", After: x.Rule}}}
	where := ofFile("", w.file, ": one waiver added")
	if !w.exists {
		where = ofFile("", w.file, ": made, with one waiver")
	}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section {
		lines := []string{
			"waiver " + say(x.ID) + ": " + say(x.Rule) + " waived for " + saidBy("/", x.Path, say),
			"kind " + string(x.Kind) + ", owner " + say(x.Owner) + ", expires " + x.Expiry,
		}
		if x.Ticket != "" {
			lines = append(lines, "ticket "+say(x.Ticket))
		}
		return []model.Section{
			{Title: "what changes", Lines: append(lines, "created by "+say(x.Created.By)+" on "+x.Created.On)},
			{Title: "reason", Lines: []string{say(x.Reason)}},
			{Title: "suppression", Lines: eachSaid(suppression, say)},
			{Title: "what is written where", Lines: []string{where(say)}},
		}
	})
	return out
}

// suppressionLines are the lines the plan of g prints under suppression: for
// each tool entry the waived rule binds, once, the tool's own suppression
// comment as its plugin on this host gives it, with the entry and the
// waiver's id filled in. The comment is a plugin's answer, so it is printed
// through plugin.Shown and never written or run: gragas edits no file of the
// project but the waivers file. A tool whose plugin gives no comment, or with
// no plugin on this host, or a key that would end the comment, is a line that
// says to write the suppression by hand. A plugin that cannot be opened ends
// the plan, as for every command that reads one. Which lines there are is told
// from the words as they are, never from how a screen says them.
func suppressionLines(ctx context.Context, plugins port.Plugins, root model.Root, g project.Waived, mask func(string) string) ([]project.Said, error) {
	x := g.Waiver
	if len(g.Bindings) == 0 {
		return []project.Said{func(say func(string) string) string {
			return say(x.Rule) + " binds no tool entry, so there is no suppression to write; cite " + say(x.ID) + " where the exception is"
		}}, nil
	}
	by, _, err := choosePlugins(ctx, plugins, root, nil)
	if err != nil {
		return nil, fmt.Errorf("the plugins of this host could not be read for the suppression: %w", err)
	}
	var out []project.Said
	var lines []string
	seen := map[[2]string]bool{}
	for _, b := range g.Bindings {
		if seen[[2]string{b.Tool, b.Key}] {
			continue
		}
		seen[[2]string{b.Tool, b.Key}] = true
		said, lerr := suppressionLine(by, b, x.ID, mask)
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
			return tool(say) + ": write its own suppression of " + modelplugin.Shown(say(b.Key)) + " by hand, citing " + say(id) + ", so a reader finds the waiver (" + why + ")"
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
