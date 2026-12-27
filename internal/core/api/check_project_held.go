package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldChecks adds to a check the rows of the project's checks file, a finding
// for each that holds nothing, and a row of NotChecked for each rule outside
// the project's parts; seat (heldSeat) says where each rule stands. A project
// with no checks file gets none of them.
func heldChecks(tree port.Tree, l project.Loaded, ask ProjectAsk, seat func(string) project.Seat, names *format.Names, out model.ProjectCheck) model.ProjectCheck {
	if ask.Readers.Words.Missing() != "" {
		return out
	}
	rows, outside := ownCheckRows(ask.Readers.Words.read, tree, l, seat, names)
	out.ProjectChecks = rows
	file := path.Join(l.Folder, ask.Files.Checks)
	for _, r := range rows {
		if r.State == model.HeldIsMissing {
			out.Findings = append(out.Findings, ruleFinding(r.Rule, gateFinding(model.GateProjectCheckMissing, r.Rule, file, 0,
				r.Rule+" is not held by the project's own check: "+r.Why, "write what the entry names; taking the entry out of "+file+" is a finding while the rule is in force")))
		}
	}
	for _, id := range outside {
		out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: file + " names " + id + ", which is not in play in this project, so its check was not looked for"})
	}
	return out
}

// ownCheckRows holds the project's checks file, as the records hold it, to the
// tree (project.JudgeHeld) and runs none of the commands it names: the one
// verdict check, status and explain tell. It answers a row for each entry, nil
// for a project with no checks file, and the rules named that are not in play.
// What either says of the file is masked by names and then escaped.
func ownCheckRows(words project.Words, tree port.Tree, l project.Loaded, seat func(string) project.Seat, names *format.Names) ([]model.HeldRow, []string) {
	if l.Records.Checks == nil {
		return nil, nil
	}
	read := func(name string) ([]byte, error) { return tree.Read(l.Root, name) }
	rows := []model.HeldRow{}
	var outside []string
	for _, h := range l.Records.Checks.Checks {
		// one entry at a time, so each row has its own state
		v := words.JudgeHeld(read, []model.HeldCheck{h}, seat)
		row := model.HeldRow{Rule: h.Rule, Command: h.Command, File: h.Wired.File, Name: h.Wired.Name, State: model.HeldIsWired}
		for _, word := range []*string{&row.Rule, &row.Command, &row.File, &row.Name} {
			if holdsLoginWord(*word) {
				*word = loginNotShown
			}
			*word = heldShown(names, *word)
		}
		switch {
		case len(v.Faults) > 0:
			// why quotes the words escaped, where a name is not found again
			row.State, row.Why = model.HeldIsMissing, whyShown(names, v.Faults[0].Msg, h.Rule, h.Command, h.Wired.File, h.Wired.Name)
		case len(v.Outside) > 0:
			row.State = model.HeldIsOutside
			if !slices.Contains(outside, row.Rule) {
				outside = append(outside, row.Rule)
			}
		case len(v.NoEffect) > 0:
			row.State = model.HeldIsNoEffect
		default:
			row.WordAlone = h.Recorded == nil && seat(h.Rule).Recorded
		}
		rows = append(rows, row)
	}
	return rows, outside
}

// loginNotShown stands where words may hold a login.
const loginNotShown = "(not shown: it may hold a login)"

// heldShown is a word of the checks file as a person is told it. The list goes
// over the raw word: once escaped, a name joins the escape before it.
func heldShown(names *format.Names, word string) string {
	return model.Shown(textSaid(names, word))
}

// heldIn is ownCheckRows for a command that has not walked the project's units.
// A names list that cannot be read hides every word of the file; a rule stays
// only where the book holds it, as a rule of the file can be any text.
func heldIn(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, book model.Book) ([]model.HeldRow, error) {
	if l.Records.Checks == nil {
		return nil, nil
	}
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return nil, fmt.Errorf("open the project to read: %w", err)
	}
	units, _, _, err := projectUnits(ctx, p, repo, l, ask, project.ImplicationsOf(book.Vocabulary))
	if err != nil {
		return nil, projectNotReady(err)
	}
	names, _, unread := readBookNames(p.Owned, ask.NamesFile)
	// A plugin that does not open names no tool here, and check says why.
	var by pluginTools
	by.book, by.show = book, func(s string) string { return s }
	plugged, _, _ := by.add(ctx, p.Tree, ask.Plugins, nil, scopeBook(book, units).all, sourcesOf(ask.Readers.Rows))
	rows, _ := ownCheckRows(ask.Readers.Words.read, p.Tree, l, heldSeat(book, units, ask, ask.Tiers.holdsIn(repo), l.Records.Layout, plugged...), names)
	if unread != nil {
		for i := range rows {
			rule := rows[i].Rule
			if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return string(r.ID) == rule }) {
				rule = format.MaskedName
			}
			rows[i] = model.HeldRow{Rule: rule, Command: format.MaskedName, File: format.MaskedName, State: rows[i].State, WordAlone: rows[i].WordAlone}
		}
	}
	return rows, nil
}

// addHeld says of each rule in out what the project's checks file says of it,
// in the verdict check tells (ownCheckRows). The book is read only for a project
// with a checks file.
func (r *projectRead) addHeld(ctx context.Context, out *model.ProjectExplained) error {
	if r.l.Records.Checks == nil || out.Subject == model.SubjectEntry {
		return nil
	}
	book, err := r.book()
	if err != nil {
		return err
	}
	rows, err := heldIn(ctx, r.p, r.l, r.ask, book)
	if err != nil {
		return err
	}
	if out.Says != nil {
		out.Says.ProjectChecks = model.ChecksOf(rows, string(out.Says.Rule))
	}
	for i := range out.Rules {
		out.Rules[i].ProjectChecks = model.ChecksOf(rows, string(out.Rules[i].Rule))
	}
	return nil
}

// heldSeat says where a rule stands in the project, for the checks file. byTiers is the rules the tier contract holds.
func heldSeat(book model.Book, units []unit, ask ProjectAsk, byTiers func(string) bool, own *model.ProjectLayout, plugged ...audit.Source) func(string) project.Seat {
	readers := ask.Readers
	sources := append(sourcesOf(readers.Rows), plugged...)
	return func(id string) project.Seat {
		i := slices.IndexFunc(book.Rules, func(r model.Rule) bool { return string(r.ID) == id })
		switch {
		case i < 0:
			return project.Seat{Gone: "the rulebook the pin names has no rule " + id}
		case book.Rules[i].Status == model.Retired:
			return project.Seat{Gone: id + " is retired"}
		}
		r := book.Rules[i]
		judged := (r.Status == model.Active || r.Status == model.Trial) && slices.ContainsFunc(units, func(u unit) bool {
			return u.scope.Applies(r).Verdict == project.InScope
		})
		return project.Seat{Outside: !judged, ByTool: byTiers(id) || heldByTool(r, sources, readers.Refused != "", own),
			Recorded: slices.ContainsFunc(r.Bindings, recordedBinding)}
	}
}

// heldByTool is whether gragas reads a binding that holds r: a key it computes
// itself, or one a reader takes. With the readers refused, any binding counts,
// so a check of the project's never stands in for one.
func heldByTool(r model.Rule, sources []audit.Source, refused bool, own *model.ProjectLayout) bool {
	computed := slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
		return b.Rung == 0 && b.Tool == audit.Program && audit.Computed(b.Key) && b.Severity != model.SeverityOff &&
			(b.Key != audit.KeyLayout || hasSet(string(r.ID), b, own))
	})
	return computed || slices.ContainsFunc(configBindings(r), func(b audit.Binding) bool {
		return !b.Off && (refused || audit.ByContract(b) || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Takes(b) }))
	})
}
