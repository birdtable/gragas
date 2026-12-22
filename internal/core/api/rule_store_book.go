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

// readRuleBook finds the rulebook of tables below the folder asked in and reads
// every file the tables name, and the history, from its folder, through the
// Tree, and the names list through the Owned port. A list that may not be used
// ends the plan before a row is read.
func readRuleBook(p port.Ports, ask model.ChangeAsk, who string, record Liner) (*ruleStoreBook, error) {
	root := ask.Root
	names, notice, err := readBookNames(p.Owned, ask.NamesFile)
	if err != nil {
		return nil, err
	}
	at, err := findBook(p.Tree, root)
	switch {
	case errors.Is(err, format.ErrNoBook), err == nil && !at.tables:
		return nil, &model.RuleRefused{Msg: "there is no rulebook of tables here", Hint: "run it in the rulebook's repository, or give its folder with -C"}
	case err != nil:
		return nil, err
	}
	b := &ruleStoreBook{root: root, dir: at.dir, who: who, record: record, files: map[string][]byte{}, names: names, notice: notice}
	for _, name := range contract.TableFiles() {
		data, err := p.Tree.Read(root, below(b.dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return nil, fmt.Errorf("read %s: %w", name, err)
		default:
			b.files[name] = data
		}
	}
	b.rules = b.files[ruleStoreRules]
	data, err := p.Tree.Read(root, below(b.dir, ruleStoreHistory))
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
func (b *ruleStoreBook) rewrite(ctx context.Context, p port.Ports, target ruleTarget, change func(*model.StoredRule) error) (*model.RuleStorePlan, error) {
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
		owner, err := b.ownerOf(id)
		if err != nil {
			return nil, err
		}
		was := row
		if err := change(&row); err != nil {
			return nil, err
		}
		writes, moved, now, err := b.rowWrites(lines, i, row, owner, target.owner)
		if err != nil {
			return nil, err
		}
		before, after := lifecycleOfRow(was, owner), lifecycleOfRow(row, now)
		changed := changedWords(was, row)
		if kind == "edit" && before == after && len(changed) == 0 {
			return nil, &model.RuleRefused{Msg: fmt.Sprintf("%s holds these values already", id), Hint: "nothing to do"}
		}
		entry := model.HistoryEntry{Kind: kind, Entity: "rule:" + string(id), Before: &before, After: after, Changed: changed, Decision: target.decision}
		return b.plan(ctx, p, ruleChange{argv: target.argv, summary: kind + " " + string(id), rule: row, entry: entry, writes: writes, moved: moved})
	}
	return nil, &model.RuleRefused{Msg: fmt.Sprintf("there is no rule %s", id), Hint: "list the rules with gragas status"}
}

// rowWrites are the table writes of a change, and the lines they move:
// rules.jsonl with the row in place of line at, when it moved, and
// rule_tags.jsonl when to names another owner than owner. The last answer is
// the owner after the change.
func (b *ruleStoreBook) rowWrites(lines [][]byte, at int, row model.StoredRule, owner string, to *string) ([]model.RuleWrite, []movedLine, string, error) {
	fresh, err := jsonl.Marshal(row)
	if err != nil {
		return nil, nil, "", fmt.Errorf("write the rule's line: %w", err)
	}
	var writes []model.RuleWrite
	var moved []movedLine
	if !bytes.Equal(fresh, lines[at]) {
		moved = append(moved, movedLine{ruleStoreRules, lines[at], fresh})
		lines[at] = fresh
		writes = append(writes, model.RuleWrite{Path: below(b.dir, ruleStoreRules), Data: bytes.Join(lines, nil), Before: digestOrNone(b.rules)})
	}
	if to == nil || *to == owner {
		return writes, moved, owner, nil
	}
	tags, tagLines, err := b.retag(row.RuleID, *to)
	if err != nil {
		return nil, nil, "", err
	}
	return append(writes, tags), append(moved, tagLines...), *to, nil
}

// plan numbers and chains the entry, loads the rulebook as the plan would
// leave it, and answers the plan.
func (b *ruleStoreBook) plan(ctx context.Context, p port.Ports, ch ruleChange) (*model.RuleStorePlan, error) {
	entry := ch.entry
	command, err := b.record(ch.argv)
	if err != nil {
		return nil, b.unsaid(ch.argv)
	}
	chain := release.ReadFile(b.history)
	entry.Format, entry.Number, entry.Previous = model.FormatVersion, chain.Next(), chain.Last()
	entry.Who, entry.When = b.who, p.Clock.Now().UTC().Format("2006-01-02T15:04:05Z")
	var data []byte
	for _, w := range ch.writes {
		data = append(data, w.Data...)
	}
	h := sha256Of(command, data)
	entry.Plan, entry.Command = h, command
	line, err := jsonl.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry: %w", err)
	}
	writes := append(ch.writes, model.RuleWrite{Path: below(b.dir, ruleStoreHistory), Data: line, Append: true, Before: digestOrNone(b.history)})
	if err := b.loads(ctx, p, writes); err != nil {
		return nil, err
	}
	told, err := b.told(ch.argv, entry)
	if err != nil {
		return nil, err
	}
	shown, err := b.shown(ch.moved, told)
	if err != nil {
		return nil, err
	}
	return &model.RuleStorePlan{Argv: ch.argv, Command: command, Summary: ch.summary, Rule: ch.rule, Entry: entry, Writes: writes, Shown: shown, Notice: b.notice, Digest: h}, nil
}

// unsaid is why b.record gives no line for argv, read from the words with their
// names hidden: a reason quotes the word, and a quoted name is not the name
// the list holds. When the hidden words do have a line, what no line can hold
// stood in the name itself, and the reason quotes nothing.
func (b *ruleStoreBook) unsaid(argv []string) error {
	if _, err := b.record(b.hidden(argv)); err != nil {
		return &ruleUnsaid{why: maskErr(b.names, err)}
	}
	return &ruleUnsaid{why: errors.New("a word of the command holds a name of the names list with a character no line to paste can carry")}
}

// told is entry's line as a person is shown it: its command is recorded again
// from the words with their names hidden, since the quoting of a line can
// split a name. The entry that is written keeps its own command.
func (b *ruleStoreBook) told(argv []string, entry model.HistoryEntry) ([]byte, error) {
	command, err := b.record(b.hidden(argv))
	if err != nil {
		return nil, &ruleUnsaid{why: maskErr(b.names, err)}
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
			if w.Path == below(b.dir, name) {
				data = withWrite(data, w)
			}
		}
		files = append(files, model.StoreFile{Name: name, Data: data})
	}
	for _, name := range []string{ruleStoreRules, ruleStoreRuleTags} {
		if _, have := b.files[name]; have {
			continue
		}
		for _, w := range writes {
			if w.Path == below(b.dir, name) {
				files = append(files, model.StoreFile{Name: name, Data: withWrite(nil, w)})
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
