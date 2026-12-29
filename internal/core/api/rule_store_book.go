package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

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

// readRuleBook finds the rulebook of tables below the folder asked in and reads,
// through the Tree, what the store loads it from, each rule file on its own and
// the history, and the names list through the Owned port. A list that may not
// be used ends the plan before a row is read.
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
	b := &ruleStoreBook{root: root, dir: at.dir, who: who, record: record, rules: map[string][]byte{}, names: names, notice: notice}
	if b.files, err = format.StoreFiles(p.Tree, root, b.dir, contract.MaxDocument); err != nil {
		return nil, maskErr(names, err)
	}
	entries, err := p.Tree.List(root, b.dir, model.Every)
	if err != nil {
		return nil, fmt.Errorf("list the rulebook: %w", err)
	}
	for _, e := range entries {
		if e.Dir || !format.RuleFile(b.dir, e.Path) {
			continue
		}
		data, err := p.Tree.ReadWithin(root, e.Path, format.MaxTableFile, port.SoleName)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", e.Path, err)
		}
		b.rules[strings.TrimPrefix(e.Path, below(b.dir, ""))] = data
	}
	data, err := p.Tree.Read(root, below(b.dir, ruleStoreHistory))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", ruleStoreHistory, err)
	}
	b.history = data
	return b, nil
}

// file is what the store loads under name, nil when the book has no such file.
func (b *ruleStoreBook) file(name string) []byte {
	for _, f := range b.files {
		if f.Name == name {
			return f.Data
		}
	}
	return nil
}

// ruleAt is one rule's line and where it is: the file, relative to the book,
// its lines and the line's place among them.
type ruleAt struct {
	path  string
	lines [][]byte
	at    int
	rule  ruleLine
}

// eachLine calls see with each rule's line, the files in the order of their
// names, until see answers true.
func (b *ruleStoreBook) eachLine(see func(ruleAt) bool) error {
	for _, p := range slices.Sorted(maps.Keys(b.rules)) {
		lines := bytes.SplitAfter(b.rules[p], []byte("\n"))
		for i, line := range lines {
			if len(bytes.TrimSpace(line)) == 0 {
				continue
			}
			rule, err := readRuleLine(line)
			if err != nil {
				return maskErr(b.names, fmt.Errorf("%s line %d: %w", p, i+1, err))
			}
			if see(ruleAt{p, lines, i, rule}) {
				return nil
			}
		}
	}
	return nil
}

// find is the line of the rule id.
func (b *ruleStoreBook) find(id model.RuleID) (ruleAt, error) {
	var found ruleAt
	err := b.eachLine(func(r ruleAt) bool {
		if r.rule.ID == id {
			found = r
		}
		return found.path != ""
	})
	if err == nil && found.path == "" {
		err = &model.RuleRefused{Msg: fmt.Sprintf("there is no rule %s", id), Hint: "list the rules with gragas status"}
	}
	return found, err
}

// rewrite plans the change of one existing rule's line in place.
func (b *ruleStoreBook) rewrite(ctx context.Context, p port.Ports, target ruleTarget, change func(*ruleLine) error) (*model.RuleStorePlan, error) {
	id, kind := target.id, target.kind
	found, err := b.find(id)
	if err != nil {
		return nil, err
	}
	was, row := found.rule, found.rule
	owner, err := b.ownerOf(was)
	if err != nil {
		return nil, err
	}
	if err := change(&row); err != nil {
		return nil, err
	}
	now := owner
	if target.owner != nil && *target.owner != owner {
		if err := b.retag(&row, *target.owner); err != nil {
			return nil, err
		}
		now = *target.owner
	}
	writes, moved, err := b.lineWrites(found, row)
	if err != nil {
		return nil, err
	}
	before, after := lifecycleOfLine(was, owner), lifecycleOfLine(row, now)
	changed := changedWords(was, row)
	if kind == "edit" && before == after && len(changed) == 0 {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("%s holds these values already", id), Hint: "nothing to do"}
	}
	entry := model.HistoryEntry{Kind: kind, Entity: "rule:" + string(id), Before: &before, After: after, Changed: changed, Decision: target.decision}
	return b.plan(ctx, p, ruleChange{argv: target.argv, summary: kind + " " + string(id), rule: storedOf(row), entry: entry, writes: writes, moved: moved})
}

// lineWrites is the write of found's file with row's line in place of the one
// found, and the line it moves, both empty when the line is the same.
func (b *ruleStoreBook) lineWrites(found ruleAt, row ruleLine) ([]model.RuleWrite, []movedLine, error) {
	fresh, err := writeRuleLine(row)
	if err != nil {
		return nil, nil, err
	}
	was := found.lines[found.at]
	if bytes.Equal(fresh, was) {
		return nil, nil, nil
	}
	lines := slices.Clone(found.lines)
	lines[found.at] = fresh
	write := model.RuleWrite{Path: below(b.dir, found.path), Data: bytes.Join(lines, nil), Before: digestOrNone(b.rules[found.path])}
	return []model.RuleWrite{write}, []movedLine{{found.path, was, fresh}}, nil
}

// plan numbers and chains the entry, loads the rulebook as the plan would
// leave it, and answers the plan.
func (b *ruleStoreBook) plan(ctx context.Context, p port.Ports, ch ruleChange) (*model.RuleStorePlan, error) {
	entry := ch.entry
	kept := ch.argv
	if ch.kept != nil {
		kept = ch.kept
	}
	command, err := b.record(kept)
	if err != nil {
		return nil, b.unsaid(kept)
	}
	chain := release.ReadFile(b.history)
	entry.Format, entry.Number, entry.Previous = model.FormatVersion, chain.Next(), chain.Last()
	entry.Who, entry.When = b.who, p.Clock.Now().UTC().Format("2006-01-02T15:04:05Z")
	// A review writes nothing but its line, so its plan is of the digest it is of.
	// No other change has one, and its plan is of its writes alone.
	h := sha256Of(command, append(planBytes(ch.writes, ch.copies), entry.Reviewed...))
	entry.Plan, entry.Command = h, command
	line, err := jsonl.Marshal(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry: %w", err)
	}
	writes := append(ch.writes, model.RuleWrite{Path: below(b.dir, ruleStoreHistory), Data: line, Append: true, Before: digestOrNone(b.history)})
	if err := b.loads(ctx, p, writes); err != nil {
		return nil, err
	}
	told, err := b.told(kept, entry)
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
	return &ruleUnsaid{why: errors.New("a word of the command holds a name of the names list or a login, with a character no line to paste can carry")}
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

// hidden is argv with each login and each name of the list hidden in its words.
func (b *ruleStoreBook) hidden(argv []string) []string {
	out := make([]string, len(argv))
	for i, w := range argv {
		out[i] = textSaid(b.names, w)
	}
	return out
}

func sha256Of(command string, data []byte) model.Digest {
	return model.Digest(digest.Prefixed(append([]byte(command+"\n"), data...)))
}

// loads loads the store over the rulebook as the writes would leave it, so a
// plan that breaks a key or a table check is refused before it is shown.
func (b *ruleStoreBook) loads(ctx context.Context, p port.Ports, writes []model.RuleWrite) error {
	rules := maps.Clone(b.rules)
	for _, w := range writes {
		rel := strings.TrimPrefix(w.Path, below(b.dir, ""))
		if format.RuleFile(b.dir, w.Path) {
			rules[rel] = withWrite(rules[rel], w)
		}
	}
	lines := model.StoreFile{Name: format.RuleLinesFile}
	for _, name := range slices.Sorted(maps.Keys(rules)) {
		data := rules[name]
		if len(data) > 0 && !bytes.HasSuffix(data, []byte("\n")) {
			data = append(bytes.Clone(data), '\n')
		}
		lines.Data = append(lines.Data, data...)
		lines.From = append(lines.From, model.FileLines{Path: name, Lines: bytes.Count(data, []byte("\n"))})
	}
	files := slices.DeleteFunc(slices.Clone(b.files), func(f model.StoreFile) bool { return path.Base(f.Name) == format.RuleLinesFile })
	files = append(files, lines)
	for _, w := range writes {
		if rel := strings.TrimPrefix(w.Path, below(b.dir, "")); rel == sourcesFile || rel == decisionsFile || rel == toolsFile {
			files = withRecord(files, rel, w)
		}
		if w.Path == below(b.dir, format.RulebookFile) {
			files = withRecord(files, format.RulebookRowFile, model.RuleWrite{Data: oneRowLine(w.Data)})
		}
	}
	if err := ValidateRulebook(ctx, p.Store, files); err != nil {
		return &model.RuleRefused{Msg: textSaid(b.names, "the rulebook would not hold: "+err.Error()), Hint: "nothing was written; fix what it names"}
	}
	return nil
}

func withWrite(data []byte, w model.RuleWrite) []byte {
	if !w.Append {
		return w.Data
	}
	whole := bytes.Clone(data)
	if len(whole) > 0 && !bytes.HasSuffix(whole, []byte("\n")) {
		whole = append(whole, '\n')
	}
	return append(whole, w.Data...)
}
