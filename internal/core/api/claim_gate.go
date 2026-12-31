package coreapi

// Whether a claim's command may start: on a person's machine only with that
// person's recorded yes to its digest; on CI, where there is no record and no
// line to approve with, only when all the digest covers is the same at the
// merge base of the base ref, read there by the same readers.

import (
	"context"
	"errors"
	"io/fs"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// claimGate is whether a command may start: it may where why is "". unrun is
// that it was to run here and may not; a command new on CI was not to run.
type claimGate struct {
	why   string
	unrun bool
}

const (
	claimNotApproved = "this machine holds no yes to its command: read it with `gragas verify approve`"
	claimNewOnCI     = "new or changed since the merge base, so CI does not run it: it runs once the change is on the base branch"
)

// claimsOf says which project's commands a gate is asked of, and how.
type claimsOf struct {
	start, pinFile string
	l              project.Loaded
	ask            ProjectAsk
	say            proof.Say
}

// claimGates is the gate of each of commands, those of the project of.
func claimGates(ctx context.Context, p port.Ports, of claimsOf, commands []claimCommand) ([]claimGate, error) {
	gates := make([]claimGate, len(commands))
	var at claimsThen
	var none claimGate
	if of.ask.CI && len(commands) != 0 {
		at, none = claimsAtBase(ctx, p, of)
	}
	for i, c := range commands {
		switch {
		case of.ask.CI && none.why != "":
			gates[i] = none
		case of.ask.CI && !at.lines[claimLineOf(c.claim)]:
			// said before what is missing here: it was not to run
			gates[i] = claimGate{why: claimNewOnCI}
		case c.digest == "":
			gates[i] = claimGate{why: c.why, unrun: true}
		case of.ask.CI:
			if !at.digests[c.digest] {
				gates[i] = claimGate{why: claimNewOnCI}
			}
		default:
			approved, err := p.Trust.Commands().Approved(ctx, c.digest)
			if err != nil {
				return nil, err
			}
			if !approved {
				gates[i] = claimGate{why: claimNotApproved, unrun: true}
			}
		}
	}
	return gates, nil
}

// claimsThen are the claims of the merge base: their lines, and the digests of
// their commands.
type claimsThen struct {
	lines   map[claimLine]bool
	digests map[model.Digest]bool
}

// claimsAtBase are the claims of the project as the merge base of HEAD and the
// base ref holds it, or why no command may run. A base that has no pin has no
// claim, so every one is new.
func claimsAtBase(ctx context.Context, p port.Ports, of claimsOf) (claimsThen, claimGate) {
	refused := func(why string) (claimsThen, claimGate) {
		return claimsThen{}, claimGate{why: "what the merge base holds could not be read, so nothing runs: " + why, unrun: true}
	}
	h, base, why := mergeBase(ctx, of.l, of.ask)
	if why != "" {
		return refused(why)
	}
	at, err := newRevTree(ctx, p.Tree, h, of.l.Root, base, false)
	if err != nil {
		return refused(err.Error())
	}
	if _, err := at.Stat(of.l.Root, of.l.PinPath); errors.Is(err, fs.ErrNotExist) {
		return claimsThen{}, claimGate{}
	}
	p.Tree = newRevFolders(at)
	// the packages are the ones the base itself holds, not today's
	_, then, err := claimCommands(ctx, p, of, func(l project.Loaded, _ model.Book) (project.Loaded, error) {
		pins, err := packagePinsAt(ctx, p, h, l, base)
		return l.WithPackages(pins), err
	})
	if err != nil {
		return refused(err.Error())
	}
	out := claimsThen{lines: map[claimLine]bool{}, digests: map[model.Digest]bool{}}
	for _, c := range then {
		out.lines[claimLineOf(c.claim)] = true
		if c.digest != "" {
			out.digests[c.digest] = true
		}
	}
	return out, claimGate{}
}
