package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/core/lifecycle"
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
	line, err := jsonLine(rule)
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
// is no longer what the plan read is refused and nothing is written over it.
func ApplyRuleStore(ctx context.Context, p port.Ports, root model.Root, plan *model.RuleStorePlan) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("apply the rule plan: %w", err)
	}
	for _, w := range plan.Writes {
		cur, err := p.Tree.Read(root, w.Path)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("read %s: %w", w.Path, err)
		}
		if digestOrNone(cur) != w.Before {
			return &model.RuleRefused{Msg: w.Path + " changed since the plan was made", Hint: "run the command again to plan it afresh"}
		}
	}
	for _, w := range plan.Writes {
		var err error
		if w.Append {
			err = p.Writer.Append(root, w.Path, bytes.TrimSuffix(w.Data, []byte("\n")))
		} else {
			err = p.Writer.Replace(root, w.Path, w.Data)
		}
		if err != nil {
			return fmt.Errorf("write %s: %w", w.Path, err)
		}
	}
	return nil
}

func validStrength(s model.Strength) bool { return slices.Contains(model.Strengths(), s) }

func digestOrNone(data []byte) model.Digest {
	if data == nil {
		return ""
	}
	return model.Digest(digest.Prefixed(data))
}

// readRuleBook reads every file of the rulebook the tables name, and the
// history, through the Tree.
func readRuleBook(p port.Ports, root model.Root) (*ruleStoreBook, error) {
	b := &ruleStoreBook{root: root, files: map[string][]byte{}}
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
	for i, line := range bytes.SplitAfter(b.rules, []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}
		var row model.StoredRule
		if err := readLine(line, &row); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", ruleStoreRules, i+1, err)
		}
		out = append(out, row)
	}
	return out, nil
}

// readLine reads one line of a JSON-lines file into v, and refuses a member v
// has no field for, and anything after the value.
func readLine(line []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(line))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return fmt.Errorf("read the line: %w", err)
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one value on the line")
	}
	return nil
}

// jsonLine is v as one line of a JSON-lines file: its members in the order of
// their names at every depth, no space, no escaped <, > or &, and a newline.
func jsonLine(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("write the line: %w", err)
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var tree any
	if err := d.Decode(&tree); err != nil {
		return nil, fmt.Errorf("order the line: %w", err)
	}
	var out bytes.Buffer
	e := json.NewEncoder(&out)
	e.SetEscapeHTML(false)
	if err := e.Encode(tree); err != nil {
		return nil, fmt.Errorf("write the line: %w", err)
	}
	return out.Bytes(), nil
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
		if err := readLine(line, &row); err != nil {
			return nil, fmt.Errorf("%s line %d: %w", ruleStoreRules, i+1, err)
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
		fresh, err := jsonLine(row)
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
		return b.plan(ctx, sg, ruleChange{command: command(), summary: kind + " " + string(id), rule: row, entry: entry, w: w})
	}
	return nil, &model.RuleRefused{Msg: fmt.Sprintf("there is no rule %s", id), Hint: "list the rules with gragas status"}
}

// plan numbers and chains the entry, loads the rulebook as the plan would
// leave it, and answers the plan.
func (b *ruleStoreBook) plan(ctx context.Context, sg ruleSigned, ch ruleChange) (*model.RuleStorePlan, error) {
	p, who, at := sg.p, sg.who, sg.at
	command, summary, rule, entry, w := ch.command, ch.summary, ch.rule, ch.entry, ch.w
	chain := lifecycle.ReadFile(b.history)
	entry.Format, entry.Number, entry.Previous = model.FormatVersion, chain.Next(), chain.Last()
	entry.Who, entry.When = who, at.UTC().Format("2006-01-02T15:04:05Z")
	h := sha256Of(command, w.Data)
	entry.Plan, entry.Command = h, command
	line, err := jsonLine(entry)
	if err != nil {
		return nil, fmt.Errorf("write the history entry: %w", err)
	}
	writes := []model.RuleWrite{w, {Path: ruleStoreHistory, Data: line, Append: true, Before: digestOrNone(b.history)}}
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
	if p.Store == nil {
		return errors.New("the rulebook cannot be checked: no store is wired")
	}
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
