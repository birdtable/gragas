package coreapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The two tables a rule command changes; rule new adds to ids.lock too, where
// the rulebook has it.
const (
	ruleStoreRules   = "rules.jsonl"
	ruleStoreHistory = "history.jsonl"
)

// isRuleSlug is whether s is a lower-case letter, then lower-case letters,
// digits and hyphens: the form of a part's and a concern's name.
func isRuleSlug(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'a' && c <= 'z' || i > 0 && (c >= '0' && c <= '9' || c == '-') {
			continue
		}
		return false
	}
	return s != ""
}

// ErrRuleUnsaid is a rule plan that was not made, since no line can hold its
// command's words. The error that matches it says why, with each name of the
// names list hidden.
var ErrRuleUnsaid = errors.New("no line can hold the command's words")

// ruleUnsaid is ErrRuleUnsaid with its reason, which is all it says.
type ruleUnsaid struct{ why error }

func (e *ruleUnsaid) Error() string   { return e.why.Error() }
func (e *ruleUnsaid) Unwrap() []error { return []error{ErrRuleUnsaid, e.why} }

// ruleTarget is the rule a plan changes, the kind of its entry and its
// command's words. owner, when not nil, is who is to answer for the rule.
type ruleTarget struct {
	id    model.RuleID
	kind  string
	argv  []string
	owner *string
	// decision is the slug of the decision a step stands on, "" for none.
	decision string
}

// ruleChange is a plan before it is numbered: its command's words and its
// summary, the rule's row, the entry that records it, the file writes that
// make it, and the lines of the tables that change.
type ruleChange struct {
	argv    []string
	summary string
	rule    model.StoredRule
	entry   model.HistoryEntry
	writes  []model.RuleWrite
	moved   []movedLine
}

// movedLine is one line of a table as a change finds it and leaves it: was is
// nil for a line that is added, is for one that is taken away.
type movedLine struct {
	file    string
	was, is []byte
}

// ruleStoreBook is the rulebook as a rule command reads it: the bytes of the
// two tables it may change, the store loaded over every file of the book, and
// the names list its plan is shown through, nil for none. who makes the
// change, and record makes the line its plan and its entry keep.
type ruleStoreBook struct {
	root model.Root
	// dir is the rulebook's folder below root, "" for root itself.
	dir     string
	who     string
	record  Liner
	files   map[string][]byte
	rules   []byte
	history []byte
	names   *format.Names
	notice  string
}

// PlanRuleNew plans a draft rule, the next of its concern: one line for
// rules.jsonl and one entry for history.jsonl. The rulebook with the line is
// loaded through the store before the plan is answered, so a plan that would
// break the rulebook is refused here and never shown.
//
// Like each rule plan it reads the Root and the NamesFile of ask, whose names
// the rows it shows hide. who is the person the entry names. record makes the
// line the plan, its journal and its entry keep of the command's words, and
// words it gives no line for make no plan (ErrRuleUnsaid).
func PlanRuleNew(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.NewStoredRule) (*model.RuleStorePlan, error) {
	for _, s := range []string{req.Part, req.Concern} {
		if !isRuleSlug(s) {
			return nil, &model.RuleRefused{Msg: fmt.Sprintf("%q is not a slug", s), Hint: "give the part and the concern as lower-case words joined by hyphens, as --concern part.concern"}
		}
	}
	if strings.TrimSpace(req.Statement) == "" || strings.ContainsAny(req.Statement, "\r\n") {
		return nil, &model.RuleRefused{Msg: "the statement is one sentence on one line", Hint: "give it as --statement"}
	}
	if !validStrength(req.Strength) {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("the strength %q is not must, should or may", req.Strength), Hint: "give --strength must, should or may"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	if err := b.hasPart(req.Part); err != nil {
		return nil, err
	}
	rows, err := b.rows()
	if err != nil {
		return nil, err
	}
	locked, hasLock, err := b.issued(p, ask.Root)
	if err != nil {
		return nil, err
	}
	prefix := req.Part + "." + req.Concern + "."
	next := nextNumber(prefix, rows, strings.Fields(string(locked)))
	rule := model.StoredRule{RuleID: model.RuleID(prefix + strconv.Itoa(next)), Statement: req.Statement, Strength: req.Strength, Status: model.Proposed, Origin: model.Authored}
	line, err := jsonl.Marshal(rule)
	if err != nil {
		return nil, fmt.Errorf("write the rule's line: %w", err)
	}
	entry := model.HistoryEntry{Kind: "new", Entity: "rule:" + string(rule.RuleID), After: model.Lifecycle{Status: rule.Status}, Changed: changedWords(model.StoredRule{}, rule)}
	w := model.RuleWrite{Path: below(b.dir, ruleStoreRules), Data: line, Append: true, Before: digestOrNone(b.rules)}
	argv := []string{"gragas", "rule", "new", "--concern", req.Part + "." + req.Concern, "--statement", req.Statement, "--strength", string(req.Strength)}
	writes, moved := []model.RuleWrite{w}, []movedLine{{file: ruleStoreRules, is: line}}
	if hasLock {
		listed := []byte(string(rule.RuleID) + "\n")
		writes = append(writes, model.RuleWrite{Path: below(b.dir, format.LockFile), Data: listed, Append: true, Before: digestOrNone(locked)})
		moved = append(moved, movedLine{file: format.LockFile, is: listed})
	}
	return b.plan(ctx, p, ruleChange{argv: argv, summary: "add the draft rule " + string(rule.RuleID), rule: rule, entry: entry, writes: writes, moved: moved})
}

// issued is the book's ids file, and whether the book has one.
func (b *ruleStoreBook) issued(p port.Ports, root model.Root) ([]byte, bool, error) {
	data, err := p.Tree.Read(root, below(b.dir, format.LockFile))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, fmt.Errorf("read %s: %w", format.LockFile, err)
	}
	return data, true, nil
}

// nextNumber is the number after the highest that an id of prefix has, among
// the rules and the listed ids: an id listed is issued, whether a rule still
// has its line or not.
func nextNumber(prefix string, rows []model.StoredRule, listed []string) int {
	for _, r := range rows {
		listed = append(listed, string(r.RuleID))
	}
	next := 1
	for _, id := range listed {
		if n, ok := strings.CutPrefix(id, prefix); ok {
			if i, err := strconv.Atoi(n); err == nil && i >= next {
				next = i + 1
			}
		}
	}
	return next
}

// PlanRuleEdit plans a change of a rule's statement, strength, owner or dates:
// the rule's line in rules.jsonl, or for the owner its line in rule_tags.jsonl,
// is rewritten where it is, every other line stays byte for byte, and one entry
// records it.
func PlanRuleEdit(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.EditStoredRule) (*model.RuleStorePlan, error) {
	if req.Statement == nil && req.Strength == nil && req.Owner == nil && req.ReviewBy == nil && req.ZeroBy == nil {
		return nil, &model.RuleRefused{Msg: "nothing to change", Hint: "give --statement, --strength, --rule-owner, --review-by or --zero-by"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "rule", "edit", string(req.ID)}
	strength := (*string)(req.Strength)
	for _, f := range []struct {
		flag string
		give *string
	}{{"--statement", req.Statement}, {"--strength", strength}, {"--rule-owner", req.Owner}, {"--review-by", req.ReviewBy}, {"--zero-by", req.ZeroBy}} {
		if f.give != nil {
			argv = append(argv, f.flag, *f.give)
		}
	}
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "edit", argv: argv, owner: req.Owner}, func(r *model.StoredRule) error {
		return editRow(r, &req)
	})
}

// PlanRuleRetire plans the retirement of a rule: its status becomes retired,
// its line and its id stay, and one entry records the step from the status it
// had.
func PlanRuleRetire(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.RetireStoredRule) (*model.RuleStorePlan, error) {
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "rule", "retire", string(req.ID)}
	if req.ReplacedBy != "" {
		argv = append(argv, "--replaced-by", string(req.ReplacedBy))
	}
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "retire", argv: argv}, func(r *model.StoredRule) error {
		if r.Status == model.Retired {
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired already", r.RuleID), Hint: "nothing to do"}
		}
		r.Status = model.Retired
		if req.ReplacedBy != "" {
			r.ReplacedBy = &req.ReplacedBy
		}
		return nil
	})
}

// ApplyRuleStore writes a plan: its tables first, then the entry, all in one
// run of the file journal (architecture 5, step 8). A file that is no longer
// what the plan read is refused and nothing is written over it. A write that
// fails rolls the run back, so each file is as the plan read it and a rule
// line never stays without its entry; a run killed between two of the files is
// open in the journal, and recover rolls it back. A roll-back that fails is
// joined to the cause.
func ApplyRuleStore(ctx context.Context, p port.Ports, root model.Root, plan *model.RuleStorePlan) error {
	return applyWrites(ctx, p, root, journalled{kind: "rule", command: plan.Command, plan: string(plan.Digest)}, plan.Writes)
}

// journalled is what the file journal keeps of a run of writes: the kind that
// names the run, its command and the digest of its plan.
type journalled struct{ kind, command, plan string }

// applyWrites writes each file of writes in one run of the file journal.
func applyWrites(ctx context.Context, p port.Ports, root model.Root, said journalled, writes []model.RuleWrite) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("apply the %s plan: %w", said.kind, err)
	}
	before := make([][]byte, len(writes))
	for i, w := range writes {
		cur, err := p.Tree.Read(root, w.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", w.Path, err)
		}
		if digestOrNone(cur) != w.Before {
			return &model.RuleRefused{Msg: w.Path + " changed since the plan was made", Hint: "run the command again to plan it afresh"}
		}
		before[i] = cur
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: said.command, Plan: said.plan})
	if err != nil {
		return fmt.Errorf("the %s run could not be journalled: %w", said.kind, err)
	}
	run := fmt.Sprintf("%s-%d-%s", said.kind, p.Clock.Now().UnixNano(), digest.Hex([]byte(said.command))[:8])
	ch, err := p.FileJournal.Begin(root, run, extra)
	if err != nil {
		return fmt.Errorf("the %s run could not be journalled: %w", said.kind, err)
	}
	for i, w := range writes {
		if err := writePlanned(ch, w, before[i]); err != nil {
			err = fmt.Errorf("write %s: %w", w.Path, err)
			if back := ch.RollBack(); back != nil {
				err = errors.Join(err, fmt.Errorf("the %s run could not be rolled back: %w", said.kind, back))
			}
			return err
		}
	}
	if err := ch.Done(); err != nil {
		err = fmt.Errorf("the %s run could not be ended: %w", said.kind, err)
		if back := ch.RollBack(); back != nil {
			err = errors.Join(err, fmt.Errorf("the %s run could not be rolled back: %w", said.kind, back))
		}
		return err
	}
	return nil
}

// writePlanned puts one write of the plan in place through the run, the file
// replaced only while it holds what the plan read. The plan was read from this
// file's bytes, which the digest check holds, so a line goes after them whole.
func writePlanned(ch port.FileChange, w model.RuleWrite, was []byte) error {
	holds := ""
	if was != nil {
		holds = digest.Hex(was)
	}
	if !w.Append {
		return ch.Replace(w.Path, w.Data, holds)
	}
	whole := bytes.Clone(was)
	if len(whole) > 0 && !bytes.HasSuffix(whole, []byte("\n")) {
		whole = append(whole, '\n') // a torn last line is ended first
	}
	return ch.Replace(w.Path, append(whole, w.Data...), holds)
}

func validStrength(s model.Strength) bool { return slices.Contains(model.Strengths(), s) }
