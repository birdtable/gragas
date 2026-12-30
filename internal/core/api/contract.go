package coreapi

// The contract commands' compositions: validate checks one document against
// the contract's schemas, fields prints one entity's fields with their
// versions, and fixture writes the fixture rulebook's documents to a folder.
// The rules are core/contract's; these read and write through the ports.

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ErrFolderBusy is a folder whose root lock another run holds: the fixture
// ends busy and writes nothing.
var ErrFolderBusy = errors.New("another run holds the lock")

func kindNames() []string {
	var out []string
	for _, k := range contract.Kinds() {
		out = append(out, string(k))
	}
	return out
}

// ContractValidate reads the file at name, any file on the machine, and checks
// it as a document of kind, or of the kind its top-level fields name when kind
// is empty. A kind that is none, or a document of no one kind, is a usage that
// lists the kinds; a newer contract major is told with both versions.
func ContractValidate(p port.Ports, name, kind string) (model.ContractCheck, error) {
	out := model.ContractCheck{Schema: model.ContractCheckSchema, Findings: []model.Finding{}}
	called, cause := typedFile(name)
	if called != name {
		called = "the file " + called
	}
	dir, base := path.Split(name)
	root, err := p.Tree.Open(path.Clean(dirOrDot(dir)))
	if err != nil {
		return out, fmt.Errorf("the folder of %s could not be opened: %w", called, cause(err))
	}
	doc, err := p.Tree.Read(root, base)
	if err != nil {
		return out, fmt.Errorf("%s could not be read: %w", called, cause(err))
	}
	name = ShownWord(name) // a file that was read is named, but never by an address
	var k contract.Kind
	if kind != "" {
		var ok bool
		if k, ok = contract.ParseKind(kind); !ok {
			out.Usage = fmt.Sprintf("%q is not a kind of document", ShownWord(kind))
			out.Known = kindNames()
			return out, nil
		}
	} else {
		var ok bool
		if k, ok = contract.SniffKind(doc); !ok {
			out.Usage = "the kind of " + name + " cannot be told from its fields; name it with --as"
			out.Known = kindNames()
			return out, nil
		}
	}
	out.Kind = string(k)
	v, err := contract.Validate(k, doc, contract.Schemas{Check: p.Schema, Files: p.Assets, Cap: contract.MaxDocument})
	if nr, ok := errors.AsType[*contract.NotReady](err); ok {
		out.NotReady = &model.ContractNotReady{Found: nr.Found.String(), Reads: nr.Reads.String()}
		out.Contract = nr.Found.String()
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("validate the document: %w", err)
	}
	if v.Contract != (contract.Version{}) {
		out.Contract = v.Contract.String()
	}
	for _, f := range v.Findings {
		if f.File == "" {
			f.File = name
		}
		out.Findings = append(out.Findings, saidWhole(f, sayNoLogin)) // it quotes the document
	}
	return out, nil
}

func dirOrDot(d string) string {
	if d == "" {
		return "."
	}
	return d
}

// ContractFields is the fields of the entity the contract names, with the
// version each came in. An entity the contract lacks is a usage that lists
// the ones it has. The message names it cut, so the list of namesFile is laid
// on it first.
func ContractFields(p port.Ports, namesFile, entity string) (model.ContractFields, error) {
	out := model.ContractFields{Schema: model.ContractFieldsSchema, Entity: ShownWord(entity), Fields: []model.ContractField{}}
	f, err := contract.FieldsOf(entity, p.Assets)
	if unknown, ok := errors.AsType[*contract.UnknownEntity](err); ok {
		unknown.Name = SayBeforeCut(p.Owned, namesFile)(ShownWord(entity))
		out.Usage = unknown.Error()
		out.Known = unknown.Known
		return out, nil
	}
	if err != nil {
		return out, fmt.Errorf("list the fields of the entity: %w", err)
	}
	out.Source = f.Schema
	out.Contract = f.Contract.String()
	for _, r := range f.Rows {
		out.Fields = append(out.Fields, model.ContractField{Name: r.Name, Type: r.Type, Since: r.Since, Default: r.Default})
	}
	return out, nil
}

// ContractFixture writes the fixture's documents and the conformance suite into
// the folder ask.Out, which must exist, and nothing outside it: as one run of
// the write path, so a run that fails or is stopped leaves the folder as it
// was. It has no history line. Without Apply it lists what it would write and
// writes nothing, and opens the folder only when it is typed as an address that
// may not be shown, which no answer repeats.
func ContractFixture(ctx context.Context, p port.Ports, ask model.FixtureRequest) (model.ContractFixture, error) {
	res := model.ContractFixture{Schema: model.ContractFixtureSchema, Out: shownFolder(ask.Out), Files: []string{}}
	files, err := contract.Fixture(p.Assets)
	if err != nil {
		return res, fmt.Errorf("read the fixture: %w", err)
	}
	for _, f := range files {
		res.Files = append(res.Files, f.Path)
	}
	if !ask.Apply && model.SecretFault(ask.Out) == "" {
		return res, nil
	}
	root, name, err := typedFolder(p.Tree, ask.Out)
	res.Out = name
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return res, fmt.Errorf("the folder %s does not exist; make it first: %w", name, err)
		}
		return res, fmt.Errorf("%s could not be opened: %w", name, err)
	}
	if !ask.Apply {
		return res, nil
	}
	if err := writeFixture(ctx, typedPorts(p, ask.Out), ask, root, files); err != nil {
		return res, err
	}
	res.Wrote = true
	return res, nil
}

// writeFixture runs the write of files into the folder root.
func writeFixture(ctx context.Context, p port.Ports, ask model.FixtureRequest, root model.Root, files []contract.FixtureFile) error {
	journal, base := fixtureJournal(p.FileNames, ask.Here, root)
	var targets []model.Target
	var untaken error
	out := apply.Run(ctx, p, journal, apply.Spec{
		Command: "gragas contract fixture", Engine: ask.Engine, Run: ask.Run, Said: saidCommand,
		Scope: []string{path.Join(base, "**")},
		TakeRoot: func(ctx context.Context, l port.Lock, r model.Root) (model.Hold, error) {
			hold, err := waitForRoot(LockWait, nil)(ctx, l, r)
			untaken = err
			return hold, err
		},
		Plan: func(context.Context) (model.Plan, error) {
			targets = nil
			var delta model.Delta
			for _, f := range files {
				t := model.Target{Path: path.Clean(f.Path), Data: f.Data}
				have, held, err := docsHeld(p, root, t.Path)
				if err != nil {
					return model.Plan{}, err
				}
				if held {
					t.Before = apply.DigestBytes(have)
				}
				t.Path = path.Join(base, t.Path)
				targets = append(targets, t)
				delta.Changes = append(delta.Changes, model.Change{Entity: "file:" + t.Path})
			}
			return model.Plan{Delta: delta}, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
	})
	switch {
	case out.Word == model.Done:
		return nil
	case untaken != nil:
		return fmt.Errorf("the folder %s is busy (%w): %w", shownFolder(ask.Out), ErrFolderBusy, untaken)
	case out.Refusal != nil && out.Word == model.Busy:
		return fmt.Errorf("the folder %s is busy (%w): %s", shownFolder(ask.Out), ErrFolderBusy, out.Refusal.Observed())
	case out.Refusal != nil:
		return fmt.Errorf("nothing was written: %s; %s", out.Refusal.Observed(), out.Refusal.Hint())
	case out.Cause != nil:
		return out.Cause
	}
	return fmt.Errorf("the run ended %s", out.Word)
}

// fixtureJournal is the root the write into folder is locked and journalled in,
// and folder's path below it, as docsJournal says it of an export: the working
// folder here where folder lies below it, where journal recover looks, and
// folder itself where it does not. The two are compared as the tree names
// them, so a link that leads out of here is not below it. A path no plan may
// name, one a scope would read as a pattern and one that may not be shown stay
// out of here's journal as well: such a folder was written before it had one.
func fixtureJournal(names port.FileNames, here, folder model.Root) (model.Root, string) {
	base, below := strings.CutPrefix(string(folder), strings.TrimSuffix(string(here), "/")+"/")
	if here == "" || !below || strings.ContainsAny(base, "[]{}") || apply.UnsafePath(names, base) != "" || model.SecretFault(base) != "" {
		return folder, ""
	}
	return here, base
}
