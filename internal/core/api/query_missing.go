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

// judged is out, the answer of q over f, with what the packages asked about
// leave open. Where a package declares no tag of a dimension that asks for one,
// which rules apply to it is not known: a query about it is refused, with no
// rows, or answered with the number of rules that could not be decided, as the
// rulebook says of the dimension.
//
// Which packages a query asks about: none when it runs without the tags of
// packages and files; else the packages that hold its paths; else, with no
// path, every package. A WHERE that names a package is not read, so such a
// query is refused too often and never too seldom.
func judged(ctx context.Context, s port.Store, f loadedFacts, q model.QueryAsk, files []string, out model.QueryAnswer) (model.QueryAnswer, error) {
	if len(f.missing) == 0 {
		return out, nil
	}
	reads, err := readsTags(ctx, s, q, files)
	if err != nil || !reads {
		return out, err
	}
	if out.Undeclared, err = undeclared(ctx, f, files); err != nil {
		return out, err
	}
	if out.Refused = undeclaredRefusal(out.Undeclared, files == nil); out.Refused != "" {
		out.Rows = model.StoreRows{}
		return out, nil
	}
	out.Undecided, err = undecided(ctx, f.rb, out.Undeclared)
	return out, err
}

// readsTags says whether q reads what packages and files are tagged with: it
// does not when it runs in a store that has the rulebook's tables, packages and
// files, with no row in any, and neither the tags nor a view over them. The
// store has no way to bind a statement without running it, so it is run, under
// the limits every query has. Whatever stops it there counts as reading them.
func readsTags(ctx context.Context, s port.Store, q model.QueryAsk, files []string) (bool, error) {
	tables := slices.DeleteFunc(slices.Concat(contract.Tables(), contract.ProjectTables(), contract.CopyTables()), func(t contract.Table) bool {
		return t.Name == "file_tags" || t.Name == "package_tags"
	})
	rb, err := s.Load(ctx, tables, nil, link.StandingDefinitions(), nil)
	if err != nil {
		return true, fmt.Errorf("load a store with no tags: %w", err)
	}
	_, stopped := selected(ctx, rb, q, files)
	if err := errors.Join(ctx.Err(), rb.Close()); err != nil {
		return true, fmt.Errorf("ask a store with no tags: %w", err)
	}
	return stopped != nil, nil
}

// undeclared are the rows of f by dimension: its tags, and the packages that
// declare none, those asked about apart from the others. nil files ask about
// every package.
func undeclared(ctx context.Context, f loadedFacts, files []string) ([]model.Undeclared, error) {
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
	asked := project.Holding(f.pkgs, files)
	var out []model.Undeclared
	for _, m := range f.missing {
		if len(out) == 0 || out[len(out)-1].Dimension != m.Dimension {
			u := model.Undeclared{Dimension: m.Dimension, Warns: m.Warns, Tags: tags[m.Dimension]}
			if declares(m.Dimension) {
				u.DeclaredIn = f.pinPath
			}
			out = append(out, u)
		}
		u := &out[len(out)-1]
		if files == nil || slices.Contains(asked, m.Package) {
			u.Packages = append(u.Packages, m.Package)
		} else {
			u.Others = append(u.Others, m.Package)
		}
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
const undecidedQuery = `SELECT r.rule_id FROM rules r WHERE r.status IN ('active', 'trial') AND ($dimension = 'part' OR (
  split_part(r.rule_id, '.', 1) IN (SELECT t.tag_id FROM package_tags t JOIN packages p USING (package_id) WHERE list_contains($packages, p.path))
  AND r.rule_id IN (SELECT n.rule_id FROM (SELECT rule_id, scope_id FROM rule_scopes UNION ALL SELECT rule_id, scope_id FROM exemptions) n
    JOIN scope_tags s USING (scope_id) JOIN tags g USING (tag_id) WHERE g.dimension_id = $dimension)))`

// undecided is how many rules the dimensions that warn leave open in the
// packages asked about, a rule once.
func undecided(ctx context.Context, rb port.Rulebook, dims []model.Undeclared) (int, error) {
	rules := map[string]bool{}
	for _, u := range dims {
		if !u.Warns || len(u.Packages) == 0 {
			continue
		}
		got, err := rb.Select(ctx, undecidedQuery, port.Named{Name: "dimension", Value: u.Dimension}, port.Named{Name: "packages", Value: u.Packages})
		if err != nil {
			return 0, fmt.Errorf("count the rules that could not be decided: %w", err)
		}
		for _, r := range got.Rows {
			rules[cell[string](r[0])] = true
		}
	}
	return len(rules), nil
}

// undeclaredRefusal is why a query about the packages of dims is refused, "" when no
// dimension that refuses leaves one of them open; every says that no path was
// given.
func undeclaredRefusal(dims []model.Undeclared, every bool) string {
	var why []string
	for _, u := range dims {
		if !u.Warns && len(u.Packages) > 0 {
			why = append(why, lacking(u))
		}
	}
	if len(why) == 0 {
		return ""
	}
	out := "which rules apply is not known: " + strings.Join(why, "; ")
	if every {
		out += ". A query with no path is about every package: --file narrows it to the packages of its paths"
	}
	return out
}

// QueryNotes are the lines beside the rows of an answer: the rules that could
// not be decided, with what to declare, and the packages not asked about that
// declare no tag either, so that a query that reads them all the same does not
// pass in silence.
func QueryNotes(a model.QueryAnswer) []string {
	var why, out []string
	for _, u := range a.Undeclared {
		if u.Warns && len(u.Packages) > 0 {
			why = append(why, lacking(u))
		}
	}
	if a.Undecided > 0 {
		out = append(out, model.Plural(a.Undecided, "rule")+" could not be decided: "+strings.Join(why, "; "))
	}
	for _, u := range a.Undeclared {
		if len(u.Others) == 0 {
			continue
		}
		line := fmt.Sprintf("%s %s no %s: %s", model.Plural(len(u.Others), "other package"), verb(u.Others), u.Dimension, few(u.Others))
		if a.Undecided == 0 {
			line = "complete for the packages asked about; " + line
		}
		out = append(out, line)
	}
	return out
}

// lacking says which packages asked about declare no tag of u, and what to do.
func lacking(u model.Undeclared) string {
	noun := "the package "
	if len(u.Packages) > 1 {
		noun = "the packages "
	}
	out := noun + few(u.Packages) + " " + verb(u.Packages) + " no " + u.Dimension
	if len(u.Tags) > 0 {
		out += " (" + strings.Join(u.Tags, ", ") + ")"
	}
	if u.DeclaredIn == "" {
		return out + ", and a pin takes no tag of it, so the rulebook has to ask for none"
	}
	return out + ": add one to tags in " + u.DeclaredIn + ", which a package's own manifest narrows"
}

func verb(packages []string) string {
	if len(packages) == 1 {
		return "declares"
	}
	return "declare"
}

// few are the first three of names, and how many more there are.
func few(names []string) string {
	const most = 3
	if len(names) <= most {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:most], ", "), len(names)-most)
}
