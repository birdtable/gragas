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
// open. Where a project declares no tag of a dimension that asks for one, which
// rules apply is not known: a query that reads the tags is refused, with no
// rows, or answered with the number of rules that could not be decided, as the
// rulebook says of the dimension. One that runs without the tags of packages
// and files is answered as it is.
func judged(ctx context.Context, s port.Store, f loadedFacts, q model.QueryAsk, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	if len(f.missing) == 0 {
		return out, nil
	}
	reads, err := readsTags(ctx, s, q, files)
	if err != nil || !reads {
		return out, err
	}
	return leftOpen(ctx, f, files, out)
}

// judgedFiles is judged for the rules of some files, which always read the
// tags: it asks about the packages that hold those files alone.
func judgedFiles(ctx context.Context, f loadedFacts, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	holding := project.Holding(f.pkgs, files)
	f.missing = slices.DeleteFunc(slices.Clone(f.missing), func(m model.MissingTag) bool { return !slices.Contains(holding, m.Package) })
	if len(f.missing) == 0 {
		return out, nil
	}
	return leftOpen(ctx, f, files, out)
}

// leftOpen is out with what the dimensions of f.missing leave open.
func leftOpen(ctx context.Context, f loadedFacts, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	var err error
	if out.Undeclared, err = undeclared(ctx, f); err != nil {
		return out, err
	}
	if out.Refused = undeclaredRefusal(out.Undeclared); out.Refused != "" {
		out.Rows = model.StoreRows{}
		return out, nil
	}
	out.Undecided, err = undecided(ctx, f, out.Undeclared, files)
	return out, err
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
		if declares(dimension) {
			tag = declaredName(dimension, tag)
		}
		tags[dimension] = append(tags[dimension], tag)
	}
	var out []model.Undeclared
	for _, m := range f.missing {
		if len(out) > 0 && out[len(out)-1].Dimension == m.Dimension {
			continue
		}
		u := model.Undeclared{Dimension: m.Dimension, Warns: m.Warns, Tags: tags[m.Dimension]}
		if declares(m.Dimension) {
			u.DeclaredIn = f.pinPath
		}
		out = append(out, u)
	}
	return out, nil
}

// declares says whether a pin takes tags of the dimension.
func declares(dimension string) bool {
	return dimension == model.PartDimension || dimension == model.KindDimension
}

// undecidedQuery is the rules in force that a tag of $dimension decides in one
// of $packages: the rule's own part, the first word of its id, is a tag of the
// package, and its scope or an exemption names a tag of the dimension. With no
// part a package has no rule of its own, so there every rule is undecided.
const undecidedQuery = `SELECT r.rule_id FROM rules_in_force r WHERE ($dimension = 'part' OR (
  split_part(r.rule_id, '.', 1) IN (SELECT t.tag_id FROM package_tags t JOIN packages p USING (package_id) WHERE list_contains($packages, p.path))
  AND r.rule_id IN (SELECT n.rule_id FROM (SELECT rule_id, scope_id FROM rule_scopes UNION ALL SELECT rule_id, scope_id FROM exemptions) n
    JOIN scope_tags s USING (scope_id) JOIN tags g USING (tag_id) WHERE g.dimension_id = $dimension)))`

// undecided is how many rules the dimensions that warn leave open, a rule once:
// in the packages that hold files, or in every package when there is none: a
// query need not read the paths it is asked about.
func undecided(ctx context.Context, f loadedFacts, dims []model.Undeclared, files []string) (int, error) {
	asked := project.Holding(f.pkgs, files)
	if len(files) == 0 {
		for _, p := range f.pkgs {
			asked = append(asked, p.Path)
		}
	}
	rules := map[string]bool{}
	for _, u := range dims {
		if !u.Warns || len(asked) == 0 {
			continue
		}
		got, err := f.rb.Select(ctx, undecidedQuery, port.Named{Name: "dimension", Value: u.Dimension}, port.Named{Name: "packages", Value: asked})
		if err != nil {
			return 0, fmt.Errorf("count the rules that could not be decided: %w", err)
		}
		for _, r := range got.Rows {
			rules[cell[string](r[0])] = true
		}
	}
	return len(rules), nil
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
// not be decided, with what to declare, and what was not checked.
func QueryNotes(a model.QueryAnswer) []string {
	notes := append([]string(nil), a.Nested...)
	if a.Undecided != 0 {
		notes = append(notes, model.Plural(a.Undecided, "rule")+" could not be decided: "+lacking(a.Undeclared, true))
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
