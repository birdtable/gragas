package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// verifyRun runs jobs by prove's run: the same plugins, sandbox and limits, and
// no level lower than the one a job is held to. Its cells are the answer's
// alone, written nowhere. A job whose run cannot be counted, or whose plugin
// refuses it or fails to read it, leaves its cases not run, with why, and the
// other jobs go on.
func verifyRun(ctx context.Context, p port.Ports, root model.Root, served map[string]port.Plugin, jobs []proof.Job, ask verifyAsk) ([]model.Cell, verifyFaults, error) {
	faults := verifyFaults{byBinding: map[string]string{}, byTool: map[string]string{}}
	if len(jobs) == 0 {
		return nil, faults, nil
	}
	read := proveRead{p: p, root: root, served: served}
	cells, err := proof.Run(ctx, p, proof.Request{Root: root, Engine: ask.Engine, Level: model.Isolated, Jobs: jobs,
		Findings: verifyRead(read.findings), Say: ask.Say, Failed: faults.add})
	if err != nil {
		return nil, faults, fmt.Errorf("run the examples: %w", err)
	}
	return cells, faults, nil
}

// verifyRead is read, with a plugin's refusal or failed read made a fault of
// the cases it ran over: verify hands a plugin the project's own config, so
// either is an ordinary answer. A step gragas itself refused, and any end of a
// cancelled run, still ends the run.
func verifyRead(read proof.Findings) proof.Findings {
	return func(ctx context.Context, j proof.Job, sc model.Scratch, fixtures []string) (proof.Side, error) {
		side, err := read(ctx, j, sc, fixtures)
		end, ended := errors.AsType[*plugins.EndError](err)
		if ended && ctx.Err() == nil && !errors.Is(err, port.ErrRefused) && (errors.Is(err, plugins.ErrRefused) || errors.Is(err, plugins.ErrFailed)) {
			said := *end
			said.Cause = unplacedCause(end.Cause, proof.Unplaced(sc))
			return side, verifyFault{text: said.Error(), err: err}
		}
		// Two runs in which the tool did not run for one reason are told alike
		// by it, so it holds nothing of the folder.
		side.Why = proof.Unplaced(sc)(side.Why)
		return side, err
	}
}

// unplacedCause is what ended a read, with unplaced asked of each part that can
// name the scratch folder: the words of the plugin, and the path of a file. A
// file's fault is said by its own words alone, as those round it can name the
// folder too. A cause of no such type is said as it came.
func unplacedCause(cause error, unplaced func(text string) string) error {
	if e, ok := errors.AsType[*plugin.CallError](cause); ok {
		said := plugin.CallError{Code: e.Code, Message: unplaced(e.Message), Path: unplaced(e.Path), Refusals: slices.Clone(e.Refusals)}
		for i, r := range said.Refusals {
			said.Refusals[i].Path, said.Refusals[i].Message = unplaced(r.Path), unplaced(r.Message)
		}
		return &said
	}
	if e, ok := errors.AsType[*plugin.AnswerError](cause); ok {
		return &plugin.AnswerError{Path: unplaced(e.Path), Why: unplaced(e.Why)}
	}
	var crash interface {
		Crashed(say func(part string) string) string
	}
	if errors.As(cause, &crash) {
		return errors.New(crash.Crashed(unplaced))
	}
	if e, ok := errors.AsType[*fs.PathError](cause); ok {
		return &fs.PathError{Op: e.Op, Path: unplaced(e.Path), Err: e.Err}
	}
	return cause
}

// verifyFault is such a fault. Its text is not masked: the answer it is put in
// is, before it is said.
type verifyFault struct {
	text string
	err  error
}

func (f verifyFault) Error() string { return proof.ErrOutput.Error() + ": " + f.text }

// Is matches proof.ErrOutput, and a fault in the same words: a run stops asking
// about a tool whose first cases each fail in their batch's words.
func (f verifyFault) Is(target error) bool {
	other, ok := target.(verifyFault)
	return target == proof.ErrOutput || (ok && other.text == f.text)
}

func (f verifyFault) Unwrap() error { return f.err }

// verifyFaults is why cases were not run: by the text of a binding for a case
// with a fault of its own, and by askKey where a tool's whole ask of one target
// had one.
type verifyFaults struct{ byBinding, byTool map[string]string }

// add keeps what proof.Run tells of j: of one case where err is a
// proof.CaseError, and of the whole tool at the target of j's cases otherwise.
func (f verifyFaults) add(j proof.Job, err error) {
	why := err.Error()
	if fault, ok := errors.AsType[verifyFault](err); ok {
		why = fault.text
	}
	of, one := errors.AsType[*proof.CaseError](err)
	if !one {
		f.byTool[askKey(j.Tool, j.Cases[0].Binding.Target)] = why
		return
	}
	for _, c := range j.Cases {
		if c.Rule == of.Rule && c.Pair.Number == of.Pair {
			f.byBinding[proof.BindingText(c.Binding.Ref(c.Rule))] = why
		}
	}
}

// askKey names the ask of tool for target.
func askKey(tool string, target model.TargetType) string { return tool + " " + string(target) }

// of is why the binding named text, of tool at target, was not run, or "".
func (f verifyFaults) of(tool string, target model.TargetType, text string) string {
	if why := f.byBinding[text]; why != "" {
		return why
	}
	return f.byTool[askKey(tool, target)]
}
