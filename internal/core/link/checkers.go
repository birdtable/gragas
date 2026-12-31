package link

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// gitName is the name of a repository's own folder, or of the file that stands
// for one in a linked checkout.
const gitName = ".git"

// CheckerCode is what the checker-code findings read: the listing of the
// rulebook's checkers/ folder, every file below it relative to the rulebook's
// folder; the table that declares it; and the book whose bindings name it.
type CheckerCode struct {
	Listing []string
	Book    model.Book
	// Named are the names of the rows that declare a folder under checkers/:
	// handed in only for a rulebook whose folder is the repository's root, where
	// that folder is the one the table names.
	Named []string
	// Table is the file of the rulebook's folder that lists its checker code,
	// and Rows are its rows.
	Table string
	Rows  []model.CheckerRecord
}

// Checkers holds the rulebook's checker code to the rows that declare it (S23,
// S3). It answers the declarations the rows make, the rulebook's own and those
// a release over a base took from it, and the findings:
//   - checker code with no declaration: a file under checkers/<name>/ that no
//     row declares, or a file straight under checkers/;
//   - a .git, a repository's folder or the file that stands for one, anywhere
//     under checkers/: no release holds one, and nothing below it is read as
//     checker code;
//   - a declaration from a rulebook that is no base of this one;
//   - a binding that names no declaration, or one of another tool.
//
// What lies in a declared folder is held to its row where the release is made.
//
// It reads no file and calls no port: nothing is loaded or run, and no digest
// is taken (that is the release's).
func Checkers(in CheckerCode) ([]model.Checker, []model.Finding) {
	in, out := apartFromGit(in)
	decls := rowDecls(in.Rows)
	t := folders{listing: in.Listing, table: in.Table, rows: in.Rows}
	out = append(out, undeclared(t, in.Named)...)
	out = append(out, sourced(in.Book, decls, t)...)
	out = append(out, bound(in.Book, decls, t)...)
	return decls, out
}

// GitIn is the path at down to its first step that names a .git, by any
// spelling model.SameName knows, "" where none does. A git tree holds no such
// path, so a release holds none.
func GitIn(at string) string {
	steps := strings.Split(at, "/")
	i := slices.IndexFunc(steps, func(step string) bool { return model.SameName(step, gitName) })
	return strings.Join(steps[:i+1], "/")
}

// apartFromGit is in without what lies in a .git, and a finding for each
// .git found, once each.
func apartFromGit(in CheckerCode) (CheckerCode, []model.Finding) {
	var out []model.Finding
	var listing []string
	seen := map[string]bool{}
	for _, p := range in.Listing {
		at := GitIn(p)
		if at == "" {
			listing = append(listing, p)
			continue
		}
		if !seen[at] {
			seen[at] = true
			out = append(out, finding(at, 0, "a repository's own .git stands under "+model.CheckersDir+"/, which no release can hold",
				"take the .git out: keep the code there as plain files of this rulebook"))
		}
	}
	in.Listing = listing
	return in, out
}

// finding is a finding about file at line, with its fix.
func finding(file string, line int, msg, fix string) model.Finding {
	entity := file
	if line > 0 {
		entity = fmt.Sprintf("%s:%d", file, line)
	}
	return model.Finding{Entity: entity, Msg: msg, Fix: fix, File: file, Line: line}
}

// folders is what the rulebook's checkers folder holds, and the table that
// declares it: CheckerCode's Listing, Table and Rows.
type folders struct {
	listing []string
	table   string
	rows    []model.CheckerRecord
}

// rowDecls is the declaration each of rows makes.
func rowDecls(rows []model.CheckerRecord) []model.Checker {
	var out []model.Checker
	for _, r := range rows {
		out = append(out, model.Checker{Format: model.FormatVersion, Name: r.Name, Tool: r.Tool, Publisher: r.Publisher, Licence: r.Licence, From: r.From})
	}
	return out
}

// declare is the way out that declares the rulebook's own code, which the
// sentence calls what.
func (t folders) declare(what string) string {
	return "give " + what + " a row in " + t.table + " by its name, tool, publisher and tests"
}

// written is whether a row declares name.
func (t folders) written(name string) bool {
	return slices.ContainsFunc(t.rows, func(r model.CheckerRecord) bool { return r.Name == name })
}

// undeclared finds checker code with no declaration: each folder under
// checkers/ that no row declares, and each file straight under checkers/,
// named once each. A row of a table declares the folder at the repository's
// root, which named holds the names for, so code a folder down is a finding
// with a row too.
func undeclared(t folders, named []string) []model.Finding {
	var out []model.Finding
	seen := map[string]bool{}
	for _, p := range t.listing {
		rest, ok := strings.CutPrefix(p, model.CheckersDir+"/")
		if !ok {
			continue
		}
		name, _, inFolder := strings.Cut(rest, "/")
		if !inFolder {
			out = append(out, finding(p, 0, "checker code stands straight under "+model.CheckersDir+"/, where no declaration can name it, so a consumer's tools would load code the rulebook does not declare",
				"move it into "+model.CheckersDir+"/<name>/, and list that name in "+t.table))
			continue
		}
		if seen[name] || slices.Contains(named, name) {
			continue
		}
		written := t.written(name)
		seen[name] = true
		msg := "checker code in " + model.CheckersDir + "/" + name + "/ has no declaration, so a consumer's tools would load code the rulebook does not declare"
		fix := t.declare("it") + " (docs/format/checkers.md)"
		if written {
			msg = "checker code in " + model.CheckersDir + "/" + name + "/ stands in the rulebook's own folder, and its row in " + t.table + " declares " + model.CheckersDir + "/" + name + "/ at the repository's root"
			fix = "move it to " + model.CheckersDir + "/" + name + "/ at the repository's root (docs/format/checkers.md)"
		}
		out = append(out, finding(model.CheckersDir+"/"+name, 0, msg, fix))
	}
	return out
}

// sourced holds each declaration by reference to a base of the book: only a
// release over a base writes the rulebook a check is from.
func sourced(b model.Book, decls []model.Checker, t folders) []model.Finding {
	sources := map[string]bool{}
	if at := b.Identity.Base; at != nil {
		sources[at.Name] = true
	}
	for _, at := range b.Identity.Bases {
		sources[at.Name] = true
	}
	var out []model.Finding
	for _, c := range decls {
		if c.From != "" && !sources[c.From] {
			out = append(out, finding(t.table, 0, c.Name+" is declared from "+c.From+", which is no base of this rulebook", "declare the artifact as this rulebook's own"))
		}
	}
	return out
}

// bound holds each binding that names checker code to a declaration of that
// name and of the binding's tool.
func bound(b model.Book, decls []model.Checker, t folders) []model.Finding {
	var out []model.Finding
	for _, r := range b.Rules {
		for _, bd := range r.Bindings {
			if bd.Checker == "" {
				continue
			}
			i := slices.IndexFunc(decls, func(c model.Checker) bool { return c.Name == bd.Checker })
			switch {
			case i < 0:
				fix := "declare it in " + t.table + ", or bind to a tool's own entry"
				if b.Identity.Base != nil {
					fix = "declare a check of your own in " + t.table + " and bind that: a rule of your own can't bind a check of the base"
				}
				out = append(out, model.Finding{Entity: string(r.ID), Msg: string(r.ID) + "'s " + bd.Tool + " binding names the checker code " + bd.Checker + ", which the rulebook does not declare", Fix: fix})
			case decls[i].Tool != bd.Tool:
				out = append(out, model.Finding{Entity: string(r.ID), Msg: string(r.ID) + "'s " + bd.Tool + " binding names the checker code " + bd.Checker + ", which is declared for " + decls[i].Tool,
					Fix: "bind it with " + decls[i].Tool + ", or name an artifact of " + bd.Tool})
			}
		}
	}
	return out
}
