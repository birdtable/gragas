package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The proof of the rules that a recorded run shows: which way of judging it is made by, and the line each side of a pair
// holds for its rule. No plugin serves it, since gragas judges the runs itself.

// exampleChecks is where a side of a pair holds its line, as a project does.
const exampleChecks = ".gragas/checks.json"

// asksRecorded is whether a recorded run shows a rule of the book, so that the grid has a cell of gragas's own.
func asksRecorded(book model.Book) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return slices.ContainsFunc(r.Bindings, proof.IsRecorded) })
}

// boundTools is the tools the book's bindings name.
func boundTools(book model.Book) map[string]bool {
	bound := map[string]bool{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			bound[b.Tool] = true
		}
	}
	return bound
}

// ownTools is gragas as a tool of the proof, where name is its name and a recorded run shows a rule of the book. What it
// judges itself needs no plugin, no adapter and no config set.
func ownTools(book model.Book, name string, versions []string) []proof.Tool {
	if name != proof.Program || !asksRecorded(book) {
		return nil
	}
	out := make([]proof.Tool, 0, len(versions))
	for _, v := range versions {
		out = append(out, proof.Tool{Name: name, Version: v})
	}
	return out
}

// ownKeyed is gragas's own job with what its cells are keyed by. It has no plugin, and it starts no program, so it is
// isolated whatever level a run asks for.
func ownKeyed(j proof.Job, code map[string]model.Digest) proof.Job {
	j.Engine, j.Checkers, j.Trees, j.Level = proof.Judging, code, true, model.Isolated
	return j
}

// ownVersion sets the version gragas's own cells are made at, which is its way of judging and no release: the one it
// judges by, where the tested set names it or names no tool at all. Any other set leaves gragas without a version, and
// missing says why. A book no recorded run shows a rule of stays as it is.
func ownVersion(book model.Book, versions map[string][]string, missing map[string]string) map[string]string {
	if !asksRecorded(book) {
		return missing
	}
	named := versions[proof.Program]
	if !book.Identity.Tested.NamesTools() || slices.Contains(named, proof.Judging) {
		versions[proof.Program] = []string{proof.Judging}
		return missing
	}
	delete(versions, proof.Program)
	if missing == nil {
		missing = map[string]string{}
	}
	missing[proof.Program] = "the tested set names no version of gragas, and this one judges by " + proof.Judging
	if len(named) > 0 {
		missing[proof.Program] = "the tested set names gragas " + joinNames(named) + ", and this one judges by " + proof.Judging
	}
	return missing
}

// stepsFile is the table of what a judge of a run's steps knows of each system, in the engine's embedded folder.
const stepsFile = "runs/steps.json"

// runSystems is that table, and nil where no rule of the book is shown by such a judge. A table that can't be read ends
// the run: no rule is judged by half of it.
func runSystems(assets port.Assets, book model.Book) (*proof.RunSystems, error) {
	if !slices.ContainsFunc(book.Rules, func(r model.Rule) bool { return slices.ContainsFunc(r.Bindings, readsSteps) }) {
		return nil, nil
	}
	raw, err := assets.Read(stepsFile)
	if err != nil {
		return nil, fmt.Errorf("read the table of a run's steps: %w", err)
	}
	systems, err := proof.ReadRunSystems(raw)
	if err != nil {
		return nil, fmt.Errorf("read the table of a run's steps: %w", err)
	}
	return systems, nil
}

func readsSteps(b model.Binding) bool {
	judge, named := b.Value.(string)
	return named && recordedBinding(b) && proof.ReadsSteps(judge)
}

// exampleRows is proof.RecordedRows: the rows of a side's own line that name the rule, each file they name read from
// the side. A side whose line has no row of the rule is refused, as nothing says which run is the rule's.
func exampleRows(rule model.RuleID, judge string, side []model.File) ([]proof.RecordedRow, error) {
	at := slices.IndexFunc(side, func(f model.File) bool { return f.Path == exampleChecks })
	if at < 0 {
		return nil, nil
	}
	held, err := project.ParseHeldChecks(exampleChecks, side[at].Data)
	if err != nil {
		return nil, fmt.Errorf("the example's line: %w", err)
	}
	uses, known := proof.RecordedUses(judge)
	var out []proof.RecordedRow
	for _, h := range held.Checks {
		if h.Rule != string(rule) {
			continue
		}
		words, plain := project.RecordedWords(h.Command)
		if !plain {
			return nil, errors.New("the command of the example's row is not one plain command")
		}
		if extra := unusedNames(h.Recorded, uses); known && len(extra) > 0 {
			return nil, errors.New("recorded." + extra[0] + " of the example's row is not read for this rule")
		}
		facts, err := factsOf(h.Recorded, func(paths []string) ([]proof.RecordedFile, error) { return citedOf(side, paths) })
		if err != nil {
			if no, ok := errors.AsType[*notCited](err); ok {
				return nil, errors.New(strconv.Quote(no.path) + ", which the example's row names, " + no.why)
			}
			return nil, err
		}
		out = append(out, proof.RecordedRow{Words: words, Facts: facts})
	}
	if len(out) == 0 {
		return nil, errors.New("no row of the example's " + exampleChecks + " names the rule")
	}
	return out, nil
}

// citedOf is each path as a file of the side, with the digest of its bytes.
func citedOf(side []model.File, paths []string) ([]proof.RecordedFile, error) {
	var out []proof.RecordedFile
	for _, p := range paths {
		at := slices.IndexFunc(side, func(f model.File) bool { return f.Path == p })
		if at < 0 {
			return nil, &notCited{p, "is no file of the example"}
		}
		out = append(out, proof.RecordedFile{Path: p, Digest: digest.Prefixed(side[at].Data)})
	}
	return out, nil
}

// factsOf is what a row says for its judge, each file it names read by cited: the one reading of a row, for a project
// and for an example. What git counts as changed is no part of a row.
func factsOf(r *model.HeldRecorded, cited func([]string) ([]proof.RecordedFile, error)) (proof.RecordFacts, error) {
	var out proof.RecordFacts
	if r == nil {
		return out, nil
	}
	out.Floors, out.Minimums, out.Folder = r.Floors, r.Minimums, r.Folder
	var err error
	if out.Migrations, err = cited(r.Migrations); err != nil {
		return out, err
	}
	for _, q := range model.SchemaQueries() {
		if r.Queries[q] == "" {
			continue
		}
		file, err := cited([]string{r.Queries[q]})
		if err != nil {
			return out, err
		}
		if out.Queries == nil {
			out.Queries = map[string]string{}
		}
		out.Queries[q] = file[0].Digest
	}
	if r.Workload != "" {
		file, err := cited([]string{r.Workload})
		if err != nil {
			return out, err
		}
		out.Workload = &file[0]
	}
	return out, nil
}

// unusedNames is each name the row gives that its rule's judge does not read.
func unusedNames(r *model.HeldRecorded, uses []string) []string {
	if r == nil {
		return nil
	}
	var out []string
	for _, n := range []struct {
		name string
		said bool
	}{
		{"design", r.Design != ""}, {"floors", len(r.Floors) > 0}, {"folder", r.Folder != ""}, {"migrations", len(r.Migrations) > 0},
		{"minimums", len(r.Minimums) > 0}, {"queries", len(r.Queries) > 0}, {"workload", r.Workload != ""},
	} {
		if n.said && !slices.Contains(uses, n.name) {
			out = append(out, n.name)
		}
	}
	return out
}
