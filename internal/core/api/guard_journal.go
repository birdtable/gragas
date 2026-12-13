package coreapi

// What the guard keeps in the file journal: each refusal it makes, and a
// crash of its own (agents.guards.1: a refusal is journalled). Neither writes
// a file of the root, so each is a run begun with its word in the extra and
// ended done at once.

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// journalRefusal journals the refusal of the guard command named in the file
// journal of ask's root, under guardRun's run and ask's engine: the word
// refused, the file and every lifecycle field the change touched, and why.
func journalRefusal(p port.Ports, ask GuardAsk, command string, g model.Guard, why string) error {
	// The run of the refusal's own is named by the input and why, so two
	// refusals at one instant are two runs.
	ask.Input = append(append([]byte{}, ask.Input...), why...)
	fields := make([]map[string]string, 0, len(g.Changes))
	for _, c := range g.Changes {
		fields = append(fields, map[string]string{"entity": c.Entity, "field": c.Field})
	}
	detail, err := json.Marshal(map[string]any{"path": g.Path, "why": why, "fields": fields})
	if err != nil {
		return fmt.Errorf("encode the refusal detail: %w", err)
	}
	return journalWord(p, ask, "the refusal", model.RunExtra{Command: command, Engine: ask.Engine, Word: "refused", File: g.Path, Detail: detail})
}

// JournalGuardCrash journals the crash of a guard, guard edit or guard staged
// as command names it, from the root's crash path, with the word crash. It
// never holds the panic's text, which is the crashed code's and may carry
// anything the change held; the trace is on standard error.
func JournalGuardCrash(_ context.Context, p port.Ports, ask GuardAsk, command string) error {
	detail, err := json.Marshal(map[string]string{"why": command + " hit a bug and stopped, so the change is refused"})
	if err != nil {
		return fmt.Errorf("encode the crash detail: %w", err)
	}
	return journalWord(p, ask, "the crash", model.RunExtra{Command: command, Engine: ask.Engine, Word: "crash", Detail: detail})
}

// journalWord begins a run of the file journal of ask's root, under
// guardRun's run, with e as its extra, and ends it done at once: it writes
// no file. what names the run in an error.
func journalWord(p port.Ports, ask GuardAsk, what string, e model.RunExtra) error {
	extra, err := apply.ExtraBytes(e)
	if err != nil {
		return fmt.Errorf("encode %s: %w", what, err)
	}
	ch, err := p.FileJournal.Begin(ask.Root, guardRun(p, ask), extra)
	if err != nil {
		return fmt.Errorf("%s could not be journalled: %w", what, err)
	}
	if err := ch.Done(); err != nil {
		return fmt.Errorf("%s could not be journalled: %w", what, err)
	}
	return nil
}
