package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// BindEntries asks the tool of a binding, through its installed plugin, for
// what it reads from the preset the plugin makes of that binding alone.
func BindEntries(p port.Ports, ask ProjectAsk, root model.Root) EntriesOfBinding {
	return func(ctx context.Context, b model.Binding) (out BindRead, err error) {
		in, err := readBook(ctx, p, root, ask.Releases.Say)
		if err != nil {
			return out, err
		}
		served, err := presetPlugins(ctx, p, root, in.tested)
		if err != nil {
			return out, err
		}
		defer func() { err = errors.Join(err, closePresetPlugins(served)) }()
		pl, ok := served[b.Tool]
		if !ok {
			return out, &model.RuleRefused{Msg: "no installed plugin serves " + b.Tool, Hint: "add the plugin with gragas plugin add, then approve it with gragas plugin approve", NotReady: true}
		}
		// build takes an entry by the rules it serves, and the rule being bound
		// has no id yet
		alone := link.Entry{Binding: b, Rules: []model.RuleID{"new"}}
		asked := askBuilds(ctx, p, root, in.rep.Book, served, map[string][]link.Entry{b.Tool: {alone}})
		if asked.unasked != nil {
			return out, asked.unasked
		}
		if err := asked.failed[0]; err != nil {
			return out, fmt.Errorf("the plugin of %s built no file: %w", b.Tool, err)
		}
		answer := asked.answers[0]
		if err := judgeReleaseBuild(pl.Manifest(), asked.packages[0], answer); err != nil {
			return out, fmt.Errorf("%s answered a build that is refused: %w", b.Tool, maskedFrom(pl, err))
		}
		out.OneFile = !proof.TakesTrees(pl.Manifest())
		for _, f := range presetFilesOf(b.Tool, pl.Manifest(), answer) {
			got, err := ask.entriesOf(ctx, in.tested, b.Tool, plugin.Target(b.Target), path.Base(f.File.Path), f.File.Data)
			if err != nil {
				return out, err
			}
			out.Entries = append(out.Entries, got...)
		}
		for _, n := range answer.NotDone {
			out.Notes = append(out.Notes, n.Why)
		}
		return out, nil
	}
}
