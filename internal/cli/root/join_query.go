package root

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// Query asks the rulebook of the working folder (coreapi.Query).
func (k kitSession) Query(ctx context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	return listed(ctx, k, func(ctx context.Context, p port.Ports, r model.Root) (model.QueryAnswer, error) {
		// rule_trials counts a rule's releases by the release tags.
		p.History = k.queryHistory()
		return coreapi.Query(ctx, k.s.reading(p), r, k.s.p.Config.NamesFile, k.s.p.Contract, q)
	})
}

// QueryProject asks the rulebook the project around the working folder pins,
// and the project (coreapi.QueryProject).
func (k kitSession) QueryProject(ctx context.Context, q model.QueryAsk) (model.QueryAnswer, error) {
	return inProjectOf(ctx, k, "query", func(ctx context.Context, p port.Ports, here string) (model.QueryAnswer, error) {
		// The facts are of the files HEAD holds, so the project's git is read.
		p.History = k.queryHistory()
		return coreapi.QueryProject(ctx, k.s.reading(p), here, pinPath, q, k.projectAsk(here))
	})
}

// queryHistory is the history a query reads: one that answers why, where no
// git can be opened.
func (k kitSession) queryHistory() port.History { return k.historyFor("query") }

// historyFor is the history of the command run, or one that answers why.
func (k kitSession) historyFor(run string) port.History {
	h, err := k.s.p.History(run)
	if err != nil {
		return NoHistory{Err: err}
	}
	return h
}

// SchemaTables lists the tables a query can name (coreapi.MaskedSchema).
func (k kitSession) SchemaTables(_ context.Context, name string) model.SchemaTables {
	return coreapi.MaskedSchema(k.s.p.World.Owned, k.s.p.Config.NamesFile, name)
}

// HookPath reads the event of a hook from standard input, at most
// coreapi.MaxHookEvent bytes of it, and places the path at key in the working
// folder (coreapi.HookPath).
func (k kitSession) HookPath(ctx context.Context, key []string) (string, error) {
	var event strings.Builder
	for {
		line, err := k.s.p.World.Terminal.Line(ctx)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", fmt.Errorf("read the event from standard input: %w", err)
		}
		if event.Len()+len(line) >= coreapi.MaxHookEvent {
			return "", fmt.Errorf("the event on standard input is over %d bytes", coreapi.MaxHookEvent)
		}
		event.WriteString(line)
		event.WriteByte('\n')
	}
	here, err := k.s.p.World.Tree.Open("")
	if err != nil {
		return "", fmt.Errorf("the working folder could not be opened: %w", err)
	}
	path, err := coreapi.HookPath(k.s.p.World, here, key, []byte(event.String()))
	if err != nil {
		return "", fmt.Errorf("%w", err)
	}
	return path, nil
}

// Quiet ends the run off standard output (kit.Screen).
func (k kitSession) Quiet() { k.s.quiet = true }

// QueryPaths reads the paths of a query from standard input. An input past
// coreapi.MaxQueryPaths lines is refused there, so one that never ends does
// not fill the memory.
func (k kitSession) QueryPaths(ctx context.Context) ([]string, error) {
	out := []string{}
	for {
		line, err := k.s.p.World.Terminal.Line(ctx)
		if errors.Is(err, io.EOF) {
			return out, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read the paths from standard input: %w", err)
		}
		if len(out) == coreapi.MaxQueryPaths {
			return nil, &model.QueryRefused{Msg: fmt.Sprintf("standard input holds more than %d paths", coreapi.MaxQueryPaths)}
		}
		out = append(out, line)
	}
}
