package coreapi

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"

	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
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
		if ctx.Err() == nil && !errors.Is(err, port.ErrRefused) && (errors.Is(err, plugins.ErrRefused) || errors.Is(err, plugins.ErrFailed)) {
			// the scratch folder's name differs from run to run
			return side, verifyFault{text: strings.ReplaceAll(err.Error(), sc.Dir+"/", ""), err: err}
		}
		return side, err
	}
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
// with a fault of its own, and by the tool where the whole job had one.
type verifyFaults struct{ byBinding, byTool map[string]string }

// add keeps what proof.Run tells of j. It names a case by its rule and pair.
func (f verifyFaults) add(j proof.Job, err error) {
	why := err.Error()
	if fault, ok := errors.AsType[verifyFault](err); ok {
		why = fault.text
	}
	own := false
	for _, c := range j.Cases {
		if strings.HasPrefix(err.Error(), fmt.Sprintf("%s pair %d: ", c.Rule, c.Pair.Number)) {
			f.byBinding[proof.BindingText(c.Binding.Ref(c.Rule))], own = why, true
		}
	}
	if !own {
		f.byTool[j.Tool] = why
	}
}

// of is why the binding named text, of tool, was not run, or "".
func (f verifyFaults) of(tool, text string) string {
	if why := f.byBinding[text]; why != "" {
		return why
	}
	return f.byTool[tool]
}
