package coreapi

// The journal of a root, listed: each run of the file journal, from what it
// holds. An answer names the root by its digest, never by its folder
// (cli.commands.24).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// JournalSchema is the schema number of JournalListing and Restoration: 2
// since a run lost its torn count and its end time and the root became the
// folder's digest. Recovery and the cache clear documents keep their own.
const JournalSchema = 2

// ErrNoRun is a run id the journal holds no record of.
var ErrNoRun = errors.New("the journal holds no record of that run")

// ErrRunOpen is a run that has not ended, which restore cannot tell a moved
// file from: recover settles it first.
var ErrRunOpen = errors.New("the run has not ended, so it is still open")

// The types below live in the model, so the kit can name them.
type (
	// JournalRun is one run, as the model holds it.
	JournalRun = model.JournalRun
	// JournalListing is the runs of one root, as the model holds it.
	JournalListing = model.JournalListing
)

// runOf is run as a listing shows it; saidCommand says the command.
func runOf(run model.FileRun) JournalRun {
	e := apply.ExtraOf(run)
	out := JournalRun{Run: run.ID, Command: saidCommand(e.Command), Plan: e.Plan, State: e.State(run), Began: run.Began, Files: []string{}}
	for _, k := range run.Kept {
		out.Files = append(out.Files, k.Path)
	}
	return out
}

// JournalList lists the runs of root from its file journal, oldest first. A
// root with no journal holds no runs.
func JournalList(_ context.Context, ports port.Ports, root model.Root) (JournalListing, error) {
	runs, err := ports.FileJournal.Runs(root)
	if err != nil {
		return JournalListing{}, fmt.Errorf("the journal could not be read: %w", err)
	}
	out := JournalListing{Schema: JournalSchema, Runs: []JournalRun{}}
	if len(runs) > 0 {
		out.Root = rootDigest(root)
	}
	for _, run := range slices.Backward(runs) {
		out.Runs = append(out.Runs, runOf(run))
	}
	return out, nil
}

// ShownPlans hides each login and each listed name in the plan of a run of got
// that is no digest in form, since a record can hold any text there. Where the
// names list cannot be read, such a plan is Unshown.
func ShownPlans(owned port.Owned, namesFile string, got JournalListing) {
	for i, run := range got.Runs {
		// Start names a digest in form by its algorithm, and "" by ""
		if run.Plan == "" || strings.HasPrefix(model.Digest(run.Plan).Start(), digest.Prefix) {
			continue
		}
		said, err := MaskEnding(owned, namesFile)
		if err != nil {
			got.Runs[i].Plan = Unshown
			continue
		}
		got.Runs[i].Plan = said(run.Plan)
	}
}

// rootDigest is the digest a listing names root by.
func rootDigest(root model.Root) string { return digest.Prefixed([]byte(root)) }

// ExtraOf is the extra run began with, decoded: the command tree reads a
// run's command, plan and word through the operations, never the write path.
func ExtraOf(run model.FileRun) model.RunExtra { return apply.ExtraOf(run) }

// ExtraBytes is e as the extra a run of the file journal begins with.
func ExtraBytes(e model.RunExtra) ([]byte, error) {
	b, err := apply.ExtraBytes(e)
	if err != nil {
		return nil, fmt.Errorf("the extra of a run: %w", err)
	}
	return b, nil
}
