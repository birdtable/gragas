package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

func digestOrNone(data []byte) model.Digest {
	if data == nil {
		return ""
	}
	return model.Digest(digest.Prefixed(data))
}

// readRuleBook reads every file of the rulebook the tables name, and the
// history, through the Tree, and the names list through the Owned port. A list
// that may not be used ends the plan before a row is read.
func readRuleBook(p port.Ports, ask RuleAsk) (*ruleStoreBook, error) {
	root := ask.Root
	names, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, err
	}
	b := &ruleStoreBook{files: map[string][]byte{}, names: names, notice: notice}
	for _, name := range contract.TableFiles() {
		data, err := p.Tree.Read(root, name)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("read %s: %w", name, err)
		default:
			b.files[name] = data
		}
	}
	b.rules = b.files[ruleStoreRules]
	data, err := p.Tree.Read(root, ruleStoreHistory)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", ruleStoreHistory, err)
	}
	b.history = data
	return b, nil
}

// rows are the rules of rules.jsonl, in the file's order.
func (b *ruleStoreBook) rows() ([]model.StoredRule, error) {
	var out []model.StoredRule
	r := jsonl.NewReader(bytes.NewReader(b.rules))
	for {
		var row model.StoredRule
		err := r.Next(&row)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, maskErr(b.names, fmt.Errorf("%s: %w", ruleStoreRules, err))
		}
		out = append(out, row)
	}
}

// rewrite plans the change of one existing rule's row in place.
func (b *ruleStoreBook) rewrite(ctx context.Context, p port.Ports, ask RuleAsk, target ruleTarget, change func(*model.StoredRule) error) (*model.RuleStorePlan, error) {
	id, kind := target.id, target.kind
	lines := bytes.SplitAfter(b.rules, []byte("\n"))
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row model.StoredRule
		if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
			return nil, maskErr(b.names, fmt.Errorf("%s line %d: %w", ruleStoreRules, i+1, err))
		}
		if row.RuleID != id {
			continue
		}
		before := model.Lifecycle{Status: row.Status}
		if row.ReplacedBy != nil {
			before.ReplacedBy = *row.ReplacedBy
		}
		if err := change(&row); err != nil {
			return nil, err
		}
		fresh, err := jsonl.Marshal(row)
		if err != nil {
			return nil, fmt.Errorf("write the rule's line: %w", err)
		}
		lines[i] = fresh
		after := model.Lifecycle{Status: row.Status}
		if row.ReplacedBy != nil {
			after.ReplacedBy = *row.ReplacedBy
		}
		entry := model.HistoryEntry{Kind: kind, Entity: "rule:" + string(id), Before: &before, After: after}
		w := model.RuleWrite{Path: ruleStoreRules, Data: bytes.Join(lines, nil), Before: digestOrNone(b.rules)}
		return b.plan(ctx, p, ask, ruleChange{argv: target.argv, summary: kind + " " + string(id), rule: row, entry: entry, w: w, was: line, is: fresh})
	}
	return nil, &model.RuleRefused{Msg: fmt.Sprintf("there is no rule %s", id), Hint: "list the rules with gragas status"}
}

// plan numbers and chains the entry, loads the rulebook as the plan would
// leave it, and answers the plan.
func (b *ruleStoreBook) plan(ctx context.Context, p port.Ports, ask RuleAsk, ch ruleChange) (*model.RuleStorePlan, error) {
	entry, w := ch.entry, ch.w
	command, err := ask.Record(ch.argv)
	if err != nil {
		return nil, b.unsaid(ask.Record, ch.argv)
	}
	chain := release.ReadFile(b.history)
	entry.Format, entry.Number, entry.Previous = model.FormatVersion, chain.Next(), chain.Last()
	entry.Who, entry.When = ask.Who, ask.At.UTC().Format("2006-01-02T15:04:05Z")
	h := sha256Of(command, w.Data)
	entry.Plan, entry.Command = h, command
	line, err := jsonl.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry: %w", err)
	}
	writes := []model.RuleWrite{w, {Path: ruleStoreHistory, Data: line, Append: true, Before: digestOrNone(b.history)}}
	if err := b.loads(ctx, p, writes); err != nil {
		return nil, err
	}
	told, err := b.told(ask.Record, ch.argv, entry)
	if err != nil {
		return nil, err
	}
	shown, err := b.shown(ch.was, ch.is, told)
	if err != nil {
		return nil, err
	}
	return &model.RuleStorePlan{Argv: ch.argv, Command: command, Summary: ch.summary, Rule: ch.rule, Entry: entry, Writes: writes, Shown: shown, Notice: b.notice, Digest: h}, nil
}

// RuleUnsaid is a plan that was not made, since no line can hold its command's
// words, and Err says why with each name of the list hidden.
type RuleUnsaid struct{ Err error }

func (e *RuleUnsaid) Error() string { return e.Err.Error() }
func (e *RuleUnsaid) Unwrap() error { return e.Err }

// unsaid is why record gives no line for argv, read from the words with their
// names hidden: a reason quotes the word, and a quoted name is not the name
// the list holds. When the hidden words do have a line, what no line can hold
// stood in the name itself, and the reason quotes nothing.
func (b *ruleStoreBook) unsaid(record Liner, argv []string) error {
	if _, err := record(b.hidden(argv)); err != nil {
		return &RuleUnsaid{Err: maskErr(b.names, err)}
	}
	return &RuleUnsaid{Err: errors.New("a word of the command holds a name of the names list with a character no line to paste can carry")}
}

// told is entry's line as a person is shown it: its command is recorded again
// from the words with their names hidden, since the quoting of a line can
// split a name. The entry that is written keeps its own command.
func (b *ruleStoreBook) told(record Liner, argv []string, entry model.HistoryEntry) ([]byte, error) {
	command, err := record(b.hidden(argv))
	if err != nil {
		return nil, &RuleUnsaid{Err: maskErr(b.names, err)}
	}
	entry.Command = command
	line, err := jsonl.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry to show: %w", err)
	}
	return line, nil
}

// hidden is argv with each name of the list hidden in its words.
func (b *ruleStoreBook) hidden(argv []string) []string {
	out := make([]string, len(argv))
	for i, w := range argv {
		out[i] = b.names.Mask(w)
	}
	return out
}

// shown is a plan's rows as a person is shown them, each name of the list
// hidden: the rule's before, when it had one, and after, and the entry.
func (b *ruleStoreBook) shown(was, is, entry []byte) ([]string, error) {
	rows := []struct {
		file, says string
		line       []byte
	}{{ruleStoreRules, " before: ", was}, {ruleStoreRules, " after:  ", is}, {ruleStoreHistory, " adds: ", entry}}
	if was == nil {
		rows = rows[1:]
		rows[0].says = " adds: "
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		line, err := maskRow(b.names, r.line)
		if err != nil {
			return nil, maskErr(b.names, fmt.Errorf("show the row of %s: %w", r.file, err))
		}
		out = append(out, r.file+r.says+line)
	}
	return out, nil
}

// maskRow is one row of a table with each name of the list hidden in its
// values. A value is read before it is masked, since the row writes a quote or
// a backslash of it in another way than the list does.
func maskRow(names *format.Names, line []byte) (string, error) {
	if names == nil {
		return string(bytes.TrimSpace(line)), nil
	}
	var row map[string]any
	if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
		return "", fmt.Errorf("read the row: %w", err)
	}
	hidden, err := jsonl.Marshal(maskValue(names, row))
	if err != nil {
		return "", fmt.Errorf("write the row: %w", err)
	}
	return string(bytes.TrimSpace(hidden)), nil
}

// maskValue is v, a value of a row, with each name of the list hidden in the
// texts it holds.
func maskValue(names *format.Names, v any) any {
	switch v := v.(type) {
	case string:
		return names.Mask(v)
	case []any:
		for i := range v {
			v[i] = maskValue(names, v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = maskValue(names, v[k])
		}
	}
	return v
}

func sha256Of(command string, data []byte) model.Digest {
	return model.Digest(digest.Prefixed(append([]byte(command+"\n"), data...)))
}

// loads loads the store over the rulebook as the writes would leave it, so a
// plan that breaks a key or a table check is refused before it is shown.
func (b *ruleStoreBook) loads(ctx context.Context, p port.Ports, writes []model.RuleWrite) error {
	var files []model.StoreFile
	for name, data := range b.files {
		for _, w := range writes {
			if w.Path == name {
				data = withWrite(data, w)
			}
		}
		files = append(files, model.StoreFile{Name: name, Data: data})
	}
	if _, have := b.files[ruleStoreRules]; !have {
		for _, w := range writes {
			if w.Path == ruleStoreRules {
				files = append(files, model.StoreFile{Name: w.Path, Data: withWrite(nil, w)})
			}
		}
	}
	if err := ValidateRulebook(ctx, p.Store, files); err != nil {
		return &model.RuleRefused{Msg: b.names.Mask("the rulebook would not hold: " + err.Error()), Hint: "nothing was written; fix what it names"}
	}
	return nil
}

func withWrite(data []byte, w model.RuleWrite) []byte {
	if !w.Append {
		return w.Data
	}
	return append(bytes.Clone(data), w.Data...)
}
