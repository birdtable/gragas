package coreapi

// The record that a claim's command proved its rule: verify writes it, check
// reads it and starts nothing. It lies in the machine's state folder alone,
// keyed by all that was judged.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// claimJudging numbers how a proof is judged: raise it when what makes a side
// count changes, so no older record stands.
const claimJudging = 1

// claimProofKey is what a proof is recorded under: the digest a yes is to, the
// program file that ran, and how it was judged.
func claimProofKey(command model.Digest, binary string) (model.Digest, error) {
	b, err := canon.Encode(canon.Object{
		"kind": canon.String("claim-proof"), "command": canon.String(command),
		"program": canon.String(binary), "judging": canon.Int(claimJudging),
	}, canon.Canonical)
	if err != nil {
		return "", fmt.Errorf("the proof of a claim could not be digested: %w", err)
	}
	return model.Digest(model.CommandPrefix + digest.Prefixed(b)), nil
}

// notRecorded is what verify says beside a proof it could not record.
const notRecorded = "nothing was recorded, since the program changed while it ran, so check says claimed"

// recordProof records that c proved its rule, and says so. It records nothing
// where the program file is no longer the one digested before it ran.
func recordProof(ctx context.Context, p port.Ports, l project.Loaded, c *claimCommand) (bool, error) {
	now, err := p.Steps.ClaimProgram(ctx, l.Root, c.claim.Line.Try[0])
	if err != nil || now.Path != c.program || now.Digest != c.binary {
		return false, ctx.Err()
	}
	key, err := claimProofKey(c.digest, c.binary)
	if err != nil {
		return false, err
	}
	err = p.Trust.Proofs().Approve(ctx, model.Approval{
		Digest: key, Ref: string(c.rule.ID) + " " + c.claim.Line.By.Tool,
		Grants: model.Digest(strings.TrimPrefix(string(key), model.CommandPrefix)),
	})
	if err != nil {
		return false, fmt.Errorf("the proof of a claim could not be recorded: %w", err)
	}
	return true, nil
}

// claimLine names one line of the pin's claims on one rule.
type claimLine struct {
	rule model.RuleID
	line string
}

// claimLineOf is the claimLine of c.
func claimLineOf(c project.Claimed) claimLine {
	return claimLine{c.Rule, fmt.Sprintf("%q %q %q %q %q", c.Line.By.Tool, c.Line.By.Rule, c.Line.In, c.Line.Files, c.Line.Try)}
}

// claimsProven is each claim line whose proof stands for the project as it is
// now: the record of this very command, program and judging, and away from CI
// the yes to it still there. It starts nothing. What cannot be read proves
// nothing, so it is never an error but the run's own end.
func claimsProven(ctx context.Context, p port.Ports, l project.Loaded, book model.Book, ask ProjectAsk, say proof.Say) map[claimLine]bool {
	out := map[claimLine]bool{}
	if !slices.ContainsFunc(l.Pin.Changes, func(c model.PinChange) bool { return len(c.Try) != 0 }) {
		return out
	}
	commands, err := claimCommandsOf(ctx, p, l, book, ask, say)
	if err != nil {
		return out
	}
	for _, c := range commands {
		if c.digest == "" {
			continue
		}
		key, err := claimProofKey(c.digest, c.binary)
		if err != nil {
			continue
		}
		if ok, err := p.Trust.Proofs().Approved(ctx, key); err != nil || !ok {
			continue
		}
		if !ask.CI {
			if ok, err := p.Trust.Commands().Approved(ctx, c.digest); err != nil || !ok {
				continue
			}
		}
		out[claimLineOf(c.claim)] = true
	}
	return out
}
