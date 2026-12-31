package coreapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// EntriesOfBinding asks the tool's plugin what the tool reads from a config
// that holds the binding alone: the entries of its own config, so an entry the
// tool does not have is not among them. notes is what the plugin says of the
// preset it made, such as what it left out. folder says that b is given a pair
// of folders, which a tool whose plugin takes none is refused.
type EntriesOfBinding func(ctx context.Context, b model.Binding, folder bool) (entries []plugin.Entry, notes []string, err error)

// BindAsk is who asks for a bind, where, and how the tool is asked for its
// entry.
type BindAsk struct {
	model.ChangeAsk
	// Who is the person's name in the history and Record what words the
	// command's line.
	Who     string
	Record  Liner
	Entries EntriesOfBinding
}

// PlanRuleBind plans one more binding of a rule, the last of its line. A rule
// the rulebook does not hold, a retired rule, an entry the tool does not have
// or reads as off (but at severity off), an entry the rule is bound to already
// and a rule with no example pair are refused. Given two examples, a rule with
// no pair gets one from them, in the same plan.
func PlanRuleBind(ctx context.Context, p port.Ports, ask BindAsk, req model.BindStoredRule) (*model.RuleStorePlan, error) {
	b, err := readRuleBook(p, ask.ChangeAsk, ask.Who, ask.Record)
	if err != nil {
		return nil, err
	}
	found, err := b.find(req.ID)
	if err != nil {
		return nil, err
	}
	rule, bound := found.rule, req.Binding
	given := req.Bad != "" || req.Good != ""
	if err := mayBind(rule, bound, given); err != nil {
		return nil, err
	}
	var made boundPair
	if given {
		if made, err = b.pairFrom(p, req.ID, req.Bad, req.Good, bound, SayBeforeCut(p.Owned, ask.NamesFile)); err != nil {
			return nil, err
		}
	}
	folder, err := b.givenFolder(p, req.ID, bound, made, given)
	if err != nil {
		return nil, err
	}
	notes, err := boundEntryRead(ctx, ask.Entries, bound, folder, b.names)
	if err != nil {
		return nil, err
	}
	typed := bound
	if given {
		bound.Pair, bound.PairPath = made.line.Number, made.path
	}
	added, err := lineBindingOf(bound)
	if err != nil {
		return nil, err
	}
	row := rule
	row.Bindings = append(slices.Clone(rule.Bindings), added)
	if given {
		row.Pairs = []linePair{made.line}
	}
	writes, moved, err := b.lineWrites(found, row)
	if err != nil {
		return nil, err
	}
	argv, err := bindArgv(req.ID, bound)
	if err != nil {
		return nil, err
	}
	// The line kept names the pair by its number; only the line to type again
	// holds the paths typed, which are this machine's.
	var kept []string
	if given {
		kept = argv
		if argv, err = bindArgv(req.ID, typed); err != nil {
			return nil, err
		}
		argv = append(argv, "--bad", req.Bad, "--good", req.Good)
	}
	owner, err := b.ownerOf(rule)
	if err != nil {
		return nil, err
	}
	life := lifecycleOfLine(rule, owner)
	entry := model.HistoryEntry{Kind: "bind", Entity: "rule:" + string(req.ID), Before: &life, After: life, Changed: []model.FieldChange{{Field: "bindings"}}}
	if given {
		entry.Changed = append(entry.Changed, model.FieldChange{Field: "pairs"})
	}
	ch := ruleChange{argv: argv, kept: kept, summary: "bind " + string(req.ID), rule: storedOf(row), entry: entry, writes: append(made.writes, writes...), moved: moved, copies: given}
	plan, err := b.planWithTool(ctx, p, bound.Tool, ch)
	if err != nil {
		return nil, err
	}
	plan.Shown = append(plan.Shown, made.shown...)
	plan.Notes = append(plan.Notes, made.notes...)
	plan.Notes = append(plan.Notes, toolNotes(bound.Tool, notes, b.names)...)
	return plan, nil
}

// toolNotes are the tool's notes as a plan shows them.
func toolNotes(tool string, notes []string, names *format.Names) []string {
	said := make([]string, 0, len(notes))
	for _, note := range notes {
		said = append(said, tool+" says: "+plugin.Shown(textSaid(names, note)))
	}
	return said
}

// boundEntryRead asks the tool for the entry bound holds and refuses one the
// tool does not have, or reads as off where bound is to have it on. notes is
// what the tool said, which a refusal of the entry says too.
func boundEntryRead(ctx context.Context, ask EntriesOfBinding, bound model.Binding, folder bool, names *format.Names) (notes []string, err error) {
	entries, notes, err := ask(ctx, bound, folder)
	if err != nil {
		return nil, fmt.Errorf("ask %s for its entry %s: %w", bound.Tool, bound.Key, err)
	}
	var said strings.Builder
	for _, note := range notes {
		said.WriteString("; " + bound.Tool + " says: " + plugin.Shown(textSaid(names, note)))
	}
	why := said.String()
	if !slices.ContainsFunc(entries, func(e plugin.Entry) bool { return e.Key == bound.Key }) {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("%s has no entry %s%s", bound.Tool, bound.Key, why), Hint: "give the entry by the name the tool's config has for it"}
	}
	on := func(e plugin.Entry) bool { return e.Key == bound.Key && e.On }
	if bound.Severity != model.SeverityOff && !slices.ContainsFunc(entries, on) {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("%s reads its entry %s as off%s", bound.Tool, bound.Key, why), Hint: "give what switches it on with --value or --option"}
	}
	return notes, nil
}

// mayBind is why rule takes no binding like bound, nil when it does.
func mayBind(rule ruleLine, bound model.Binding, given bool) error {
	switch {
	case rule.Status == model.Retired:
		return &model.RuleRefused{Msg: fmt.Sprintf("%s is retired, and a retired rule is not bound", rule.ID), Hint: "write a new rule with gragas rule new"}
	case slices.ContainsFunc(rule.Bindings, func(h lineBinding) bool {
		return h.Tool == bound.Tool && h.Target == string(bound.Target) && h.Entry == bound.Key
	}):
		return &model.RuleRefused{Msg: fmt.Sprintf("%s is bound to %s %s already", rule.ID, bound.Tool, bound.Key), Hint: "nothing to do"}
	case given && len(rule.Pairs) > 0:
		return &model.RuleRefused{Msg: fmt.Sprintf("%s has an example pair already", rule.ID), Hint: "give its number as --pair, and no --bad or --good"}
	case given:
		return nil
	case len(rule.Pairs) == 0:
		return &model.RuleRefused{Msg: fmt.Sprintf("%s has no example pair, which a bound rule needs", rule.ID), Hint: "give a bad and a good example, files or folders, as --bad and --good"}
	case bound.Pair != 0 && !slices.ContainsFunc(rule.Pairs, func(p linePair) bool { return p.Number == bound.Pair }):
		return &model.RuleRefused{Msg: fmt.Sprintf("%s has no example pair %d", rule.ID, bound.Pair), Hint: "give the number of one of the pairs on the rule's line"}
	}
	return nil
}

// lineBindingOf is b as a rule's line holds it.
func lineBindingOf(b model.Binding) (lineBinding, error) {
	out := lineBinding{
		Tool: b.Tool, Target: string(b.Target), Entry: b.Key, Severity: string(b.Severity), Rung: int(b.Rung), RunPoint: string(b.RunPoint),
		Pair: b.Pair, PairPath: b.PairPath, Misses: b.Misses, NoTool: b.NoTool, Reason: b.Reason, Remedy: b.Remedy, Tightens: string(b.Tightens), Checker: b.Checker,
	}
	var options, owner, shownBy any
	if len(b.ShownBy) > 0 {
		shownBy = b.ShownBy
	}
	if len(b.Options) > 0 {
		options = b.Options
	}
	if b.Owner != nil {
		owner = b.Owner
	}
	for _, v := range []struct {
		to   *json.RawMessage
		from any
	}{{&out.Value, b.Value}, {&out.Fills, b.Fills}, {&out.ShownBy, shownBy}, {&out.Options, options}, {&out.Owner, owner}} {
		if v.from == nil {
			continue
		}
		var text bytes.Buffer
		e := json.NewEncoder(&text)
		e.SetEscapeHTML(false)
		if err := e.Encode(v.from); err != nil {
			return lineBinding{}, fmt.Errorf("write the binding: %w", err)
		}
		*v.to = bytes.TrimSuffix(text.Bytes(), []byte("\n"))
	}
	return out, nil
}

// bindArgv is the command line the history keeps for a binding: every word that
// makes it, so that the line says what was bound.
func bindArgv(id model.RuleID, b model.Binding) ([]string, error) {
	argv := []string{"gragas", "bind", string(id), b.Tool, b.Key,
		"--target", string(b.Target), "--severity", string(b.Severity), "--rung", strconv.Itoa(int(b.Rung)), "--run-point", string(b.RunPoint)}
	if b.Pair != 0 {
		argv = append(argv, "--pair", strconv.Itoa(b.Pair))
	}
	if b.NoTool != "" {
		argv = append(argv, "--no-tool", b.NoTool)
	}
	if b.PairPath != "" {
		argv = append(argv, "--pair-path", b.PairPath)
	}
	if b.Value != nil {
		text, err := optionText(b.Value)
		if err != nil {
			return nil, fmt.Errorf("the value could not be written: %w", err)
		}
		argv = append(argv, "--value", text)
	}
	for _, name := range canon.SortedKeys(b.Options) {
		text, err := optionText(b.Options[name])
		if err != nil {
			return nil, fmt.Errorf("the option %s could not be written: %w", name, err)
		}
		argv = append(argv, "--option", name+"="+text)
	}
	return argv, nil
}

// optionText is the value of an --option or --value word that reads back as v: text as it
// is, unless it would read as JSON.
func optionText(v any) (string, error) {
	if text, is := v.(string); is && !json.Valid([]byte(text)) {
		return text, nil
	}
	out, err := json.Marshal(v)
	return string(out), err
}
