package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ExplainSchema is the schema number of ExplainDoc.
const ExplainSchema = 1

// ResolveSchema is the schema number of ResolveDoc.
const ResolveSchema = 1

// UnknownRule is the answer to a rule id no rule holds under any name.
type UnknownRule struct{ Asked string }

func (e *UnknownRule) Error() string { return fmt.Sprintf("no rule has the id or alias %s", e.Asked) }

// Mask lays mask over the words asked.
func (e *UnknownRule) Mask(mask func(string) string) { e.Asked = mask(e.Asked) }

// listing is what a read-only listing reads of the rulebook at root: the
// book, its folder, the generated presets' shipped bindings, the standing,
// and, for a listing that reads the proof grid, the truth of each binding and
// the cells behind it.
type listing struct {
	book    model.Book
	dir     string
	shipped []link.Shipped
	held    []model.Held
	grid    model.Grid
	// rep and cells are the book as loaded and the grid's cells as recorded.
	rep    BookReport
	cells  []model.Cell
	behind map[model.BindingRef]proof.Behind
}

// rulebookHere reads the rulebook at root for a read-only listing. With
// readGrid it reads the rulebook's proof grid (proof.Path) through the Tree
// port, decoded by contracts, and derives the standing from it; without, the
// standing is derived from the empty grid, as for a rulebook that has proved
// nothing. The grid is read only once the folder holds a rulebook with no
// findings, so a folder with none is refused as before.
func rulebookHere(ctx context.Context, p port.Ports, root model.Root, readGrid bool, contracts port.Schema, say proof.Say) (listing, error) {
	in, err := readBook(ctx, p, root, say)
	if err != nil {
		return listing{}, err
	}
	if !in.hasBook {
		return listing{}, ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return listing{}, &FindingsError{Count: n}
	}
	l := listing{book: in.rep.Book, dir: in.rep.Dir, grid: model.Grid{}, rep: in.rep}
	if readGrid {
		g, err := proof.Read(p.Tree, root, l.dir, gridDecoder(p, contracts))
		if err != nil {
			return listing{}, fmt.Errorf("read the proof grid: %w", err)
		}
		l.cells = g.Cells
		cells, err := shownCells(ctx, p, root, in.rep, g.Cells)
		if err != nil {
			return listing{}, err
		}
		l.grid, l.behind = proof.Truths(l.book, cells), proof.Behinds(l.book, cells)
	}
	book, chain, err := presetChain(ctx, p, root, l.book)
	if err != nil {
		return listing{}, err
	}
	l.book = book
	if l.held, err = ViewStanding(ctx, p, in.rep.files, l.book, l.grid, chain); err != nil {
		return listing{}, fmt.Errorf("derive what is held: %w", err)
	}
	// What ships is what the installed plugins' presets would write: the
	// bindings link.Shippable gives, at the file each manifest names. A tool
	// no plugin serves ships nothing.
	served, err := presetPlugins(ctx, p, root, l.book.Identity.Tested)
	if err != nil {
		return listing{}, err
	}
	l.shipped = shippedBy(l.book, chain, served)
	if err := closePresetPlugins(served); err != nil {
		return listing{}, err
	}
	return l, nil
}

// gridDecoder is the contract's reader of a proof grid document, by the
// contract's schemas. A nil contracts reads none: a grid that is there is
// refused, never taken as empty.
func gridDecoder(p port.Ports, contracts port.Schema) proof.Decode {
	return func(data []byte) (model.ProofGrid, error) {
		if contracts == nil {
			return model.ProofGrid{}, errors.New("this build reads no contract document, so the proof grid cannot be read")
		}
		return contract.ReadGrid(data, contract.Schemas{Check: contracts, Files: p.Assets})
	}
}

// Words splits the command a history line records back into its words, as
// the line was quoted; the CLI gives its own splitter.
type Words func(line string) ([]string, error)

// ExplainAsk is what an explanation reads beyond the rulebook.
type ExplainAsk struct {
	// Words splits the history's commands for a demote's reason; nil gives
	// no reason.
	Words Words
	// Contracts is the Schema port over the contract's schemas, which the
	// proof grid is read by. A nil Contracts refuses a rulebook that holds a
	// grid, and reads one that holds none as the empty grid.
	Contracts port.Schema
	// Say is the run's SayBeforeCut, as ProveAsk's.
	Say func(string) string
	// Releases read a base's release, and NamesFile the names it may not show.
	Releases  Releases
	NamesFile string
}

// ExplainRule is what the rulebook at root says of the rule asked for, by id
// or alias: its standing as the rulebook's proof grid makes it, and the cells
// behind each binding's proof. A grid that cannot be read is refused with the
// contract's error, which errors.As finds. It writes nothing.
func ExplainRule(ctx context.Context, p port.Ports, root model.Root, asked string, ask ExplainAsk) (model.Explained, error) {
	if err := noAddress(asked); err != nil {
		return model.Explained{}, err
	}
	if err := ctx.Err(); err != nil {
		return model.Explained{}, err
	}
	l, err := basedHere(ctx, p, root, ask)
	if err != nil {
		return model.Explained{}, err
	}
	out, ok := link.ExplainRule(l.book, l.grid, l.held, l.shipped, asked)
	if !ok {
		if line := l.leftOut(asked); line != "" {
			return model.Explained{Asked: sayNoLogin(asked), Rules: []model.ExplainedRule{}, LeftOut: []string{line}}, nil
		}
		return model.Explained{}, &UnknownRule{Asked: asked}
	}
	out, err = l.withBase(withCells(l.listing, out))
	if err != nil {
		return model.Explained{}, err
	}
	return explainedSaid(withDemotions(l.book, out, ask.Words)), nil
}

// IsRuleID says s has the form of a rule id or alias, part.concern.number. A
// tool's name has no dot, so it never has that form.
func IsRuleID(s string) bool { return link.IsRuleID(s) }

// ExplainRules is ExplainRule of each of asked, with the rulebook read once:
// one row for each, in the order asked, each naming the word it was asked by.
// The first word no rule holds refuses the whole answer.
func ExplainRules(ctx context.Context, p port.Ports, root model.Root, asked []string, ask ExplainAsk) (model.Explained, error) {
	if err := noAddress(asked...); err != nil {
		return model.Explained{}, err
	}
	if err := ctx.Err(); err != nil {
		return model.Explained{}, err
	}
	l, err := basedHere(ctx, p, root, ask)
	if err != nil {
		return model.Explained{}, err
	}
	out := model.Explained{Asked: strings.Join(asked, " "), Rules: make([]model.ExplainedRule, 0, len(asked))}
	for _, a := range asked {
		one, ok := link.ExplainRule(l.book, l.grid, l.held, l.shipped, a)
		if !ok {
			if line := l.leftOut(a); line != "" {
				out.LeftOut = append(out.LeftOut, line)
				continue
			}
			return model.Explained{}, &UnknownRule{Asked: a}
		}
		r := one.Rules[0]
		r.Asked = a
		out.Rules = append(out.Rules, r)
	}
	out, err = l.withBase(withCells(l.listing, out))
	if err != nil {
		return model.Explained{}, err
	}
	return explainedSaid(withDemotions(l.book, out, ask.Words)), nil
}

// ExplainEntry is the rules of the rulebook at root that hold the entry key of
// tool; none is the unmapped answer, not an error. ask is as ExplainRule's.
func ExplainEntry(ctx context.Context, p port.Ports, root model.Root, tool, key string, ask ExplainAsk) (model.Explained, error) {
	if err := noAddress(tool, key); err != nil {
		return model.Explained{}, err
	}
	if err := ctx.Err(); err != nil {
		return model.Explained{}, err
	}
	l, err := basedHere(ctx, p, root, ask)
	if err != nil {
		return model.Explained{}, err
	}
	out, err := l.withBase(withCells(l.listing, link.ExplainEntry(l.book, l.grid, l.held, l.shipped, tool, key)))
	if err != nil {
		return model.Explained{}, err
	}
	return explainedSaid(withDemotions(l.book, out, ask.Words)), nil
}

// withCells gives each binding of e the grid's cells of it and the tested
// versions it has no cell for, as l read them. The bindings of an explained
// rule are the rule's, in its order. Display only: the proof they made is
// the one link already told.
func withCells(l listing, e model.Explained) model.Explained {
	for i, er := range e.Rules {
		j := slices.IndexFunc(l.book.Rules, func(r model.Rule) bool { return r.ID == er.Rule })
		if j < 0 {
			continue
		}
		r := l.book.Rules[j]
		for k, b := range r.Bindings {
			if k >= len(er.Bindings) {
				break
			}
			got, ok := l.behind[b.Ref(r.ID)]
			if !ok {
				continue
			}
			for _, c := range got.Cells {
				e.Rules[i].Bindings[k].Cells = append(e.Rules[i].Bindings[k].Cells,
					model.ExplainedCell{ToolVersion: c.ToolVersion, Result: c.Result, Rung: c.Rung, Level: c.Level, Reason: c.Reason})
			}
			e.Rules[i].Bindings[k].Untested = slices.Clone(got.Missing)
			e.Rules[i].Bindings[k].OutsideTested = got.OutsideTested
			e.Rules[i].Bindings[k].Computed = got.Computed
		}
	}
	return e
}

// withDemotions gives each proposed rule of e the reason of its last demote. A
// nil words gives none.
func withDemotions(book model.Book, e model.Explained, words Words) model.Explained {
	if words == nil {
		return e
	}
	for i, r := range e.Rules {
		if r.Status == model.Proposed {
			e.Rules[i].Demoted = demotedFor(book.History, r.Rule, words)
		}
	}
	return e
}

// demotedFor is the --reason of the last demote line of the rule id: the
// history holds the reason in the command it records, as one word after the
// flag or, in a line written by hand, as --reason=<text>. A line words
// refuses, or one with no reason, gives "".
func demotedFor(history []model.HistoryEntry, id model.RuleID, words Words) string {
	for _, h := range slices.Backward(history) {
		if h.Kind != "demote" || h.Entity != "rule:"+string(id) {
			continue
		}
		w, err := words(h.Command)
		if err != nil {
			return ""
		}
		for j, word := range w {
			if reason, ok := strings.CutPrefix(word, "--reason="); ok {
				return reason
			}
			if word == "--reason" && j+1 < len(w) {
				return w[j+1]
			}
		}
		return ""
	}
	return ""
}

// ExplainDoc is an explanation as the document under --json.
type ExplainDoc struct {
	Schema   int    `json:"schema"`
	Contract string `json:"contract"`
	Command  string `json:"command"`
	Word     string `json:"word"`
	model.Explained
}

// ExplainDocument is e as the document.
func ExplainDocument(e model.Explained) ExplainDoc {
	if e.Rules == nil {
		e.Rules = []model.ExplainedRule{}
	}
	return ExplainDoc{Schema: ExplainSchema, Contract: model.ContractVersion, Command: "explain", Word: string(model.Done), Explained: e}
}

// ResolveDoc is a resolved chain as the document under --json.
type ResolveDoc struct {
	Schema   int                   `json:"schema"`
	Contract string                `json:"contract"`
	Command  string                `json:"command"`
	Word     string                `json:"word"`
	Dir      string                `json:"dir"`
	Layers   []string              `json:"layers"`
	Entries  []model.ResolvedEntry `json:"entries"`
}

// ResolveDocument is r as the document.
func ResolveDocument(r model.ResolveReport) ResolveDoc {
	d := ResolveDoc{Schema: ResolveSchema, Contract: model.ContractVersion, Command: "resolve", Word: string(model.Done), Dir: r.Dir,
		Layers: append([]string{}, r.Resolved.Layers...), Entries: append([]model.ResolvedEntry{}, r.Resolved.Entries...)}
	return d
}
