package coreapi

import (
	"context"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// EnvLineMaker makes the line that sets the variable name to value in the
// shell the run's lines are written for, model.ErrInWords where it has none.
type EnvLineMaker func(name, value string) (string, error)

// baseRefs are the names looked for as the branch a project's own branch
// merges into, in this order.
func baseRefs() []string {
	return []string{"origin/HEAD", "origin/main", "origin/master", "main", "master"}
}

// noCIFile says whether neither the project nor the repository above it has a
// CI file, whose step would name the base ref.
func (w wired) noCIFile() bool {
	return w.hasNoCI() && (w.above == nil || wired{repo: w.above}.hasNoCI())
}

// baseRefLines is the step as init prints it, none where a CI file is there,
// whose own step names the base ref.
func baseRefLines(ctx context.Context, ask ProjectWiringAsk, files wired) []model.WiringLine {
	if !files.noCIFile() {
		return nil
	}
	return []model.WiringLine{baseRefStep(ctx, ask.Root, ask.OpenHistory, ask.Env)}
}

// baseRefStep is the line that names a base ref for the shell that runs check:
// the first of baseRefs that has a merge base with HEAD, or, where none has,
// words that name no ref. init prints it and check says it. It is offered to
// the person alone: nothing here takes the ref for the base.
func baseRefStep(ctx context.Context, root model.Root, open func() (port.History, error), env EnvLineMaker) model.WiringLine {
	const (
		before = "the shell that runs check, before check"
		holds  = "It holds in this shell alone: " + BaseRefKey + " in the settings file keeps it, for every project of yours"
	)
	step := model.WiringLine{Kind: model.WiringEnv, Place: model.WiringPlace{How: model.WiringAsCommand}}
	ref := firstBaseRef(ctx, root, open)
	if ref == "" {
		step.Text = "set " + BaseRefVar + " to the branch this one merges into"
		step.Where = before + ". gragas found no such branch: none of " + strings.Join(baseRefs(), ", ") + " has a merge base with HEAD. " + holds
		return step
	}
	step.Text = "set " + BaseRefVar + " to " + ref
	if env != nil {
		if line, err := env(BaseRefVar, ref); err == nil {
			step.Text = line
		}
	}
	step.Where = before + ". " + ref + " is taken for the branch this one merges into: change it if that is another. " + holds
	return step
}

// firstBaseRef is the first of baseRefs that has a merge base with HEAD, ""
// where none has or no history can be read.
func firstBaseRef(ctx context.Context, root model.Root, open func() (port.History, error)) string {
	h, err := historyOf(open)
	if err != nil {
		return ""
	}
	for _, ref := range baseRefs() {
		if _, err := h.Base(ctx, root, ref, "HEAD"); err == nil {
			return ref
		}
	}
	return ""
}

// baseStepSaid is the step as the row of a placed file says it, "" where a base
// ref is named. The row that has it is one of a project with no CI file, since
// check looks in each for the line and unnamed is told that one is there.
func (c *placedCheck) baseStepSaid(ctx context.Context) string {
	if c.ask.BaseRef != "" {
		return ""
	}
	step := baseRefStep(ctx, c.l.Root, c.ask.OpenHistory, c.ask.Env)
	return "; no base ref is named, so check can't say that the project had no such file before: in " + step.Where + ": " + step.Text
}
