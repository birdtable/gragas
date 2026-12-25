package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// InitSchema is the schema number of Init, the document init answers with
// under --json.
const InitSchema = 1

// Init is what init prints besides its plan, so that a script reads it too:
// the line to keep the state file out of git.
type Init struct {
	Schema int    `json:"schema"`
	Ignore string `json:"ignore"`
	// HashNote says the content hashes were recorded as given and not
	// verified.
	HashNote string `json:"hash_note,omitempty"`
}

// InitDoc is the Init of a form: ignore is the line for the state file, which
// the config's one path function names.
func InitDoc(f model.InitForm, ignore string) Init {
	d := Init{Schema: InitSchema, Ignore: ignore}
	if f.Extends != nil || len(f.Imports) > 0 {
		d.HashNote = "the content hashes were recorded as given and not verified: a command that reads the parent or an import holds it to its hash"
	}
	return d
}

// Lines are the two lines a plan command is made with.
// Command is the command as the plan, its digest, the journal and the history
// hold it: written for POSIX in every shell, so the record does not move with
// the shell it was made in. Applies is the same with --apply, as the run
// prints it to type, in the run's shell: the line a run that finds this one
// interrupted names. Who is what the yes records as who made it: the
// command's own name, such as "gragas init", and never a person's: a
// rulebook is shared and published.
type Lines struct {
	Command, Applies, Who string
	// Line makes the other lines a plan prints; nil says them in words.
	Line LineMaker
	// NamesFile is of the list an opt-out says CI's line by, "" for none.
	NamesFile string
}

// CheckInit judges the form as InitRulebook does, and reads and writes nothing:
// the flag that is wrong is named. A command calls it before it makes any line
// from its arguments, as a line quotes them.
func CheckInit(f model.InitForm) error {
	if problem := format.InitProblem(f); problem != "" {
		return errors.New(problem)
	}
	return nil
}

// InitRulebook is the rulebook form of init (S67): the change that writes
// identity and structure from the form, gives history.jsonl git's union merge
// in the folder's .gitattributes, every line it held kept, and adds the first
// history entry as its yes. l is the command's two lines, run the run id. A form with something
// wrong in it is an error that names the flag.
func InitRulebook(p port.Ports, root model.Root, f model.InitForm, l Lines, run, engine string) (*Change, error) {
	command := l.Command
	if err := CheckInit(f); err != nil {
		return nil, err
	}
	var targets []model.Target
	plan := func(ctx context.Context) (model.Plan, error) {
		who, err := recorded(l.Who)
		if err != nil {
			return model.Plan{}, err
		}
		inputs, err := format.InitInputs(p.Tree, root, format.InitRuleFile(f))
		if err != nil {
			return model.Plan{}, fmt.Errorf("read the init inputs: %w", err)
		}
		want, err := initTables(f)
		if err != nil {
			return model.Plan{}, fmt.Errorf("plan the rulebook init: %w", err)
		}
		pl := model.Plan{Inputs: inputs}
		attrs, err := p.Tree.Read(root, format.AttributesFile)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return model.Plan{}, fmt.Errorf("%s could not be read: %w", format.AttributesFile, err)
		}
		held, contrary := format.WithByteHeld(format.WithHistoryUnion(attrs), format.ByteTables())
		ruleFile := format.InitRuleFile(f)
		want = append(want, model.Target{Path: ruleFile, Data: []byte{}}, model.Target{Path: format.AttributesFile, Data: held})
		targets = nil
		for _, t := range want {
			have, err := p.Tree.Read(root, t.Path)
			switch {
			// a rule file that is there holds rules: never written over
			case err == nil && (t.Path == ruleFile || string(have) == string(t.Data)):
				continue
			case err == nil:
				t.Before = apply.DigestBytes(have)
			case !errors.Is(err, fs.ErrNotExist):
				return model.Plan{}, fmt.Errorf("%s could not be read: %w", t.Path, err)
			}
			targets = append(targets, t)
			pl.Delta.Changes = append(pl.Delta.Changes, model.Change{Entity: "file:" + t.Path, Field: "content", After: summary(f, t.Path)})
		}
		pl.Sections = []model.Section{
			{Title: "what changes", Lines: []string{
				fmt.Sprintf("a %s rulebook %s at version %s", f.Kind, f.Name, f.Version),
				"its first layer " + f.Layer.Slug + " and part " + f.Part.Slug + ", with no rules yet",
			}},
		}
		if len(contrary) > 0 {
			pl.Sections = append(pl.Sections, model.Section{Title: "left as they are", Lines: []string{
				format.AttributesFile + " gives eol=crlf to " + strings.Join(contrary, ", ") + ", which gragas reads by their bytes",
			}})
		}
		pl.Yes = &model.Yes{Who: who, At: p.Clock.Now().Unix(), Command: command}
		return pl, nil
	}
	render := func(model.Delta) ([]model.Target, error) { return targets, nil }
	return NewChange(p, root, Spec{
		Command: command, Applies: l.Applies, Engine: engine, Run: run,
		Scope: append(format.InitFiles(), format.InitRuleFile(f), format.AttributesFile, format.HistoryFile),
		Plan:  plan, Render: render, Record: format.InitRecord(p.Tree, p.Schema, root, f),
	}), nil
}

func summary(f model.InitForm, file string) string {
	switch file {
	case format.RulebookFile:
		return "who the rulebook is: " + f.Name + " " + f.Version + ", and who owns it"
	case format.AttributesFile:
		return "git merges " + format.HistoryFile + " by union: " + format.HistoryUnion
	}
	return "its layers and parts"
}
