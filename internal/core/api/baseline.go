package coreapi

// gragas baseline: the findings a project had when a person said yes, counted
// by tool, rule and file and kept in .gragas/baseline.jsonl (spec 16.7). The
// counts are of a report the project's own linter run wrote, read through the
// tool's plugin: gragas runs no linter, and writes no linter's own baseline
// file (S60). A count only goes down, unless a flag and a yes let it up.

import (
	"context"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const (
	// maxReport is the most of a linter's report gragas reads, so that it and
	// the rules sent with it fit in one request.
	maxReport = 16 << 20
	// maxShownRows is how many rows one section of a plan shows.
	maxShownRows = 500
	// maxShownUnknown is how many names of a tool's own rules are shown.
	maxShownUnknown = 50
	// unreadReport is what cannot be done without a plugin that reads reports.
	unreadReport = "its report cannot be read"
	// makeSmaller is how a record loses the findings that were fixed.
	makeSmaller = "gragas baseline <report> --apply makes the record smaller"
	// WayOutCommand is how a rule gets its way out.
	WayOutCommand = "gragas baseline <report> --findings-owner <who> --ticket <owner/repo#N> --zero-by <day or stage>"
)

// reportRead is one reading of a report against the record.
type reportRead struct {
	ledgerFile
	ref     model.PluginRef
	tool    string
	have    []model.BaselineRow
	counted project.Counted
	found   []model.BaselineRow
	bugs    map[string]bool
	// record is the whole file, its lines of the other kinds too
	record  project.WeakerRecord
	unknown []string
	own     *plugin.WiringBaseline
	// given is how many rules a yes would give a way out.
	given int
	// after is the record a yes would leave.
	after []byte
}

// Baseline is the change that records the counts of the report count names in
// the project la names, or makes the record smaller. A report that holds more
// than the record is refused, unless count lets it in.
func Baseline(ctx context.Context, p port.Ports, ask model.ChangeAsk, la LedgerAsk, count model.CountReport) (*Change, *model.Refusal, error) {
	mask, err := planWords(p.Owned, la.Project.NamesFile)
	if err != nil {
		return nil, nil, err
	}
	read := func(ctx context.Context) (reportRead, error) {
		if _, err := recorded(ask.Who); err != nil {
			return reportRead{}, err
		}
		r, err := readReport(ctx, p, la, count, mask)
		if err != nil {
			return r, err
		}
		if len(r.counted.Grown) > 0 {
			return r, grownRefused(r, mask)
		}
		// recordable weighed the report's counts alone, not the record whole
		if err := r.waysOut(count, mask); err != nil {
			return r, err
		}
		if r.after, err = r.next(); err != nil {
			return r, &ledgerStop{msg: "nothing is written: " + shownBy(mask)(err.Error()),
				wayOn: advise("make the record smaller: take out lines it no longer needs"), cause: err}
		}
		return r, nil
	}
	first, err := read(ctx)
	if r, refused, err := ledgerRefusal(err); refused || err != nil {
		return nil, r, err
	}
	var cur reportRead
	spec := Spec{
		Command: ask.Command, Applies: ask.Applies, Engine: ask.Engine, Run: ask.Run, Line: ask.Line,
		Scope: []string{first.file},
		Plan: func(ctx context.Context) (model.Plan, error) {
			r, err := read(ctx)
			if err != nil {
				return model.Plan{}, err
			}
			cur = r
			return planBaseline(r, ask.Command, mask), nil
		},
		Render: func(d model.Delta) ([]model.Target, error) {
			if len(d.Changes) == 0 {
				return nil, nil
			}
			t := model.Target{Path: cur.file, Data: cur.after}
			if cur.exists {
				t.Before = apply.DigestBytes(cur.data)
			}
			return []model.Target{t}, nil
		},
	}
	ch := NewChange(p, first.root, spec)
	ch.closing = func() (string, string) {
		return "recorded " + totalOf(cur.found) + " in " + saidBy("/", cur.file, mask), ""
	}
	return ch, nil, nil
}

// CheckBaseline is what the report count names holds against the record, with
// nothing written: the plan that says it, and how the two differ, "" where they
// do not. A report with fewer differs too: the room a record has left is taken
// by new findings without a word.
func CheckBaseline(ctx context.Context, p port.Ports, command string, la LedgerAsk, count model.CountReport) (model.Plan, string, *model.Refusal, error) {
	mask, err := planWords(p.Owned, la.Project.NamesFile)
	if err != nil {
		return model.Plan{}, "", nil, err
	}
	r, err := readReport(ctx, p, la, count, mask)
	if refusal, refused, err := ledgerRefusal(err); refused || err != nil {
		return model.Plan{}, "", refusal, err
	}
	// a tool never recorded is not one recorded with no findings, which a
	// pass would leave unsaid
	if !r.recorded() {
		refusal, _, err := ledgerRefusal(&ledgerStop{msg: "the record holds no findings of " + shownBy(mask)(r.tool) + " yet, so there is nothing to hold the report against",
			wayOn: toType("gragas baseline <report> --apply")})
		return model.Plan{}, "", refusal, err
	}
	// with no flag, and as though there were a record, so nothing is let in
	got := project.CountReport(r.have, r.found, r.tool, project.Recording{})
	out := model.Plan{Command: command, Inputs: []model.Input{r.input()}}
	out.Sections = inBothForms(mask, func(say func(string) string) []model.Section { return checkedSections(r, got, say) })
	differs := ""
	switch {
	case len(got.Grown) > 0:
		differs = "the report holds more findings than recorded"
	case got.Fewer > 0:
		differs = "the report holds fewer findings than recorded: " + makeSmaller
	}
	return out, differs, nil, nil
}
