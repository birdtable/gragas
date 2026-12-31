package coreapi

// Which tools a run started without the network block: kept as the steps run,
// by the level each one ran at, and said once, in the run's ending and in its
// JSON answer.

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// UnblockedSteps is steps, and the tools of which a step ran below the
// sandboxed level through it so far, each once, sorted. A tool is named as its
// plugin's manifest names it, whichever of its programs the step ran.
func UnblockedSteps(steps port.Steps) (port.Steps, func() []string) {
	u := unblockedSteps{Steps: steps, ran: &toolsRan{names: map[string]bool{}}}
	return u, u.ran.sorted
}

type unblockedSteps struct {
	port.Steps
	ran *toolsRan
}

// Bind is the port's, with each step that ran told to u beside the scope's own.
func (u unblockedSteps) Bind(ctx context.Context, s plugin.Scope) (port.StepRunner, error) {
	tool, told := s.Manifest.Tool, s.Ran
	s.Ran = func(l plugin.Level) {
		if l != plugin.LevelSandboxed {
			u.ran.add(tool)
		}
		if told != nil {
			told(l)
		}
	}
	return u.Steps.Bind(ctx, s)
}

// toolsRan is a set of tools, which steps running side by side add to.
type toolsRan struct {
	mu    sync.Mutex
	names map[string]bool
}

func (t *toolsRan) add(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.names[name] = true
}

func (t *toolsRan) sorted() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return slices.Sorted(maps.Keys(t.names))
}

// SayUnblocked is the JSON document doc with tools as its first member,
// ran_without_block, or, of a doc that is a list, with it in each entry. With
// no tool, doc is given back as it is.
func SayUnblocked(doc []byte, tools []string) ([]byte, error) {
	if len(tools) == 0 {
		return doc, nil
	}
	value, err := json.Marshal(tools)
	if err != nil {
		return nil, fmt.Errorf("the tools that ran without the network block could not be written: %w", err)
	}
	return withMember(doc, "ran_without_block", value), nil
}
