package coreapi

import (
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// heldChecks holds the project's checks file to the tree (project.JudgeHeld)
// and runs none of the commands it names: a row for each entry, a finding for
// each that holds nothing, and a row of NotChecked for each rule outside the
// project's parts. A project with no checks file gets none of them.
func heldChecks(tree port.Tree, l project.Loaded, ask ProjectAsk, book model.Book, units []unit, out model.ProjectCheck) model.ProjectCheck {
	if l.Records.Checks == nil {
		return out
	}
	file := path.Join(l.Folder, ask.Files.Checks)
	read := func(name string) ([]byte, error) { return tree.Read(l.Root, name) }
	seat := heldSeat(book, units, ask.Readers)
	out.ProjectChecks = []model.HeldRow{}
	outside := map[string]bool{}
	for _, h := range l.Records.Checks.Checks {
		// one entry at a time, so each row has its own state
		v := project.JudgeHeld(read, []model.HeldCheck{h}, seat)
		row := model.HeldRow{Rule: h.Rule, Command: h.Command, File: h.Wired.File, Name: h.Wired.Name, State: model.HeldIsWired}
		switch {
		case len(v.Faults) > 0:
			row.State, row.Why = model.HeldIsMissing, v.Faults[0].Msg
			out.Findings = append(out.Findings, gateFinding(model.GateProjectCheckMissing, h.Rule, file, 0,
				h.Rule+" is not held by the project's own check: "+row.Why, "write what the entry names, or take the entry out of "+file))
		case len(v.Outside) > 0:
			row.State = model.HeldIsOutside
			if !outside[h.Rule] {
				outside[h.Rule] = true
				out.NotChecked = append(out.NotChecked, model.NotChecked{Msg: file + " names " + h.Rule + ", which is not in play in this project, so its check was not looked for"})
			}
		case len(v.NoEffect) > 0:
			row.State = model.HeldIsNoEffect
		}
		out.ProjectChecks = append(out.ProjectChecks, row)
	}
	return out
}

// heldSeat says where a rule stands in the project, for the checks file.
func heldSeat(book model.Book, units []unit, readers Readers) func(string) project.Seat {
	sources := sourcesOf(readers.Rows)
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
			return u.scope.Applies(r, u.dir, folderGlob).Verdict == project.InScope
		})
		return project.Seat{Outside: !judged, ByTool: heldByTool(r, sources, readers.Refused != "")}
	}
}

// heldByTool is whether gragas reads a binding that holds r: a key it computes
// itself, or one a reader takes. With the readers refused, any binding counts,
// so a check of the project's never stands in for one.
func heldByTool(r model.Rule, sources []audit.Source, refused bool) bool {
	computed := slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
		return b.Rung == 0 && b.Tool == audit.Program && audit.Computed(b.Key) && b.Severity != model.SeverityOff
	})
	return computed || slices.ContainsFunc(configBindings(r), func(b audit.Binding) bool {
		return !b.Off && (refused || slices.ContainsFunc(sources, func(s audit.Source) bool { return s.Takes(b) }))
	})
}
