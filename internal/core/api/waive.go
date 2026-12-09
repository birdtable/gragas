package coreapi

// gragas waive: the plan that adds one waiver to the project's waivers file
// (spec 16.6), checked against the release the project's lock names. The
// waiver is the team's record of an exception, so it is recorded for any
// rule, a must rule too; gragas never writes the tool's own suppression.

import (
	"context"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// WaiveAsk is what a waive is asked: the project found from Start, its pin at
// PinFile, read through Project, and the waiver Rule asks for.
type WaiveAsk struct {
	Start, PinFile string
	Project        ProjectAsk
	Rule           model.WaiveRule
}

// waiving is one reading of the project for a waive: the waivers file as it
// was read and what the request makes of it.
type waiving struct {
	ledgerFile
	got project.Waived
}

// Waive is the change that adds the waiver wa.Rule asks for to the project
// wa names. A request with a field missing or not what
// the waivers file holds is refused as usage, and a rule no id or alias of
// the locked release names is refused, as is a waivers file not in
// gragas's own form when a waiver is to be added; neither reads further. An active
// waiver of the same rule and path is a plan with nothing to do.
func Waive(ctx context.Context, p port.Ports, ask model.ChangeAsk, wa WaiveAsk) (*Change, *model.Refusal, error) {
	return ledgerChange(ctx, p, ask, ledgerWrite[waiving]{
		read:   func(ctx context.Context) (waiving, error) { return readWaiving(ctx, p, ask, wa) },
		plan:   func(w waiving) model.Plan { return w.plan(ask.Command) },
		render: func(w waiving) []byte { return project.RenderWaivers(w.got.Next) },
		closing: func(w waiving) string {
			return "waiver " + w.got.Waiver.ID + " is recorded for " + w.got.Waiver.Rule
		},
	})
}

// readWaiving reads what the waive wa asks plans against: the project at its
// lock, the rules of the release the lock names and the waivers file as the
// tree holds it. A waivers file that does not parse is not ready, as for every
// command that reads it; an absent one holds no waivers.
func readWaiving(ctx context.Context, p port.Ports, ask model.ChangeAsk, wa WaiveAsk) (waiving, error) {
	req := wa.Rule
	r, got, err := readLedger(ctx, p, ask, ledgerAsk[model.Waivers, project.Waived]{
		start: wa.Start, pinFile: wa.PinFile, pask: wa.Project, name: wa.Project.Files.Waivers, what: "waivers",
		label:  "waive " + req.Rule,
		fields: func(today string) error { return project.WaiveFields(req, today) },
		parse:  project.ParseWaivers,
		apply: func(have model.Waivers, rules []model.Rule, today, who string) (project.Waived, error) {
			return project.Waive(have, req, rules, today, who)
		},
		already: func(g project.Waived) bool { return g.Already },
		inForm:  project.WaiversInForm,
	})
	return waiving{ledgerFile: r, got: got}, err
}

// plan is the plan of w: nothing to do when an active waiver covers the rule
// and the path already, and otherwise the one waiver added. The delta names
// the waiver by its id and rule, never its path: a path names the project's
// files, and the delta is what the journal keeps (S13).
func (w waiving) plan(command string) model.Plan {
	out := model.Plan{Command: command, Inputs: []model.Input{w.input()}}
	if w.got.Already {
		return out
	}
	x := w.got.Waiver
	out.Delta = model.Delta{Changes: []model.Change{{Entity: "waiver:" + x.ID, Field: "rule", After: x.Rule}}}
	lines := []string{
		"waiver " + x.ID + ": " + x.Rule + " waived for " + x.Path,
		"kind " + string(x.Kind) + ", owner " + x.Owner + ", expires " + x.Expiry,
	}
	if x.Ticket != "" {
		lines = append(lines, "ticket "+x.Ticket)
	}
	lines = append(lines, "created by "+x.Created.By+" on "+x.Created.On)
	where := w.file + ": one waiver added"
	if !w.exists {
		where = w.file + ": made, with one waiver"
	}
	out.Sections = []model.Section{
		{Title: "what changes", Lines: lines},
		{Title: "reason", Lines: []string{x.Reason}},
		{Title: "suppression", Lines: []string{
			"no plugin of this release gives the text of its tool's suppression yet, so none is printed",
			"write the tool's own suppression for " + x.Path + " by hand, citing " + x.ID + ", so a reader finds the waiver",
		}},
		{Title: "what is written where", Lines: []string{where}},
	}
	return out
}
