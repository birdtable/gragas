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

// ruleTarget is the rule a plan changes, the kind of its entry and its command's words.
type ruleTarget struct {
	id        model.RuleID
	kind, cmd string
}

// ruleChange is a plan before it is numbered: its command and summary, the
// rule's row, the entry that records it and the file write that makes it.
type ruleChange struct {
	command, summary string
	rule             model.StoredRule
	entry            model.HistoryEntry
	w                model.RuleWrite
}

// ruleStoreBook is the rulebook as a rule command reads it: the bytes of the
// two files it may change, and the store loaded over every file of the book.
type ruleStoreBook struct {
	root    model.Root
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
	entry := model.HistoryEntry{Kind: "new", Entity: "rule:" + string(rule.RuleID), After: model.Lifecycle{Status: rule.Status}}
	w := model.RuleWrite{Path: ruleStoreRules, Data: line, Append: true, Before: digestOrNone(b.rules)}
	return b.plan(ctx, ruleSigned{p, who, at}, ruleChange{command: "rule new --part " + req.Part + " --concern " + req.Concern + " --strength " + string(req.Strength) + " --statement " + strconv.Quote(req.Statement), summary: "add the draft rule " + string(rule.RuleID), rule: rule, entry: entry, w: w})
}

// PlanRuleEdit plans a change of a rule's statement or strength: the rule's
// line in rules.jsonl is rewritten where it is, every other line stays byte for
// byte, and one entry records it.
func PlanRuleEdit(ctx context.Context, p port.Ports, root model.Root, who string, at time.Time, req model.EditStoredRule) (*model.RuleStorePlan, error) {
	if req.Statement == nil && req.Strength == nil {
		return nil, &model.RuleRefused{Msg: "nothing to change", Hint: "give --statement or --strength"}
	}
	b, err := readRuleBook(p, root)
	if err != nil {
		return nil, err
	}
	cmd := "rule edit " + string(req.ID)
	return b.rewrite(ctx, ruleSigned{p, who, at}, ruleTarget{req.ID, "edit", cmd}, func(r *model.StoredRule) error {
		if req.Statement != nil {
			if strings.TrimSpace(*req.Statement) == "" || strings.ContainsAny(*req.Statement, "\r\n") {
				return &model.RuleRefused{Msg: "the statement is one sentence on one line", Hint: "give it as --statement"}
			}
			r.Statement = *req.Statement
			cmd += " --statement " + strconv.Quote(*req.Statement)
		}
		if req.Strength != nil {
			if !validStrength(*req.Strength) {
				return &model.RuleRefused{Msg: fmt.Sprintf("the strength %q is not must, should or may", *req.Strength), Hint: "give --strength must, should or may"}
			}
			r.Strength = *req.Strength
			cmd += " --strength " + string(*req.Strength)
		}
		return nil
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
	return b.rewrite(ctx, ruleSigned{p, who, at}, ruleTarget{req.ID, "retire", cmd}, func(r *model.StoredRule) error {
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

// ApplyRuleStore writes a plan: rules.jsonl first, then the entry. A file that
// is no longer what the plan read is refused and nothing is written over it. A
// write that fails puts back the file it failed on and each file already
// written, as the plan read it, each by a whole-file Replace, so a rule line
// never stays without its entry; when a file cannot be put back the error names
// it.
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
	for i, w := range plan.Writes {
		err := writePlanned(p, root, w, before[i])
		if err != nil {
			err = fmt.Errorf("write %s: %w", w.Path, err)
			for j := i; j >= 0; j-- {
				if back := putBack(p, root, plan.Writes[j], before[j]); back != nil {
					err = errors.Join(err, fmt.Errorf("put back %s: %w", plan.Writes[j].Path, back))
				}
			}
			return err
		}
	}
	return nil
}

// writePlanned puts one write of the plan in place. The writer has no append: the
// plan was read from this file's bytes, which the digest check holds, so a line
// goes after them whole.
func writePlanned(p port.Ports, root model.Root, w model.RuleWrite, was []byte) error {
	if !w.Append {
		return p.Writer.Replace(root, w.Path, w.Data)
	}
	whole := bytes.Clone(was)
	if len(whole) > 0 && !bytes.HasSuffix(whole, []byte("\n")) {
		whole = append(whole, '\n') // a torn last line is ended first
	}
	return p.Writer.Replace(root, w.Path, append(whole, w.Data...))
}

// putBack returns a file a plan wrote to what the plan read: its bytes, or no
// file when there was none.
func putBack(p port.Ports, root model.Root, w model.RuleWrite, was []byte) error {
	if was == nil {
		return p.Writer.Remove(root, w.Path)
	}
	return p.Writer.Replace(root, w.Path, was)
}

func validStrength(s model.Strength) bool { return slices.Contains(model.Strengths(), s) }
