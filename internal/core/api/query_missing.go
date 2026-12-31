package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// judged is out, the answer of q over f, with what the project's tags leave
// open. Where a project declares no tag of a dimension that asks for one, or a
// rule's answer turns on a kind no tag gives, which rules apply is not known: a
// query that reads the tags is refused, with no rows, where the rulebook says
// so of the dimension, and else answered with the number of rules that could
// not be decided. One that runs without the tags of packages and files is
// answered as it is.
func judged(ctx context.Context, s port.Store, f loadedFacts, q model.QueryAsk, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	open, err := openRules(ctx, f, askedPackages(f, files))
	if err != nil || len(f.missing) == 0 && len(open) == 0 {
		return out, err
	}
	reads, err := readsTags(ctx, s, q, files)
	if err != nil || !reads {
		return out, err
	}
	return leftOpen(ctx, f, open, out)
}

// judgedFiles is judged for the rules of some files, which always read the
// tags: it asks about the packages that hold those files alone.
func judgedFiles(ctx context.Context, f loadedFacts, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	holding := project.Holding(f.pkgs, files)
	declarers := project.Declarers(f.pkgs, holding)
	f.missing = slices.DeleteFunc(slices.Clone(f.missing), func(m model.MissingTag) bool { return !slices.Contains(declarers, m.Package) })
	open, err := openRules(ctx, f, holding)
	if err != nil || len(f.missing) == 0 && len(open) == 0 {
		return out, err
	}
	return leftOpen(ctx, f, open, out)
}

// askedPackages are the packages a query asks about: those that hold files, or
// every package when there is none, since a query need not read the paths it is
// asked about.
func askedPackages(f loadedFacts, files []string) []string {
	if len(files) > 0 {
		return project.Holding(f.pkgs, files)
	}
	var out []string
	for _, p := range f.pkgs {
		out = append(out, p.Path)
	}
	return out
}

// undecidedQuery is the rules in force that rule_answers leaves undecided in
// one of $packages.
const undecidedQuery = `SELECT DISTINCT a.rule_id FROM rule_answers a JOIN packages p USING (package_id)
  WHERE a.verdict = '` + project.AnswerUndecided + `' AND list_contains($packages, p.path)
  AND a.rule_id IN (SELECT rule_id FROM rules_in_force) ORDER BY a.rule_id`

// openRules are the rules in force that are undecided in one of packages.
func openRules(ctx context.Context, f loadedFacts, packages []string) ([]string, error) {
	if len(packages) == 0 {
		return nil, nil
	}
	got, err := f.rb.Select(ctx, undecidedQuery, port.Named{Name: "packages", Value: packages})
	if err != nil {
		return nil, fmt.Errorf("count the rules that could not be decided: %w", err)
	}
	var out []string
	for _, r := range got.Rows {
		out = append(out, cell[string](r[0]))
	}
	return out, nil
}

// leftOpen is out with what the dimensions of f.missing and the undecided rules
// of open leave open. A rule is undecided for want of a kind, so the kind is
// said whatever the rulebook makes of its absence.
func leftOpen(ctx context.Context, f loadedFacts, open []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	if len(open) > 0 && !slices.ContainsFunc(f.missing, func(m model.MissingTag) bool { return m.Dimension == model.KindDimension }) {
		f.missing = append(slices.Clone(f.missing), model.MissingTag{Dimension: model.KindDimension, Warns: true})
	}
	var err error
	if out.Undeclared, err = undeclared(ctx, f); err != nil {
		return out, err
	}
	if out.Refused = undeclaredRefusal(out.Undeclared); out.Refused != "" {
		out.Rows = model.StoreRows{}
		return out, nil
	}
	out.Undecided = len(open)
	return out, nil
}

// readsTags says whether q reads what packages and files are tagged with: it
// does not when it runs in a store that has the rulebook's tables, packages and
// files, with no row in any, and neither the tags nor a view over them. The
// store has no way to bind a statement without running it, so it is run, under
// the limits every query has. Whatever stops it there counts as reading them.
func readsTags(ctx context.Context, s port.Store, q model.QueryAsk, files []string) (bool, error) {
	tables := slices.DeleteFunc(slices.Concat(contract.Tables(), contract.ProjectTables(), contract.StandingTables(), contract.HistoryTables(), contract.CopyTables(), contract.LineTables()), func(t contract.Table) bool {
		return t.Name == "file_tags" || t.Name == "package_tags"
	})
	rb, err := s.Load(ctx, tables, nil, link.StandingDefinitions(), nil)
	if err != nil {
		return true, fmt.Errorf("load a store with no tags: %w", err)
	}
	_, stopped := selected(ctx, rb, q, "", files)
	if err := errors.Join(ctx.Err(), rb.Close()); err != nil {
		return true, fmt.Errorf("ask a store with no tags: %w", err)
	}
	return stopped != nil, nil
}

// undeclared are the dimensions of f.missing, each once, with its tags. A pin's
// tags are narrowed by a manifest and never taken away, so a dimension one
// package lacks, every package lacks.
func undeclared(ctx context.Context, f loadedFacts) ([]model.Undeclared, error) {
	got, err := f.rb.Select(ctx, "SELECT dimension_id, tag_id FROM tags ORDER BY dimension_id, tag_id")
	if err != nil {
		return nil, fmt.Errorf("read the tags of the dimensions: %w", err)
	}
	tags := map[string][]string{}
	for _, r := range got.Rows {
		dimension, tag := cell[string](r[0]), cell[string](r[1])
		tags[dimension] = append(tags[dimension], model.TagName(dimension, tag))
	}
	var out []model.Undeclared
	for _, m := range f.missing {
		if len(out) > 0 && out[len(out)-1].Dimension == m.Dimension {
			continue
		}
		out = append(out, model.Undeclared{Dimension: m.Dimension, Warns: m.Warns, Tags: tags[m.Dimension], DeclaredIn: f.pinPath})
	}
	return out, nil
}

// undeclaredRefusal is why a query that reads the tags is refused, "" when no
// dimension of dims refuses.
func undeclaredRefusal(dims []model.Undeclared) string {
	if why := lacking(dims, false); why != "" {
		return "which rules apply is not known: " + why
	}
	return ""
}

// QueryNotes are the lines beside the rows of an answer: the rules that could
// not be decided, or else the dimensions that warn and are not declared, with
// what to declare, and what was not checked. A kind is said only of rules not
// decided.
func QueryNotes(a model.QueryAnswer) []string {
	notes := append([]string(nil), a.Nested...)
	if a.Undecided != 0 {
		notes = append(notes, model.Plural(a.Undecided, "rule")+" could not be decided: "+lacking(a.Undeclared, true))
	} else if why := lacking(slices.DeleteFunc(slices.Clone(a.Undeclared), func(u model.Undeclared) bool { return u.Dimension == model.KindDimension }), true); why != "" {
		notes = append(notes, why)
	}
	if a.Unaged {
		notes = append(notes, NotCheckedQueryProofAge)
	}
	if a.TrialsUncounted != "" {
		notes = append(notes, a.TrialsUncounted)
	}
	if a.NoHistory {
		notes = append(notes, notCheckedNoHistory)
	}
	if a.SourceUnasked {
		notes = append(notes, sourceUnasked)
	}
	return notes
}

// notCheckedNoHistory is said of a query of the history of a release that
// holds none.
const notCheckedNoHistory = "the history: not read, since the pinned release holds no bundle, which is where it is"

// lacking says which dimensions of dims, those that warn or those that refuse,
// the project declares no tag of, and what to do.
func lacking(dims []model.Undeclared, warns bool) string {
	var why []string
	for _, u := range dims {
		if u.Warns != warns {
			continue
		}
		line := "this project declares no " + u.Dimension
		if len(u.Tags) > 0 {
			line += " (" + strings.Join(u.Tags, ", ") + ")"
		}
		if u.DeclaredIn == "" {
			line += ", and a pin takes no tag of it, so the rulebook has to ask for none"
		} else {
			line += ": add one to tags in " + u.DeclaredIn
		}
		why = append(why, line)
	}
	return strings.Join(why, "; ")
}
