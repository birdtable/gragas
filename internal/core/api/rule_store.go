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
	"time"

	"github.com/birdtable/go-files/jsonl"
	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The two files a rule command changes.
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

// ruleSigned is what stamps a plan: the ports that check it, who made it and when.
type ruleSigned struct {
	p   port.Ports
	who string
	at  time.Time
}

// ruleTarget is the rule a plan changes, the kind of its entry and its
// command's words. owner, when not nil, is who is to answer for the rule.
type ruleTarget struct {
	id        model.RuleID
	kind, cmd string
	owner     *string
	// decision is the slug of the decision a step stands on, "" for none.
	decision string
}

// ruleChange is a plan before it is numbered: its command and summary, the
// rule's row, the entry that records it and the file writes that make it.
type ruleChange struct {
	command, summary string
	rule             model.StoredRule
	entry            model.HistoryEntry
	writes           []model.RuleWrite
}

// ruleStoreBook is the rulebook as a rule command reads it: the bytes of the
// two files it may change, and the store loaded over every file of the book.
type ruleStoreBook struct {
	root model.Root
	// dir is the rulebook's folder below root, "" for root itself.
	dir     string
	files   map[string][]byte
	rules   []byte
	history []byte
}

// PlanRuleNew plans a draft rule, the next of its concern: one line for
// rules.jsonl and one entry for history.jsonl. The rulebook with the line is
// loaded through the store before the plan is answered, so a plan that would
// break the rulebook is refused here and never shown.
func PlanRuleNew(ctx context.Context, p port.Ports, root model.Root, who string, at time.Time, req model.NewStoredRule) (*model.RuleStorePlan, error) {
	for _, s := range []string{req.Part, req.Concern} {
		if !isRuleSlug(s) {
			return nil, &model.RuleRefused{Msg: fmt.Sprintf("%q is not a slug", s), Hint: "give the part and the concern as lower-case words joined by hyphens, as --part and --concern"}
		}
	}
	if strings.TrimSpace(req.Statement) == "" || strings.ContainsAny(req.Statement, "\r\n") {
		return nil, &model.RuleRefused{Msg: "the statement is one sentence on one line", Hint: "give it as --statement"}
	}
	if !validStrength(req.Strength) {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("the strength %q is not must, should or may", req.Strength), Hint: "give --strength must, should or may"}
	}
	b, err := readRuleBook(p, root)
	if err != nil {
		return nil, err
	}
	rows, err := b.rows()
	if err != nil {
		return nil, err
	}
	prefix := req.Part + "." + req.Concern + "."
	next := 1
	for _, r := range rows {
		if n, ok := strings.CutPrefix(string(r.RuleID), prefix); ok {
			if i, err := strconv.Atoi(n); err == nil && i >= next {
				next = i + 1
			}
		}
	}
	rule := model.StoredRule{RuleID: model.RuleID(prefix + strconv.Itoa(next)), Statement: req.Statement, Strength: req.Strength, Status: model.Proposed, Origin: model.Authored}
	line, err := jsonl.Marshal(rule)
	if err != nil {
		return nil, fmt.Errorf("write the rule's line: %w", err)
	}
	entry := model.HistoryEntry{Kind: "new", Entity: "rule:" + string(rule.RuleID), After: model.Lifecycle{Status: rule.Status}, Changed: changedWords(model.StoredRule{}, rule)}
	w := model.RuleWrite{Path: below(b.dir, ruleStoreRules), Data: line, Append: true, Before: digestOrNone(b.rules)}
	return b.plan(ctx, ruleSigned{p, who, at}, ruleChange{command: "rule new --part " + req.Part + " --concern " + req.Concern + " --strength " + string(req.Strength) + " --statement " + strconv.Quote(req.Statement), summary: "add the draft rule " + string(rule.RuleID), rule: rule, entry: entry, writes: []model.RuleWrite{w}})
}

// PlanRuleEdit plans a change of a rule's statement, strength, owner or dates:
// the rule's line in rules.jsonl, or for the owner its line in rule_tags.jsonl,
// is rewritten where it is, every other line stays byte for byte, and one entry
// records it.
func PlanRuleEdit(ctx context.Context, p port.Ports, root model.Root, who string, at time.Time, req model.EditStoredRule) (*model.RuleStorePlan, error) {
	if req.Statement == nil && req.Strength == nil && req.Owner == nil && req.ReviewBy == nil && req.ZeroBy == nil {
		return nil, &model.RuleRefused{Msg: "nothing to change", Hint: "give --statement, --strength, --rule-owner, --review-by or --zero-by"}
	}
	b, err := readRuleBook(p, root)
	if err != nil {
		return nil, err
	}
	cmd := "rule edit " + string(req.ID)
	return b.rewrite(ctx, ruleSigned{p, who, at}, ruleTarget{id: req.ID, kind: "edit", cmd: cmd, owner: req.Owner}, func(r *model.StoredRule) error {
		return editRow(r, &req, &cmd)
	}, func() string { return cmd })
}

// PlanRuleRetire plans the retirement of a rule: its status becomes retired,
// its line and its id stay, and one entry records the step from the status it
// had.
func PlanRuleRetire(ctx context.Context, p port.Ports, root model.Root, who string, at time.Time, req model.RetireStoredRule) (*model.RuleStorePlan, error) {
	b, err := readRuleBook(p, root)
	if err != nil {
		return nil, err
	}
	cmd := "rule retire " + string(req.ID)
	if req.ReplacedBy != "" {
		cmd += " --replaced-by " + string(req.ReplacedBy)
	}
	return b.rewrite(ctx, ruleSigned{p, who, at}, ruleTarget{id: req.ID, kind: "retire", cmd: cmd}, func(r *model.StoredRule) error {
		if r.Status == model.Retired {
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired already", r.RuleID), Hint: "nothing to do"}
		}
		r.Status = model.Retired
		if req.ReplacedBy != "" {
			r.ReplacedBy = &req.ReplacedBy
		}
		return nil
	}, func() string { return cmd })
}

// ApplyRuleStore writes a plan: its tables first, then the entry, all in one
// run of the file journal (architecture 5, step 8). A file that is no longer
// what the plan read is refused and nothing is written over it. A write that
// fails rolls the run back, so each file is as the plan read it and a rule
// line never stays without its entry; a run killed between the two files is
// open in the journal, and recover rolls it back. A roll-back that fails is
// joined to the cause.
func ApplyRuleStore(ctx context.Context, p port.Ports, root model.Root, plan *model.RuleStorePlan) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("apply the rule plan: %w", err)
	}
	before := make([][]byte, len(plan.Writes))
	for i, w := range plan.Writes {
		cur, err := p.Tree.Read(root, w.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", w.Path, err)
		}
		if digestOrNone(cur) != w.Before {
			return &model.RuleRefused{Msg: w.Path + " changed since the plan was made", Hint: "run the command again to plan it afresh"}
		}
		before[i] = cur
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: plan.Command, Plan: string(plan.Digest)})
	if err != nil {
		return fmt.Errorf("the rule run could not be journalled: %w", err)
	}
	run := fmt.Sprintf("rule-%d-%s", p.Clock.Now().UnixNano(), digest.Hex([]byte(plan.Command))[:8])
	ch, err := p.FileJournal.Begin(root, run, extra)
	if err != nil {
		return fmt.Errorf("the rule run could not be journalled: %w", err)
	}
	for i, w := range plan.Writes {
		if err := writePlanned(ch, w, before[i]); err != nil {
			err = fmt.Errorf("write %s: %w", w.Path, err)
			if back := ch.RollBack(); back != nil {
				err = errors.Join(err, fmt.Errorf("the rule run could not be rolled back: %w", back))
			}
			return err
		}
	}
	if err := ch.Done(); err != nil {
		err = fmt.Errorf("the rule run could not be ended: %w", err)
		if back := ch.RollBack(); back != nil {
			err = errors.Join(err, fmt.Errorf("the rule run could not be rolled back: %w", back))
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

// commandWord is a value as the command line shows it: an empty one is quoted.
func commandWord(v string) string {
	if v == "" || strings.ContainsAny(v, " \t\"'") {
		return strconv.Quote(v)
	}
	return v
}

func validStrength(s model.Strength) bool { return slices.Contains(model.Strengths(), s) }
