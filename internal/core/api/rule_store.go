package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The history a rule command adds its entry to, beside the rule's line; rule new
// adds to ids.lock too, where the rulebook has it.
const ruleStoreHistory = "history.jsonl"

// concernDimension is the dimension a rule's concern tag is of.
const concernDimension = "concern"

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
	argv []string
	// kept is the words the history keeps, where they are not argv.
	kept    []string
	summary string
	rule    model.StoredRule
	entry   model.HistoryEntry
	writes  []model.RuleWrite
	moved   []movedLine
	// copies is set where the writes hold files copied from outside.
	copies bool
}

// movedLine is one line of a table as a change finds it and leaves it: was is
// nil for a line that is added, is for one that is taken away.
type movedLine struct {
	file    string
	was, is []byte
}

// ruleStoreBook is the rulebook as a rule command reads it: the files the store
// loads it from, each rule file by its path below the book, the history, and the
// names list its plan is shown through, nil for none. who makes the change, and
// record makes the line its plan and its entry keep.
type ruleStoreBook struct {
	root model.Root
	// dir is the rulebook's folder below root, "" for root itself.
	dir     string
	who     string
	record  Liner
	files   []model.StoreFile
	rules   map[string][]byte
	history []byte
	names   *format.Names
	notice  string
}

// PlanRuleNew plans a draft rule, the next of its concern: one line for its
// concern's file and one entry for history.jsonl. The rulebook with the line is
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
	locked, hasLock, err := b.issued(p, ask.Root)
	if err != nil {
		return nil, err
	}
	rule, file, err := b.draft(req, strings.Fields(string(locked)))
	if err != nil {
		return nil, err
	}
	if err := b.citing(&rule, req.Sources); err != nil {
		return nil, err
	}
	line, err := writeRuleLine(rule)
	if err != nil {
		return nil, err
	}
	entry := model.HistoryEntry{Kind: "new", Entity: "rule:" + string(rule.ID), After: model.Lifecycle{Status: rule.Status}, Changed: changedWords(ruleLine{}, rule)}
	w := model.RuleWrite{Path: below(b.dir, file), Data: line, Append: true, Before: digestOrNone(b.rules[file])}
	argv := []string{"gragas", "rule", "new", "--concern", req.Part + "." + req.Concern, "--statement", req.Statement, "--strength", string(req.Strength)}
	for _, ref := range req.Sources {
		argv = append(argv, "--source", ref)
	}
	writes, moved := []model.RuleWrite{w}, []movedLine{{file: file, is: line}}
	if hasLock {
		listed := []byte(string(rule.ID) + "\n")
		writes = append(writes, model.RuleWrite{Path: below(b.dir, format.LockFile), Data: listed, Append: true, Before: digestOrNone(locked)})
		moved = append(moved, movedLine{file: format.LockFile, is: listed})
	}
	return b.plan(ctx, p, ruleChange{argv: argv, summary: "add the draft rule " + string(rule.ID), rule: storedOf(rule), entry: entry, writes: writes, moved: moved})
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

// draft is the new rule req asks for and the file its line goes to: the next
// number of its concern after every rule's and every id of listed, which is
// issued whether a rule still has its line or not. The part's folder says the
// layer, so a part with no rule file has no place yet.
func (b *ruleStoreBook) draft(req model.NewStoredRule, listed []string) (ruleLine, string, error) {
	if err := b.eachLine(func(r ruleAt) bool {
		listed = append(listed, string(r.rule.ID))
		return false
	}); err != nil {
		return ruleLine{}, "", err
	}
	prefix := req.Part + "." + req.Concern + "."
	next := 1
	for _, id := range listed {
		if n, ok := strings.CutPrefix(id, prefix); ok {
			if i, err := strconv.Atoi(n); err == nil && i >= next {
				next = i + 1
			}
		}
	}
	layer := ""
	for _, p := range slices.Sorted(maps.Keys(b.rules)) {
		if steps := strings.Split(p, "/"); steps[1] == req.Part {
			layer = steps[0]
			break
		}
	}
	if layer == "" {
		return ruleLine{}, "", &model.RuleRefused{
			Msg:  textSaid(b.names, fmt.Sprintf("the part %q has no rule file yet, so its layer is not known", req.Part)),
			Hint: "add the empty file <layer>/" + b.names.Mask(req.Part) + "/rules/<concern>.jsonl, then run this again",
		}
	}
	concerns, err := b.tagsOf(concernDimension)
	if err != nil {
		return ruleLine{}, "", err
	}
	tags := []string{layer, req.Part}
	if concern := req.Part + "." + req.Concern; concerns[concern] {
		tags = append(tags, concern)
	}
	slices.Sort(tags)
	rule := ruleLine{ID: model.RuleID(prefix + strconv.Itoa(next)), Statement: req.Statement, Strength: req.Strength, Status: model.Proposed, Origin: model.Authored, Tags: tags}
	return rule, path.Join(layer, req.Part, "rules", req.Concern+".jsonl"), nil
}

// PlanRuleEdit plans a change of a rule's statement, strength, owner or dates:
// the rule's line is rewritten where it is, the owner among its tags, every other
// line stays byte for byte, and one entry records it.
func PlanRuleEdit(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.EditStoredRule) (*model.RuleStorePlan, error) {
	if req.Statement == nil && req.Strength == nil && req.Owner == nil && req.ReviewBy == nil && req.ZeroBy == nil && len(req.Sources) == 0 {
		return nil, &model.RuleRefused{Msg: "nothing to change", Hint: "give --statement, --strength, --rule-owner, --review-by, --zero-by or --source"}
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
	for _, ref := range req.Sources {
		argv = append(argv, "--source", ref)
	}
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "edit", argv: argv, owner: req.Owner}, func(r *ruleLine) error {
		if err := b.citing(r, req.Sources); err != nil {
			return err
		}
		return editRow(r, &req)
	})
}

// PlanRuleRetire plans the retirement of a rule: its status becomes retired,
// its line and its id stay, and one entry records the step from the status it
// had. A reason, on one line, stands in the entry's command; none is asked.
func PlanRuleRetire(ctx context.Context, p port.Ports, ask model.ChangeAsk, who string, record Liner, req model.RetireStoredRule) (*model.RuleStorePlan, error) {
	if req.Reason != "" && (strings.TrimSpace(req.Reason) == "" || strings.ContainsAny(req.Reason, "\r\n")) {
		return nil, &model.RuleRefused{Msg: "a retirement's reason is on one line", Hint: "give it as --reason, or leave it out"}
	}
	b, err := readRuleBook(p, ask, who, record)
	if err != nil {
		return nil, err
	}
	argv := []string{"gragas", "rule", "retire", string(req.ID)}
	if req.ReplacedBy != "" {
		argv = append(argv, "--replaced-by", string(req.ReplacedBy))
	}
	if req.Reason != "" {
		argv = append(argv, "--reason", req.Reason)
	}
	return b.rewrite(ctx, p, ruleTarget{id: req.ID, kind: "retire", argv: argv}, func(r *ruleLine) error {
		if r.Status == model.Retired {
			return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired already", r.ID), Hint: "nothing to do"}
		}
		r.Status = model.Retired
		if req.ReplacedBy != "" {
			r.ReplacedBy = req.ReplacedBy
		}
		return nil
	})
}

func validStrength(s model.Strength) bool { return slices.Contains(model.Strengths(), s) }
