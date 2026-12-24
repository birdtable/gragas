package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// BindEntries asks the tool of a binding, through its installed plugin, for
// what it reads from the preset the plugin makes of that binding alone.
func BindEntries(p port.Ports, ask ProjectAsk, root model.Root) EntriesOfBinding {
	return func(ctx context.Context, b model.Binding) (entries []plugin.Entry, notes []string, err error) {
		in, err := readBook(ctx, p, root, ask.Releases.Say)
		if err != nil {
			return nil, nil, err
		}
		served, err := presetPlugins(ctx, p, root, in.tested)
		if err != nil {
			return nil, nil, err
		}
		defer func() { err = errors.Join(err, closePresetPlugins(served)) }()
		pl, ok := served[b.Tool]
		if !ok {
			return nil, nil, &model.RuleRefused{Msg: "no installed plugin serves " + b.Tool, Hint: "add the plugin with gragas plugin add, then approve it with gragas plugin approve", NotReady: true}
		}
		asked := askPresets(ctx, p, root, served, map[string][]link.Entry{b.Tool: {{Binding: b}}})
		if asked.unasked != nil {
			return nil, nil, asked.unasked
		}
		if err := asked.failed[0]; err != nil {
			return nil, nil, fmt.Errorf("the plugin of %s made no preset: %w", b.Tool, err)
		}
		answer := asked.answers[0]
		if err := plugins.JudgePreset(pl.Manifest(), answer); err != nil {
			return nil, nil, fmt.Errorf("%s answered a preset that is refused: %w", b.Tool, maskedFrom(pl, err))
		}
		for _, f := range presetFilesOf(b.Tool, pl.Manifest(), answer) {
			got, err := ask.entriesOf(ctx, in.tested, b.Tool, plugin.Target(b.Target), path.Base(f.File.Path), f.File.Data)
			if err != nil {
				return nil, nil, err
			}
			entries = append(entries, got...)
		}
		return entries, answer.Notes, nil
	}
}
