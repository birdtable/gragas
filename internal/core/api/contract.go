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
	dir, base := path.Split(name)
	root, err := p.Tree.Open(path.Clean(dirOrDot(dir)))
	if err != nil {
		return out, fmt.Errorf("the folder of %s could not be opened: %w", name, err)
	}
	doc, err := p.Tree.Read(root, base)
	if err != nil {
		return out, fmt.Errorf("%s could not be read: %w", name, err)
	}
	var k contract.Kind
	if kind != "" {
		var ok bool
		if k, ok = contract.ParseKind(kind); !ok {
			out.Usage = fmt.Sprintf("%q is not a kind of document", kind)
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
		out.Findings = append(out.Findings, f)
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
// the ones it has.
func ContractFields(p port.Ports, entity string) (model.ContractFields, error) {
	out := model.ContractFields{Schema: model.ContractFieldsSchema, Entity: entity, Fields: []model.ContractField{}}
	f, err := contract.FieldsOf(entity, p.Assets)
	if unknown, ok := errors.AsType[*contract.UnknownEntity](err); ok {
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

// FixtureAsk is what `contract fixture` is asked for: the folder, whether to
// write, and what the write is journalled under, the command as a person types
// it, the run's id and the engine's version.
type FixtureAsk struct {
	Out                  string
	Apply                bool
	Command, Run, Engine string
}

// ContractFixture writes the fixture's documents into the folder ask.Out,
// which must exist, through the write path of every other command: under the
// folder's root lock, each file journalled before it is written, so a run
// stopped halfway is rolled back by the next one, and nothing outside the
// folder but its journal. A document the folder holds already is not written
// again. It adds no history line. Without Apply it lists what it would write
// and writes nothing.
func ContractFixture(ctx context.Context, p port.Ports, ask FixtureAsk) (model.ContractFixture, error) {
	res := model.ContractFixture{Schema: model.ContractFixtureSchema, Out: ask.Out, Files: []string{}}
	files, err := contract.Fixture(p.Assets)
	if err != nil {
		return res, fmt.Errorf("read the fixture: %w", err)
	}
	for _, f := range files {
		res.Files = append(res.Files, f.Path)
	}
	if !ask.Apply {
		return res, nil
	}
	root, err := p.Tree.Open(ask.Out)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return res, fmt.Errorf("the folder %s does not exist; make it first: %w", ask.Out, err)
		}
		return res, fmt.Errorf("%s could not be opened: %w", ask.Out, err)
	}
	if err := fixtureWritten(apply.Run(ctx, p, root, fixtureSpec(p, root, ask, files))); err != nil {
		if errors.Is(err, ErrFolderBusy) {
			return res, fmt.Errorf("the folder %s is busy: %w", ask.Out, err)
		}
		return res, err
	}
	res.Wrote = true
	return res, nil
}

// fixtureSpec is the run that writes files into root: the plan reads each and
// leaves out the ones that are there as they should be.
func fixtureSpec(p port.Ports, root model.Root, ask FixtureAsk, files []contract.FixtureFile) apply.Spec {
	scope := make([]string, 0, len(files))
	for _, f := range files {
		scope = append(scope, path.Clean(f.Path))
	}
	var targets []model.Target
	return apply.Spec{
		Command: ask.Command, Engine: ask.Engine, Run: ask.Run, Scope: scope,
		Plan: func(context.Context) (model.Plan, error) {
			targets = nil
			var plan model.Plan
			for i, f := range files {
				at := scope[i]
				var before model.Digest
				switch data, err := p.Tree.Read(root, at); {
				case err == nil:
					before = apply.DigestBytes(data)
				case !errors.Is(err, fs.ErrNotExist):
					return model.Plan{}, fmt.Errorf("%s could not be read: %w", at, err)
				}
				plan.Inputs = append(plan.Inputs, model.Input{Path: at, Digest: before})
				if before == apply.DigestBytes(f.Data) {
					continue
				}
				targets = append(targets, model.Target{Path: at, Before: before, Data: f.Data})
				plan.Delta.Changes = append(plan.Delta.Changes, model.Change{Entity: "file:" + at, After: "written"})
			}
			return plan, nil
		},
		Render: func(model.Delta) ([]model.Target, error) { return targets, nil },
	}
}

// fixtureWritten is how the write path's run ended, nil when it is done: a
// folder another run holds is ErrFolderBusy, and any other refusal keeps its
// word and its steps (AsRefusal).
func fixtureWritten(out apply.Outcome) error {
	switch {
	case out.Word == model.Done:
		return nil
	case out.Word == model.Busy && out.Refusal != nil:
		return fmt.Errorf("%w: %w", ErrFolderBusy, refusedRun{*out.Refusal})
	case out.Refusal != nil:
		return refusedRun{*out.Refusal}
	case out.Cause != nil:
		return fmt.Errorf("the files could not be written: %w", out.Cause)
	}
	return fmt.Errorf("the write path ended on %q", out.Word)
}

// refusedRun is a refusal of the write path as an error a call returns.
type refusedRun struct{ model.Refusal }

func (e refusedRun) Error() string { return e.Observed() }
