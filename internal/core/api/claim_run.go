package coreapi

// The run of a claim's command in verify: each side of each example pair in a
// sandboxed scratch folder of its own that holds the claim's files and that one
// example, and nothing of the project; with no sandbox it does not run at all.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// claimWayOut ends the why of a claim that is not proven.
const claimWayOut = "; to keep it claimed without a proof, take `try` out of its line"

// claimCommandLine is the command a claim's run is journalled under.
const claimCommandLine = "verify"

// verifyClaims runs the commands of the project's claims and says of each
// whether it is proven.
func verifyClaims(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk, say proof.Say) ([]model.VerifyClaim, error) {
	l, commands, err := claimCommands(ctx, p, claimsOf{start: start, pinFile: pinFile, ask: ask, say: say}, pinsOnDisk(ctx, p, ask))
	if err != nil {
		return nil, err
	}
	gates, err := claimGates(ctx, p, claimsOf{start, pinFile, l, ask, say}, commands)
	if err != nil {
		return nil, err
	}
	var out []model.VerifyClaim
	for i := range commands {
		c := &commands[i]
		got := model.VerifyClaim{Rule: c.rule.ID, Tool: c.claim.Line.By.Tool, ToolRule: c.claim.Line.By.Rule}
		if gates[i].why != "" {
			got.Answer, got.Why, got.Unrun = model.VerifyNotChecked, gates[i].why, gates[i].unrun
			if err := journalRefusal(p, l, ask, c, gates[i].why); err != nil {
				return nil, err
			}
		} else if got, err = c.run(ctx, p, l, ask, got); err != nil {
			return nil, err
		}
		out = append(out, got)
	}
	return out, nil
}

// journalRefusal journals that c's command was not started, and why.
func journalRefusal(p port.Ports, l project.Loaded, ask ProjectAsk, c *claimCommand, why string) error {
	detail, err := json.Marshal(map[string]string{"claim": string(c.rule.ID), "why": why})
	if err != nil {
		return fmt.Errorf("the refusal to run a claim's command could not be journalled: %w", err)
	}
	extra, err := apply.ExtraBytes(model.RunExtra{Command: claimCommandLine, Engine: ask.Engine, Word: string(model.Refused), Detail: detail})
	if err != nil {
		return fmt.Errorf("the refusal to run a claim's command could not be journalled: %w", err)
	}
	id := fmt.Sprintf("claim-%d-%s", p.Clock.Now().UnixNano(), digest.Hex([]byte(c.rule.ID))[:8])
	ch, err := p.FileJournal.Begin(l.Root, id, extra)
	for n := 2; n <= readNames && errors.Is(err, fs.ErrExist); n++ {
		ch, err = p.FileJournal.Begin(l.Root, fmt.Sprintf("%s-%d", id, n), extra)
	}
	if err != nil {
		return fmt.Errorf("the refusal to run a claim's command could not be journalled: %w", err)
	}
	if err := ch.Done(); err != nil {
		return fmt.Errorf("the refusal to run a claim's command could not be journalled: %w", err)
	}
	return nil
}

// claimTally is what the pairs of one claim came to.
type claimTally struct {
	pairs, proven int
	failed        []string
	// unfit are the pairs that can be judged by no run, which count for
	// neither side; notRun those a run did not come to an end on.
	unfit, notRun []string
	noSandbox     string
}

// run judges each pair of c, the start journalled before anything starts.
func (c *claimCommand) run(ctx context.Context, p port.Ports, l project.Loaded, ask ProjectAsk, got model.VerifyClaim) (model.VerifyClaim, error) {
	if len(c.pairs) == 0 {
		got.Answer, got.Why, got.Unrun = model.VerifyNotChecked, "the rule has no whole example pair", true
		return got, journalRefusal(p, l, ask, c, got.Why)
	}
	read, err := beginReadRun(ctx, p.FileJournal, p.Clock, model.ChangeAsk{Root: l.Root, Command: claimCommandLine, Engine: ask.Engine},
		c.claim.Line.By.Tool)
	if err != nil {
		return got, err
	}
	var tally claimTally
	var refused []error
	for _, pair := range c.pairs {
		why, err := c.judge(ctx, p, l, pair)
		number := fmt.Sprintf("example %d", pair.Number)
		var no *claimNotRun
		switch {
		case errors.As(err, &no):
			refused = append(refused, err)
			if no.sandbox {
				tally.noSandbox = no.why
			}
			if no.unfit {
				tally.unfit = append(tally.unfit, number+": "+no.why)
			} else {
				tally.notRun = append(tally.notRun, number+": "+no.why)
			}
		case err != nil:
			return got, read.end(ctx, err)
		case why != "":
			tally.pairs++
			tally.failed = append(tally.failed, number+": "+why)
		default:
			tally.pairs++
			tally.proven++
		}
		if tally.noSandbox != "" {
			break
		}
	}
	// a run that was refused is rolled back, which is what the journal keeps of
	// a refusal; the refusal itself is in the answer and is no error
	if failed := errors.Join(refused...); failed != nil {
		if err := read.end(ctx, failed); !errors.Is(err, failed) {
			return got, err
		}
	} else if err := read.end(ctx, nil); err != nil {
		return got, err
	}
	tally.answer(&got)
	if got.Answer != model.ClaimProven {
		return got, nil
	}
	return c.keep(ctx, p, l, got)
}

// keep records the proof of a claim answered proven, and says in got where
// nothing was recorded.
func (c *claimCommand) keep(ctx context.Context, p port.Ports, l project.Loaded, got model.VerifyClaim) (model.VerifyClaim, error) {
	recorded, err := recordProof(ctx, p, l, c)
	if err != nil || recorded {
		return got, err
	}
	if got.Why != "" {
		got.Why += "; "
	}
	got.Why += notRecorded
	return got, nil
}

// answer is the claim's answer: a pair that ran and did not prove outweighs
// one that did not run, and proven needs every pair that can be judged to
// prove. A pair no run can judge is named and counted for neither side.
func (t claimTally) answer(got *model.VerifyClaim) {
	count := fmt.Sprintf("%d of %d examples proven", t.proven, t.pairs)
	rest := slices.Concat(t.failed, t.notRun, t.unfit)
	switch {
	case t.noSandbox != "":
		got.Answer, got.Why, got.Unrun = model.VerifyNotChecked, t.noSandbox, true
	case len(t.failed) != 0:
		got.Answer, got.Why = model.ClaimNotProven, count+"; "+strings.Join(rest, "; ")+claimWayOut
	case len(t.notRun) != 0 || t.proven == 0:
		got.Answer, got.Why, got.Unrun = model.VerifyNotChecked, strings.Join(rest, "; "), true
	case len(t.unfit) != 0:
		got.Answer, got.Why = model.ClaimProven, count+"; "+strings.Join(rest, "; ")
	default:
		got.Answer = model.ClaimProven
	}
}

// claimNotRun is why a pair could not be judged: neither for the claim nor
// against it. unfit is a pair no run could judge.
type claimNotRun struct {
	why            string
	sandbox, unfit bool
}

func (e *claimNotRun) Error() string { return e.why }

func notRun(why string) error { return &claimNotRun{why: why} }

func unfit(why string) error { return &claimNotRun{why: why, unfit: true} }

// judge runs one pair: why it does not prove, "" where it does, or a
// *claimNotRun where it cannot be judged.
func (c *claimCommand) judge(ctx context.Context, p port.Ports, l project.Loaded, pair proof.Pair) (string, error) {
	name := c.claim.Line.By.Rule
	at := claimExampleAt(c.rule, pair.Number)
	bad := append([]proof.Example{pair.Bad}, pair.MoreBad...)
	sides := make([]claimPlaced, 0, len(bad)+1)
	for _, e := range append(bad, pair.Good) {
		placed, err := c.place(e, at)
		if err != nil {
			return "", err
		}
		sides = append(sides, placed)
	}
	// an example that already holds the name would have it printed back
	for _, s := range sides[:len(bad)] {
		for _, f := range s.example {
			if saysWhole(f.Path, name) || saysWhole(string(f.Data), name) {
				return "", unfit("its bad example or its path already says " + name)
			}
		}
	}
	for i, s := range sides {
		out, err := c.start(ctx, p, l, s)
		if err != nil {
			return "", err
		}
		side := claimSideOf(out, name)
		why := side.badProblem(name)
		if i == len(bad) {
			why = side.goodProblem(name)
		}
		if why != "" {
			return why, nil
		}
	}
	return "", nil
}

// claimExampleAt is where the rule's binding says the example of pair number
// lies, "" where no binding does.
func claimExampleAt(rule model.Rule, number int) string {
	for _, b := range rule.Bindings {
		if b.Pair == number && b.PairPath != "" {
			return b.PairPath
		}
	}
	return ""
}

// claimPlaced is one side laid out: the example's files, and what {file} of
// the command stands for.
type claimPlaced struct {
	example []model.File
	file    string
}

// place lays e out at its path: a file at the pair's path, else under its own
// name; a tree as the root of the folder. An example never takes the place of
// one of the claim's files.
func (c *claimCommand) place(e proof.Example, at string) (claimPlaced, error) {
	files, file := e.Files, "."
	if len(files) == 0 {
		if at == "" {
			at = e.Name
		}
		files, file = []model.File{{Path: at, Data: e.Data}}, "./"+at
	}
	out := claimPlaced{file: file, example: make([]model.File, 0, len(files))}
	for _, f := range files {
		if err := proof.Confine(f.Path); err != nil {
			return claimPlaced{}, unfit("the path of the example " + model.Shown(f.Path) + " names no place in a folder")
		}
		if slices.ContainsFunc(c.files, func(own model.File) bool { return model.PathsOverlap(own.Path, f.Path) }) {
			return claimPlaced{}, unfit("the example lies where a file of the claim does: " + model.Shown(f.Path))
		}
		data, err := proof.Planted(f.Data)
		if err != nil {
			return claimPlaced{}, unfit("the example cannot be placed: " + err.Error())
		}
		out.example = append(out.example, model.File{Path: f.Path, Data: data})
	}
	return out, nil
}

// start runs the command on one side in a sandboxed folder of its own. Every
// way it does not end by itself is a *claimNotRun, but the caller's cancel.
func (c *claimCommand) start(ctx context.Context, p port.Ports, l project.Loaded, s claimPlaced) (_ model.Output, err error) {
	failed := func(err error) error {
		if cerr := ctx.Err(); cerr != nil {
			return cerr
		}
		if errors.Is(err, port.ErrUnavailable) {
			return &claimNotRun{sandbox: true, why: "sandbox missing, and a claim's command runs in none but it " +
				"(`sandbox = \"netblock\"` in the settings turns it on, where the system has a block): " + err.Error()}
		}
		return notRun(err.Error())
	}
	sc, err := p.Sandbox.Prepare(ctx, model.Prepare{Level: model.Sandboxed, Fixtures: slices.Concat(c.files, s.example)})
	if err != nil {
		return model.Output{}, failed(err)
	}
	defer func() {
		if rerr := p.Sandbox.Release(sc); rerr != nil && err == nil {
			err = fmt.Errorf("the scratch folder of a claim's command could not be removed: %w", rerr)
		}
	}()
	args := make([]string, 0, len(c.claim.Line.Try)-1)
	for _, a := range c.claim.Line.Try[1:] {
		args = append(args, strings.ReplaceAll(a, "{file}", s.file))
	}
	out, err := p.Steps.TryCommand(ctx, model.TryCommand{Root: l.Root, Name: c.claim.Line.Try[0], Program: c.program, Args: args, Scratch: sc})
	switch {
	case err != nil:
		return model.Output{}, failed(err)
	case out.Code < 0:
		return model.Output{}, notRun("a signal ended the command")
	case out.Cut:
		return model.Output{}, notRun("the command printed more than is read")
	}
	return out, nil
}
