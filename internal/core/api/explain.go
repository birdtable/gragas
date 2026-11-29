package coreapi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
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

// rulebookHere reads the rulebook at root for a read-only listing: the book,
// its folder, and the generated presets' shipped bindings.
func rulebookHere(ctx context.Context, p port.Ports, root model.Root) (model.Book, string, []link.Shipped, []model.Held, error) {
	in, err := readBook(ctx, p, root)
	if err != nil {
		return model.Book{}, "", nil, nil, err
	}
	if !in.hasBook {
		return model.Book{}, "", nil, nil, ErrNoBook
	}
	if n := len(in.rep.Findings); n > 0 {
		return model.Book{}, "", nil, nil, &FindingsError{Count: n}
	}
	held, err := link.Derive(in.rep.Book, model.Grid{}, model.Chain{})
	if err != nil {
		return model.Book{}, "", nil, nil, err
	}
	// What ships is what the installed plugins' presets would write: the
	// bindings link.Shippable gives, at the file each manifest names. A tool
	// no plugin serves ships nothing.
	served, err := presetPlugins(ctx, p, root, in.rep.Book.Identity.Tested)
	if err != nil {
		return model.Book{}, "", nil, nil, err
	}
	shipped := shippedBy(in.rep.Book, served)
	if err := closePresetPlugins(served); err != nil {
		return model.Book{}, "", nil, nil, err
	}
	return in.rep.Book, in.rep.Dir, shipped, held, nil
}

// Words splits the command a history line records back into its words, as
// the line was quoted; the CLI gives its own splitter.
type Words func(line string) ([]string, error)

// ExplainRule is what the rulebook at root says of the rule asked for, by id or
// alias, with words splitting the history's commands for a demote's reason. It
// reads and writes nothing else.
func ExplainRule(ctx context.Context, p port.Ports, root model.Root, asked string, words Words) (model.Explained, error) {
	if err := ctx.Err(); err != nil {
		return model.Explained{}, err
	}
	book, _, shipped, held, err := rulebookHere(ctx, p, root)
	if err != nil {
		return model.Explained{}, err
	}
	out, ok := link.ExplainRule(book, held, shipped, asked)
	if !ok {
		return model.Explained{}, &UnknownRule{Asked: asked}
	}
	return withDemotions(book, out, words), nil
}

// ExplainEntry is the rules of the rulebook at root that hold the entry key of
// tool; none is the unmapped answer, not an error. words is as ExplainRule's.
func ExplainEntry(ctx context.Context, p port.Ports, root model.Root, tool, key string, words Words) (model.Explained, error) {
	if err := ctx.Err(); err != nil {
		return model.Explained{}, err
	}
	book, _, shipped, held, err := rulebookHere(ctx, p, root)
	if err != nil {
		return model.Explained{}, err
	}
	return withDemotions(book, link.ExplainEntry(book, held, shipped, tool, key), words), nil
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
