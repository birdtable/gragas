package coreapi

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// BindEntries asks the tool of a binding, through its installed plugin, for
// what it reads from the preset the plugin makes of that binding alone.
func BindEntries(p port.Ports, ask ProjectAsk, root model.Root) EntriesOfBinding {
	return func(ctx context.Context, b model.Binding, folder bool) (entries []plugin.Entry, notes []string, err error) {
		in, err := readBook(ctx, p, root, ask.Releases.Say)
		if err != nil {
			return nil, nil, err
		}
		served, err := presetPlugins(ctx, p, root, in.tested)
		if err != nil {
			return nil, nil, err
		}
		defer func() { err = errors.Join(err, closePresetPlugins(served)) }()
		pl, err := pluginToBind(served, b, folder)
		if err != nil {
			return nil, nil, err
		}
		// build takes an entry by the rules it serves, and the rule being bound
		// has no id yet
		alone := link.Entry{Binding: b, Rules: []model.RuleID{"new"}}
		asked := askBuilds(ctx, p, root, in.rep.Book, served, map[string][]link.Entry{b.Tool: {alone}})
		if asked.unasked != nil {
			return nil, nil, asked.unasked
		}
		if err := asked.failed[0]; err != nil {
			return nil, nil, fmt.Errorf("the plugin of %s built no file: %w", b.Tool, err)
		}
		answer := asked.answers[0]
		if err := judgeReleaseBuild(pl.Manifest(), asked.packages[0], answer); err != nil {
			return nil, nil, fmt.Errorf("%s answered a build that is refused: %w", b.Tool, maskedFrom(pl, err))
		}
		for _, f := range presetFilesOf(b.Tool, pl.Manifest(), answer) {
			got, err := ask.entriesOf(ctx, in.tested, b.Tool, plugin.Target(b.Target), path.Base(f.File.Path), f.File.Data)
			if err != nil {
				return nil, nil, err
			}
			entries = append(entries, got...)
		}
		for _, n := range answer.NotDone {
			notes = append(notes, n.Why)
		}
		return entries, notes, nil
	}
}

// pluginToBind is the plugin that serves b's tool, refused where none does or
// where b lacks what its tool needs or is given a pair its tool does not take.
func pluginToBind(served map[string]port.Plugin, b model.Binding, folder bool) (port.Plugin, error) {
	pl, ok := served[b.Tool]
	if !ok {
		return nil, &model.RuleRefused{Msg: "no installed plugin serves " + b.Tool, Hint: "add the plugin with gragas plugin add, then approve it with gragas plugin approve", NotReady: true}
	}
	if trees := pl.Manifest().PairTrees; folder && (trees == nil || !*trees) {
		return nil, &model.RuleRefused{Msg: fmt.Sprintf("the plugin of %s %v, and a folder is taken as several", b.Tool, proof.ErrNoTrees), Hint: "give one file each as --bad and --good"}
	}
	return pl, bodyGiven(pl.Manifest(), b)
}

// bodyGiven refuses a binding with no value for a tool that keeps each rule in
// a file of its own: the value is the rule's body, and without it the file
// holds none. An entry bound off needs none.
func bodyGiven(m plugin.Tool, b model.Binding) error {
	if !emptyValue(b.Value) || b.Severity == model.SeverityOff || m.Config == nil || m.Config.RuleFiles == nil {
		return nil
	}
	return &model.RuleRefused{Msg: fmt.Sprintf("%s has no body for the rule %s", b.Tool, b.Key), Hint: "give the rule's body as --value"}
}

// emptyValue says that v gives a rule file no body: no value, blank text, an
// empty object or an empty list.
func emptyValue(v any) bool {
	switch v := v.(type) {
	case nil:
		return true
	case string:
		return strings.TrimSpace(v) == ""
	case map[string]any:
		return len(v) == 0
	case []any:
		return len(v) == 0
	}
	return false
}
