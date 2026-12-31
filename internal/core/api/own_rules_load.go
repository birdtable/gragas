package coreapi

// A project's own rules: the folder its pin names as own, read as a rulebook
// and set beside the rulebook the pin names. The folder is the project's and
// is not trusted: it is read through the same bounded, confined reads as a
// rulebook.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ownFolder is what a finding and an error call the folder.
const ownFolder = "the folder of your own rules"

// ownIdentity is the rulebook.json an own folder without one is read with: the
// pin's name, which is letters alone, and nothing else of its own.
const ownIdentity = `{"checker_second_reviewer":false,"contract":3,"contribution":"open","decision_required":false,` +
	`"kind":"base","language":"en","licence_rules":"proprietary","name":"%s","owners":[{"checker_publishers":false,"owner_id":"%s"}],` +
	`"reasoning_words":0,"review_days":365,"rule_file_dimensions":["layer","part","concern"],"statement_words":0,"trial_releases":1,"version":"0.0.0"}` + "\n"

// identified is a Tree where the folder at root holds data as rulebook.json.
type identified struct {
	port.Tree
	root model.Root
	data []byte
}

func (t identified) List(root model.Root, dir string, scope model.Scope) ([]model.Entry, error) {
	out, err := t.Tree.List(root, dir, scope)
	if err != nil || root != t.root || dir != "" {
		return out, err
	}
	out = append(slices.Clone(out), model.Entry{Path: format.RulebookFile, Size: int64(len(t.data))})
	slices.SortFunc(out, func(a, b model.Entry) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func (t identified) Stat(root model.Root, p string) (model.Entry, error) {
	if root == t.root && p == format.RulebookFile {
		return model.Entry{Path: p, Size: int64(len(t.data))}, nil
	}
	return t.Tree.Stat(root, p)
}

func (t identified) ReadWithin(root model.Root, p string, most int64, names port.Names) ([]byte, error) {
	if root == t.root && p == format.RulebookFile && most >= int64(len(t.data)) {
		return slices.Clone(t.data), nil
	}
	return t.Tree.ReadWithin(root, p, most, names)
}

// ownTree is the Tree a project's own folder is read through, by which the
// load knows it for one.
type ownTree struct{ port.Tree }

// ownPorts are p, reading the folder at root as a rulebook whether it holds a
// rulebook.json or not. name is the pin's.
func ownPorts(p port.Ports, root model.Root, name string) (port.Ports, error) {
	_, err := p.Tree.Stat(root, format.RulebookFile)
	if errors.Is(err, fs.ErrNotExist) {
		p.Tree, err = identified{Tree: p.Tree, root: root, data: fmt.Appendf(nil, ownIdentity, name, name)}, nil
	}
	p.Tree = ownTree{p.Tree}
	return p, err
}

// asOwnFolder are p, reading root as a rulebook where root is the folder a
// project's pin names as own and holds no rulebook.json; else p. A pin that is
// not read names no folder, and the run is refused as for any folder with no
// rulebook.
func asOwnFolder(p port.Ports, root model.Root) port.Ports {
	if _, err := p.Tree.Stat(root, format.RulebookFile); !errors.Is(err, fs.ErrNotExist) {
		return p
	}
	l, err := loadProject(p, "", string(root), projectPinPath)
	if err != nil || l.Own != root {
		return p
	}
	own, err := ownPorts(p, root, l.Pin.Name)
	if err != nil {
		return p
	}
	return own
}

// ownRulesBook reads the own folder of l and holds it to what own rules are held
// to beside rulebook, the rulebook the pin names.
func ownRulesBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string, rulebook model.Book) (model.Book, error) {
	own, err := loadOwnBook(ctx, p, l, namesFile)
	if err != nil {
		return model.Book{}, err
	}
	if err := ownFaults(own.Rules, l.Pin.Name, rulebook); err != nil {
		return model.Book{}, fmt.Errorf("%w: %s: %w", ErrNotReady, ownFolder, err)
	}
	joined, _ := withOwn(rulebook, own)
	if err := ownConflicts(ctx, p, l.Root, l.Pin.Tags, joined); err != nil {
		return model.Book{}, fmt.Errorf("%w: %s: %w", ErrNotReady, ownFolder, err)
	}
	return own, nil
}

// loadOwnBook reads the folder of l's own rules as a rulebook, with its
// examples; it holds them to no other rulebook.
func loadOwnBook(ctx context.Context, p port.Ports, l project.Loaded, namesFile string) (model.Book, error) {
	read, err := ownPorts(p, l.Own, l.Pin.Name)
	if err != nil {
		return model.Book{}, fmt.Errorf("%w: %s: %w", ErrNotReady, ownFolder, err)
	}
	rep, err := LoadBookNamed(ctx, read, l.Own, namesFile)
	if err != nil {
		return model.Book{}, fmt.Errorf("%s: %w", ownFolder, err)
	}
	if len(rep.Findings) > 0 {
		return model.Book{}, fmt.Errorf("%w: %s has %d finding(s), the first: %s: %s", ErrNotReady, ownFolder, len(rep.Findings), rep.Findings[0].Entity, rep.Findings[0].Msg)
	}
	pairs, err := proof.LoadPairs(rep.say, read.Tree, p.FileNames, l.Own, rep.Book.Rules)
	if err != nil {
		return model.Book{}, fmt.Errorf("load the examples of %s: %w", ownFolder, err)
	}
	if len(pairs.Findings) > 0 {
		f := pairs.Findings[0].Said(rep.say)
		return model.Book{}, fmt.Errorf("%w: %s has %d finding(s) in its examples, the first: %s", ErrNotReady, ownFolder, len(pairs.Findings), f)
	}
	for i := range rep.Book.Rules {
		rep.Book.Rules[i].Own = true
	}
	return rep.Book, nil
}

// ownFaults is the first thing an own rule may not do: stand under another
// first word than name, take an id of the rulebook, or replace a rule the
// rulebook lacks. A linter setting with no good and bad example is the
// finding the load of the examples already gives.
func ownFaults(own []model.Rule, name string, rulebook model.Book) error {
	if len(partsLacking(rulebook, []string{name})) == 0 {
		return fmt.Errorf("the pin's name %q is a part of the rulebook: choose another name", name)
	}
	taken := map[model.RuleID]bool{}
	for _, r := range rulebook.Rules {
		taken[r.ID] = true
		for _, a := range r.Aliases {
			taken[a] = true
		}
	}
	for _, r := range own {
		for _, a := range r.Aliases {
			switch first, _, _ := strings.Cut(string(a), "."); {
			case taken[a]:
				return fmt.Errorf("the rulebook has the id %s: take it out of the aliases of %s", a, r.ID)
			case first != name:
				return fmt.Errorf("the alias %s of %s does not start with %q, the pin's name", a, r.ID, name)
			}
		}
		first, _, _ := strings.Cut(string(r.ID), ".")
		switch {
		case taken[r.ID]:
			return fmt.Errorf("the rulebook has the id %s: give your rule another", r.ID)
		case first != name:
			return fmt.Errorf("the id %s does not start with %q, the pin's name", r.ID, name)
		case r.Replaces != nil && !taken[r.Replaces.Rule]:
			return fmt.Errorf("rule %s replaces %s, which the rulebook does not have", r.ID, r.Replaces.Rule)
		}
		if err := ownBindingFaults(r, taken); err != nil {
			return err
		}
	}
	return nil
}

// ownBindingFaults is the first thing a binding of the own rule r may not do:
// tighten a rule the rulebook lacks, or, where the rule holds, name a checker,
// whose code a build takes from the release alone.
func ownBindingFaults(r model.Rule, taken map[model.RuleID]bool) error {
	holds := r.Status == model.Active || r.Status == model.Trial
	for _, b := range r.Bindings {
		switch {
		case b.Tightens != "" && !taken[b.Tightens]:
			return fmt.Errorf("rule %s tightens %s, which the rulebook does not have", r.ID, b.Tightens)
		case holds && b.Checker != "":
			return fmt.Errorf("rule %s names the checker %s, and gragas runs no code from %s: bind a linter setting, or keep the rule a draft", r.ID, b.Checker, ownFolder)
		}
	}
	return nil
}

// withOwn is b with the project's own rules in it, each marked as its own, less
// the rules they replace, which are answered beside it.
func withOwn(b, own model.Book) (model.Book, []replacedRule) {
	var replaced []replacedRule
	out := b
	out.Rules = slices.DeleteFunc(slices.Clone(b.Rules), func(r model.Rule) bool {
		i := slices.IndexFunc(own.Rules, func(o model.Rule) bool {
			return replaces(o) && (o.Replaces.Rule == r.ID || slices.Contains(r.Aliases, o.Replaces.Rule))
		})
		if i < 0 {
			return false
		}
		replaced = append(replaced, replacedRule{rule: r, by: own.Rules[i].ID, reason: own.Rules[i].Replaces.Reason})
		return true
	})
	for _, r := range replaced {
		out.Replaced = append(out.Replaced, r.rule)
	}
	out.Rules = append(out.Rules, own.Rules...)
	return out, replaced
}

// replaces is whether the own rule o switches a rule of the rulebook off: an
// active one does, and nothing that holds nobody yet, or no more, takes its
// place.
func replaces(o model.Rule) bool { return o.Replaces != nil && o.Status == model.Active }
