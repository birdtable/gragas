package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ProofShown is the last grid prove wrote, as the rulebook holds it: prove's
// show mode reads it, runs nothing and opens no plugin.
type ProofShown struct {
	// File is the grid's path, relative to the root.
	File string
	// Exists is whether the file is there; a rulebook never proved has none.
	Exists bool
	// Cells are the grid's cells, in the order it holds them.
	Cells []model.Cell
	// Tested is the set the grid proposes, or nil.
	Tested *model.Tested
	// Word is the grid's own: done when the classifier finds nothing wrong
	// with it, findings when it does (Findings), not ready when there is no
	// grid.
	Word model.Word
	// Findings are what proof.Classify finds wrong with the grid, judged
	// against the book as it is now, each at its rule's line.
	Findings []model.GateFinding
	// Why says what a word other than done is about.
	Why string
	// Unaged is a grid that holds results: they are shown as written, and
	// whether they are still of today's inputs is check's to say.
	Unaged bool
	// Names are the book's bindings as a person reads them, by the text a
	// cell holds. Display only.
	Names map[string]ProofName
}

// ProveShow reads the grid of the rulebook under root, as Prove reads it,
// and writes nothing: no lock, no journal. A rulebook with findings is still
// shown, since the grid is what the last run wrote, not what the book says
// now. No rulebook is ErrNoBook.
func ProveShow(ctx context.Context, p port.Ports, root model.Root, say func(string) string) (ProofShown, error) {
	in, err := readBook(ctx, p, root, say)
	if err != nil {
		return ProofShown{}, err
	}
	if !in.hasBook {
		return ProofShown{}, ErrNoBook
	}
	out := ProofShown{File: path.Join(in.rep.Dir, proof.Path), Names: proofNames(in.rep.Book)}
	old, grid, err := proveGridAt(p, root, out.File)
	if err != nil {
		return out, err
	}
	if old == nil {
		out.Word, out.Why = model.NotReady, "the rulebook has no proof grid yet"
		return out, nil
	}
	out.Exists, out.Cells, out.Tested = true, grid.Cells, grid.TestedSet
	out.Unaged = slices.ContainsFunc(grid.Cells, hasResult)
	noPreset, err := toolsWithNoPreset(ctx, p, root, in.rep.Book.Identity.Tested)
	if err != nil {
		return out, err
	}
	out.Word, out.Why, out.Findings = proveWord(in.rep, grid.Cells, noPreset)
	out.Findings = saidFindings(out.Findings, sayNoLogin)
	return out, nil
}

// ProveCase is one case a prove run runs: a binding at a tool's version,
// with its rule and entry as a person reads them.
type ProveCase struct {
	Binding string `json:"binding"`
	Rule    string `json:"rule"`
	Entry   string `json:"entry"`
	Tool    string `json:"tool"`
	Version string `json:"tool_version"`
	// Raised is where the example is placed, for a case run at the sandboxed
	// level though the run was asked for a lower one: the tool runs a config
	// file of its name as code. Empty for every other case. Display only.
	Raised string `json:"-"`
}

// ProofName is a binding as a person reads it: its rule, and its entry as
// explain names one, the tool, the target and the key. Display only.
type ProofName struct {
	Rule, Entry string
}

// proofNames is the name of each binding of book, by the text a cell holds.
func proofNames(book model.Book) map[string]ProofName {
	out := map[string]ProofName{}
	for _, r := range book.Rules {
		for _, b := range r.Bindings {
			out[proof.BindingText(b.Ref(r.ID))] = ProofName{Rule: string(r.ID), Entry: entryOf(b)}
		}
	}
	return out
}

// entryOf is a binding's entry as explain names it, without the logins of its
// key, which is free text. Display only.
func entryOf(b model.Binding) string {
	return fmt.Sprintf("%s %s: %s", b.Tool, b.Target, sayNoLogin(b.Key))
}

// nameOf is the name of the binding a cell holds: from names, or, for a
// binding the book no longer has, its rule and the first twelve characters
// of its digest, so a row stays short enough to show its result. say is laid
// on that one before it is cut (SayBeforeCut).
func nameOf(names map[string]ProofName, binding string, say func(string) string) ProofName {
	if n, ok := names[binding]; ok {
		return n
	}
	rule, hex, _ := strings.Cut(say(binding), "#")
	if len(hex) > 12 {
		hex = hex[:12]
	}
	return ProofName{Rule: rule, Entry: "#" + hex}
}

// ProofCellRow is a cell as prove's answer under --json gives it.
type ProofCellRow struct {
	Binding     string `json:"binding"`
	Rule        string `json:"rule"`
	Entry       string `json:"entry"`
	Tool        string `json:"tool"`
	ToolVersion string `json:"tool_version"`
	Result      string `json:"result"`
	Reason      string `json:"reason,omitempty"`
	Rung        int    `json:"rung"`
}

// ProofUnrun is a tool whose cases a run left out, and why, in the words of
// the note a person reads.
type ProofUnrun struct {
	Tool   string `json:"tool"`
	Reason string `json:"reason"`
}

// ProofReport is prove's answer under --json: the grid's file, what the run
// ran or would run and kept, the tools it could not run here, and the grid's
// cells, as written, as they stand on a dry run, or as shown.
type ProofReport struct {
	File     string              `json:"file"`
	Show     bool                `json:"show,omitempty"`
	Run      int                 `json:"run"`
	Kept     int                 `json:"kept"`
	Planned  []ProveCase         `json:"planned"`
	Unserved []string            `json:"unserved"`
	Cells    []ProofCellRow      `json:"cells"`
	Findings []model.GateFinding `json:"findings"`
	Wrote    bool                `json:"wrote"`
	// Unsaid is the plugins whose pairs ran and that do not say which files
	// their tool read: their pairs are counted all the same.
	Unsaid []string `json:"unsaid,omitempty"`
	// NotRun is why each tool of Unserved was not run.
	NotRun []ProofUnrun `json:"not_run,omitempty"`
	// Proposal is the tested set the cells propose, on an apply.
	Proposal *TestedProposal `json:"proposal,omitempty"`
}

// ProofRows are cells as the answer gives them, in their order, each named
// by names, or by its own text under say (nameOf). A cell's words are free
// text of a file, so each is without its logins. Display only.
func ProofRows(cells []model.Cell, names map[string]ProofName, say func(string) string) []ProofCellRow {
	out := make([]ProofCellRow, 0, len(cells))
	for _, c := range cells {
		n := nameOf(names, c.Binding, say)
		out = append(out, ProofCellRow{Binding: sayNoLogin(c.Binding), Rule: n.Rule, Entry: n.Entry, Tool: sayNoLogin(c.Tool), ToolVersion: sayNoLogin(c.ToolVersion),
			Result: string(c.Result), Reason: sayNoLogin(string(c.Reason)), Rung: c.Rung})
	}
	return out
}
