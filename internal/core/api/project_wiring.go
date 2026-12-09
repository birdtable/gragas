package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// LineMaker is the one line maker of the command tree: argv as the line a
// person pastes, in the run's shell, or the error that names the word no line
// can carry. Every text of a wiring line that is a command is made by it, and
// none is joined by hand.
type LineMaker func(argv []string) (string, error)

// ProjectWiringAsk is what the wiring of a project is made from.
type ProjectWiringAsk struct {
	// Root is the project's folder, where the plugins are installed.
	Root model.Root
	// Tools are the tools whose config gets the preset, named as a binding
	// names its tool.
	Tools []string
	// Ignore is the state file's path, which the config's one path function
	// names, relative to the project root.
	Ignore string
	// Line makes every command line.
	Line LineMaker
}

// The words the printed lines run: gragas's own, made by the line maker.
var (
	checkArgv   = []string{"gragas", "check"}
	pointerArgv = []string{"gragas", "status"}
)

// ProjectWiringOf is every line the project form of init prints: for each
// tool the import and the install line of its adapter, read from the plugin
// host, then the hook lines per tier, the CI line, the pointer line for
// AGENTS.md and the ignore line of the state file. It reads and writes
// nothing of the project. A tool with no adapter on this host gets no import
// and no install line and is named in Without. A command line that the line
// maker cannot make is an error that names the line, and none is printed.
func ProjectWiringOf(ctx context.Context, p port.Ports, ask ProjectWiringAsk) (model.ProjectWiring, error) {
	out := model.ProjectWiring{Schema: model.ProjectWiringSchema, Lines: []model.WiringLine{}}
	by, _, err := choosePlugins(ctx, p.Plugins, ask.Root, nil)
	if err != nil {
		return out, fmt.Errorf("the adapters of this host could not be read: %w", err)
	}
	tools := slices.Clone(ask.Tools)
	slices.Sort(tools)
	for _, tool := range slices.Compact(tools) {
		pl, ok := by[tool]
		if !ok {
			out.Without = append(out.Without, tool)
			continue
		}
		lines, lerr := toolLines(tool, pl.Manifest(), ask.Line)
		if lerr != nil {
			return model.ProjectWiring{}, errors.Join(lerr, closePresetPlugins(by))
		}
		out.Lines = append(out.Lines, lines...)
	}
	if err := closePresetPlugins(by); err != nil {
		return model.ProjectWiring{}, err
	}
	own, err := ownLines(ask)
	if err != nil {
		return model.ProjectWiring{}, err
	}
	out.Lines = append(out.Lines, own...)
	return out, nil
}

// toolLines are the import and the install line of one tool's adapter.
func toolLines(tool string, m modelplugin.Manifest, line LineMaker) ([]model.WiringLine, error) {
	var out []model.WiringLine
	if m.Wiring == nil {
		return out, nil
	}
	if im := m.Wiring.Import; im != nil && m.Preset != nil {
		out = append(out, model.WiringLine{
			Kind: model.WiringImport, Tool: tool,
			Text:  modelplugin.Shown(m.Preset.Path),
			Where: "the config of " + tool + " at " + modelplugin.Shown(im.At) + ", as a " + string(im.Form),
		})
	}
	if len(m.Wiring.Install) > 0 {
		text, err := line(m.Wiring.Install)
		if err != nil {
			return nil, fmt.Errorf("the install line of %s: %w", tool, err)
		}
		out = append(out, model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text, Where: "a shell, run once, to get " + tool})
	}
	return out, nil
}

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and the ignore line.
func ownLines(ask ProjectWiringAsk) ([]model.WiringLine, error) {
	check, err := ask.Line(checkArgv)
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	pointer, err := ask.Line(pointerArgv)
	if err != nil {
		return nil, fmt.Errorf("the line that points at the rules: %w", err)
	}
	hook := func(tier, text, where string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text, Where: where}
	}
	return []model.WiringLine{
		// the agent's hook is the form the rulebook form prints, one source
		hook(model.TierAgent, GuardEditLine, "the agent's settings, as the hook that reads each edit"),
		hook(model.TierPreCommit, check, "the pre-commit hook"),
		hook(model.TierPrePush, check, "the pre-push hook"),
		{Kind: model.WiringCI, Text: check, Where: "one step of your CI"},
		{Kind: model.WiringPointer, Text: pointer, Where: "AGENTS.md, as the line that points the agent at the rules"},
		{Kind: model.WiringIgnore, Text: ask.Ignore, Where: ".gitignore"},
	}, nil
}

// WithoutAdapter is the one row of the plan that names the tools with no
// adapter on this host, "" when every tool has one.
func WithoutAdapter(w model.ProjectWiring) string {
	if len(w.Without) == 0 {
		return ""
	}
	return fmt.Sprintf("no adapter on this host for %s, so no import and no install line is printed for them", strings.Join(w.Without, ", "))
}
