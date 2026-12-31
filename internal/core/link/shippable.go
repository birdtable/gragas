package link

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/ordered"
)

// PresetFile is one generated file of one tool.
type PresetFile struct {
	// File is the path, relative to the config set, and the bytes.
	File model.File
	// Tool is the tool the file configures.
	Tool string
	// CopyOnce is set where the tool has no extends: where the file has a
	// mark, a project may take it over by removing the mark, and the engine
	// then never writes it again (S42).
	CopyOnce bool
	// Mark is the mark the plugin wrote in the file, "" where its manifest
	// asks for none.
	Mark string
}

// Shipped is one binding the presets ship, with where it went. It is how every
// entry of a preset traces to the one binding that set it.
type Shipped struct {
	// Rule is the rule that holds the binding.
	Rule model.RuleID
	// Binding is the binding as the rule holds it.
	Binding model.Binding
	// File is the preset file the entry is in.
	File string
}

// Generated is the presets of one resolved rulebook (S42), as the plugins
// write them.
type Generated struct {
	// Files are the preset files, in the order of their tool and path.
	Files []PresetFile
	// Notes name, in the engine's words, each binding not shipped. They hold no
	// date.
	Notes []string
	// Said makes each of Notes from its words, each passed through say, for a
	// screen that hides some.
	Said []func(say func(string) string) string
}

// markGenerated is the text of the mark a generated preset carries: the
// model's, so the gate's preset-plugins member and the engine hold one text.
const markGenerated = model.PresetMark

// candidate is a binding on its way to a preset.
type candidate struct {
	rule  model.RuleID
	trial bool
	b     model.Binding
}

// An Entry is one entry a plugin is to write: the binding that stands for a key
// at a target, the rules that hold it (every rule that states it as the binding
// does, in canon order), and whether it is a trial: every rule that holds it is
// one.
type Entry struct {
	Rules   []model.RuleID
	Trial   bool
	Binding model.Binding
	// Bound is each binding behind the entry, as its rule holds it: Binding's
	// options are all of theirs joined, so none of them need be Binding.
	Bound []Bound
	// Side is which statement of an entry in the chain's Apart this is, from 1,
	// and 0 of any other entry. Each side is an entry of its own, joined with
	// no other.
	Side int
	// Stands is whether the release holds this side: its statement alone of the
	// entry's is held by an active rule.
	Stands bool
}

// Released is whether a release holds e: no side of an entry that rules apart
// state two ways, but the one that stands.
func (e Entry) Released() bool { return e.Side == 0 || e.Stands }

// sideOf is the Side of the binding ref in the chain, and whether it stands.
func sideOf(chain model.Chain, ref model.BindingRef) (int, bool) {
	for _, a := range chain.Apart {
		for i, statement := range a.Statements {
			if slices.Contains(statement, ref) {
				return i + 1, a.Stands == i+1
			}
		}
	}
	return 0, false
}

// A Bound is one rule's binding.
type Bound struct {
	Rule    model.RuleID
	Binding model.Binding
}

// ShippedRows is each binding behind the entries, shipped in file, in the
// order of the entries and in each by rule.
func ShippedRows(entries []Entry, file string) []Shipped {
	var out []Shipped
	for _, e := range entries {
		bound := slices.Clone(e.Bound)
		slices.SortStableFunc(bound, func(a, b Bound) int { return canon.Compare(string(a.Rule), string(b.Rule)) })
		for _, b := range bound {
			out = append(out, Shipped{Rule: b.Rule, Binding: b.Binding, File: file})
		}
	}
	return out
}

// Shippable is, by tool, the entries of the book that ship to the tools wanted
// names, which a plugin serves: the bindings of the active and trial rules,
// below the last rung, that the chain does not withhold, and at a target the
// tool serves. The chain is the book's own (ChainOf), the one its check judges:
// it leaves one statement of a key, so nothing is settled here. The bindings of
// a tool are taken by key, an active rule's before a trial rule's, then by rule
// and target in canon order; the first of a key at a target is its entry, and
// each later one adds its rule. So a plugin is given each key at a target once,
// the entries in canon order of key, and never chooses between two statements
// of one key. Its options are those of the bindings joined (JoinOptions), and
// a trial rule neither lowers an active rule's entry nor takes its place. targets answers the targets a tool serves, and whether any plugin
// holds it. The notes are those of the bindings that do not ship.
func Shippable(book model.Book, chain model.Chain, wanted func(tool string) bool, targets func(tool string) ([]model.TargetType, bool)) (map[string][]Entry, []string) {
	by, notes := gather(book, chain, wanted, "plugin", targets)
	out := make(map[string][]Entry, len(by))
	for _, tool := range canon.SortedKeys(by) {
		cs := by[tool]
		sortCandidates(cs)
		type place struct {
			key, target string
			side        int
		}
		at := map[place]int{}
		var options [][]map[string]any // of the bindings of each entry
		for _, c := range cs {
			side, stands := sideOf(chain, c.b.Ref(c.rule))
			k := place{c.b.Key, string(c.b.Target), side}
			if i, ok := at[k]; ok {
				out[tool][i].Rules = append(out[tool][i].Rules, c.rule)
				options[i] = append(options[i], takingOptions(c.b)...)
				out[tool][i].Bound = append(out[tool][i].Bound, Bound{c.rule, c.b})
				continue
			}
			at[k] = len(out[tool])
			out[tool] = append(out[tool], Entry{Rules: []model.RuleID{c.rule}, Trial: c.trial, Binding: c.b, Bound: []Bound{{c.rule, c.b}}, Side: side, Stands: stands})
			options = append(options, takingOptions(c.b))
		}
		joinShipped(out[tool], options, slices.Contains(book.Identity.HandWrittenPresets, tool))
		for i := range out[tool] {
			slices.SortFunc(out[tool][i].Rules, func(a, b model.RuleID) int { return canon.Compare(string(a), string(b)) })
		}
	}
	return out, notes
}

// Unserved is, in canon order, the tools that an active or trial rule of the
// book binds below the last rung and that served says nothing holds: the tools
// whose entries Shippable would not hand to any plugin. A binding that
// answered says gragas answers itself asks for no plugin; it is asked of each
// binding, so another of the same tool still names it.
func Unserved(book model.Book, served func(tool string) bool, answered func(model.Binding) bool) []string {
	seen := map[string]bool{}
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			if b.Rung < model.MaxRung && !served(b.Tool) && !answered(b) {
				seen[b.Tool] = true
			}
		}
	}
	return canon.SortedKeys(seen)
}

// Serves is whether b is at one of targets, those the plugin of its tool names:
// an entry at another reaches no preset. A release, a project's build and check
// all ask it here.
func Serves[T ~string](targets []T, b model.Binding) bool {
	return slices.Contains(targets, T(b.Target))
}

// An UnservedTarget is a tool a rule binds at a target its plugin does not
// serve, so what the rule binds there reaches no preset.
type UnservedTarget struct {
	Rule   model.RuleID
	Tool   string
	Target model.TargetType
}

// UnservedTargets are, once each and in the book's order, the targets an active
// or trial rule binds a tool at below the last rung and that the plugin holding
// the tool does not serve. targets is Shippable's; a tool no plugin holds is
// Unserved's.
func UnservedTargets(book model.Book, targets func(tool string) ([]model.TargetType, bool)) []UnservedTarget {
	var out []UnservedTarget
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			ts, ok := targets(b.Tool)
			u := UnservedTarget{Rule: r.ID, Tool: b.Tool, Target: b.Target}
			if ok && b.Rung < model.MaxRung && !Serves(ts, b) && !slices.Contains(out, u) {
				out = append(out, u)
			}
		}
	}
	return out
}

// Mark is the text of the mark a plugin's preset opens with, in no comment
// syntax. It is the one mark, whatever the manifest's extends says: while a
// copy carries it, preset --check holds the copy byte for byte, and a project
// takes a copy-once file as its own by removing it. A file with no mark is
// never taken over.
func Mark() string {
	return markGenerated
}

// Canon is a value a binding holds, as canon's value.
func Canon(v any) (canon.Value, error) { return toCanon(v) }

// toCanon is a value a binding holds as canon's value.
func toCanon(v any) (canon.Value, error) {
	switch x := v.(type) {
	case nil:
		return canon.Null{}, nil
	case bool:
		return canon.Bool(x), nil
	case int:
		return canon.Int(x), nil
	case int64:
		return canon.Int(x), nil
	case float64:
		return canon.Float(x), nil
	case string:
		return canon.String(x), nil
	case *ordered.Map:
		return toCanon(ordered.Plain(x))
	case []any:
		out := make(canon.Array, len(x))
		for i, m := range x {
			c, err := toCanon(m)
			if err != nil {
				return nil, err
			}
			out[i] = c
		}
		return out, nil
	case map[string]any:
		out := make(canon.Object, len(x))
		for k, m := range x {
			c, err := toCanon(m)
			if err != nil {
				return nil, err
			}
			out[k] = c
		}
		return out, nil
	}
	return nil, fmt.Errorf("a value of the type %T has no JSON form", v)
}

// gather is the one reading of which bindings of the book ship, for a tool
// that is served by an adapter or by a plugin alike: the bindings of the
// active and trial rules at a rung below MaxRung, of the tools wanted names.
// targets answers the targets a tool serves and whether anything holds the
// tool; holder names what holds it in the note of a binding that does not
// ship. A binding that does not ship adds its note.
func gather(book model.Book, chain model.Chain, wanted func(tool string) bool, holder string, targets func(tool string) ([]model.TargetType, bool)) (map[string][]candidate, []string) {
	byTool := map[string][]candidate{}
	var notes []string
	for _, r := range book.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		for _, b := range r.Bindings {
			if b.Rung >= model.MaxRung || !wanted(b.Tool) {
				continue
			}
			where := fmt.Sprintf("%s: %s %s %s", r.ID, b.Tool, b.Target, b.Key)
			ts, ok := targets(b.Tool)
			switch ref := b.Ref(r.ID); {
			case chain.Withholds(ref) && chain.Blocks(ref):
				notes = append(notes, where+" is not shipped: it is in an open entry conflict")
			case chain.Withholds(ref):
				notes = append(notes, where+" is not shipped: another binding of the entry stands in its place")
			case !ok:
				notes = append(notes, where+" is not shipped: no "+holder+" holds the tool")
			case !Serves(ts, b):
				notes = append(notes, where+" is not shipped: the tool does not cover that target")
			default:
				if side, stands := sideOf(chain, ref); side > 0 && !stands {
					notes = append(notes, where+" is not shipped in the release's preset: rules that apply apart state the entry two ways, and a project's build writes it")
				}
				byTool[b.Tool] = append(byTool[b.Tool], candidate{r.ID, r.Status == model.Trial, b})
			}
		}
	}
	return byTool, notes
}

// sortCandidates is the order a tool's candidates are settled in: by key, then
// an active rule's before a trial rule's, then by rule and target in canon
// order. The first of a key at a target is its entry, so this order is what
// decides that an entry an active rule holds is no trial.
func sortCandidates(cs []candidate) {
	slices.SortFunc(cs, func(a, b candidate) int {
		return cmp.Or(canon.Compare(a.b.Key, b.b.Key), trialLast(a, b), canon.Compare(string(a.rule), string(b.rule)),
			canon.Compare(string(a.b.Target), string(b.b.Target)))
	})
}

// trialLast orders an active rule's candidate before a trial rule's.
func trialLast(a, b candidate) int {
	switch {
	case a.trial == b.trial:
		return 0
	case b.trial:
		return -1
	}
	return 1
}
