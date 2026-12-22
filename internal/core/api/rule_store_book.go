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

// readRuleBook finds the rulebook of tables below root and reads every file the
// tables name, and the history, from its folder, through the Tree.
func readRuleBook(p port.Ports, root model.Root) (*ruleStoreBook, error) {
	at, err := findBook(p.Tree, root)
	switch {
	case errors.Is(err, format.ErrNoBook), err == nil && !at.tables:
		return nil, &model.RuleRefused{Msg: "there is no rulebook of tables here", Hint: "run it in the rulebook's repository, or give its folder with -C"}
	case err != nil:
		return nil, err
	}
	b := &ruleStoreBook{root: root, dir: at.dir, files: map[string][]byte{}}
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
			return nil, fmt.Errorf("%s: %w", ruleStoreRules, err)
		}
		out = append(out, row)
	}
}

// rewrite plans the change of one existing rule's row in place.
func (b *ruleStoreBook) rewrite(ctx context.Context, sg ruleSigned, target ruleTarget, change func(*model.StoredRule) error, command func() string) (*model.RuleStorePlan, error) {
	id, kind := target.id, target.kind
	lines := bytes.SplitAfter(b.rules, []byte("\n"))
	for i, line := range lines {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row model.StoredRule
		if err := jsonl.NewReader(bytes.NewReader(line)).Next(&row); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", ruleStoreRules, i+1, err)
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
		writes, now, err := b.rowWrites(lines, i, row, owner, target.owner)
		if err != nil {
			return nil, err
		}
		before, after := lifecycleOfRow(was, owner), lifecycleOfRow(row, now)
		changed := changedWords(was, row)
		if kind == "edit" && before == after && len(changed) == 0 {
			return nil, &model.RuleRefused{Msg: fmt.Sprintf("%s holds these values already", id), Hint: "nothing to do"}
		}
		entry := model.HistoryEntry{Kind: kind, Entity: "rule:" + string(id), Before: &before, After: after, Changed: changed, Decision: target.decision}
		return b.plan(ctx, sg, ruleChange{command: command(), summary: kind + " " + string(id), rule: row, entry: entry, writes: writes})
	}
	return nil, &model.RuleRefused{Msg: fmt.Sprintf("there is no rule %s", id), Hint: "list the rules with gragas status"}
}

// rowWrites are the table writes of a change: rules.jsonl with the row in
// place of line at, when it moved, and rule_tags.jsonl when to names another
// owner than owner. The second answer is the owner after the change.
func (b *ruleStoreBook) rowWrites(lines [][]byte, at int, row model.StoredRule, owner string, to *string) ([]model.RuleWrite, string, error) {
	fresh, err := jsonl.Marshal(row)
	if err != nil {
		return nil, "", fmt.Errorf("write the rule's line: %w", err)
	}
	var writes []model.RuleWrite
	if !bytes.Equal(fresh, lines[at]) {
		lines[at] = fresh
		writes = append(writes, model.RuleWrite{Path: below(b.dir, ruleStoreRules), Data: bytes.Join(lines, nil), Before: digestOrNone(b.rules)})
	}
	if to == nil || *to == owner {
		return writes, owner, nil
	}
	tags, err := b.retag(row.RuleID, *to)
	if err != nil {
		return nil, "", err
	}
	return append(writes, tags), *to, nil
}

// plan numbers and chains the entry, loads the rulebook as the plan would
// leave it, and answers the plan.
func (b *ruleStoreBook) plan(ctx context.Context, sg ruleSigned, ch ruleChange) (*model.RuleStorePlan, error) {
	p, who, at := sg.p, sg.who, sg.at
	command, summary, rule, entry, writes := ch.command, ch.summary, ch.rule, ch.entry, ch.writes
	chain := release.ReadFile(b.history)
	entry.Format, entry.Number, entry.Previous = model.FormatVersion, chain.Next(), chain.Last()
	entry.Who, entry.When = who, at.UTC().Format("2006-01-02T15:04:05Z")
	var data []byte
	for _, w := range writes {
		data = append(data, w.Data...)
	}
	h := sha256Of(command, data)
	entry.Plan, entry.Command = h, command
	line, err := jsonl.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry: %w", err)
	}
	writes = append(writes, model.RuleWrite{Path: below(b.dir, ruleStoreHistory), Data: line, Append: true, Before: digestOrNone(b.history)})
	if err := b.loads(ctx, p, writes); err != nil {
		return nil, err
	}
	return &model.RuleStorePlan{Command: command, Summary: summary, Rule: rule, Entry: entry, Writes: writes, Digest: h}, nil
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
		return &model.RuleRefused{Msg: "the rulebook would not hold: " + err.Error(), Hint: "nothing was written; fix what it names"}
	}
	return nil
}

func withWrite(data []byte, w model.RuleWrite) []byte {
	if !w.Append {
		return w.Data
	}
	return append(bytes.Clone(data), w.Data...)
}
