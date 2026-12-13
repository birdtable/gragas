package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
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
	// Agents are the lock's agent opt-in: the folders allowed and, for each,
	// the file its agent's hook line goes in (agentHookFiles).
	Agents model.LockAgents
}

// agentHookFiles are the files the agent's hook line goes in, each once, in
// the order the folders are allowed: for each allowed folder, the file the
// lock's hooks row for it names. The folder only says which row; the path is
// the row's own, taken only when it is a path in the project inside that
// folder, as the lock's reader holds it, so no lock points a check at a file
// outside what the project opened to its agents. No row, no file: gragas
// guesses no agent's settings file.
func agentHookFiles(a model.LockAgents) []string {
	var out []string
	for _, folder := range a.Folders {
		for _, h := range a.Hooks {
			if h.Folder == folder && agentFileIn(h.File, folder) && !slices.Contains(out, h.File) {
				out = append(out, h.File)
			}
		}
	}
	return out
}

// agentFileIn is whether file is a path in the project inside folder:
// relative, slash-separated and clean, with no backslash or colon.
func agentFileIn(file, folder string) bool {
	return fs.ValidPath(file) && !strings.ContainsAny(file, `\:`) && strings.HasPrefix(file, folder+"/")
}

// ProjectWiringOf is every line the project form of init prints: for each
// tool the import and the install line of its adapter, read from the plugin
// host, then the hook lines per tier, the CI line, the pointer line for
// AGENTS.md and the ignore line of the state file. The agent's hook line
// names the file the lock names for each allowed agent folder, which a
// check of the project reads it in; no other line names a file. It reads and
// writes nothing of the project. A tool with no adapter on this host gets no import
// and no install line and is named in Without. A command line that the line
// maker cannot make is an error that names the line, and none is printed.
func ProjectWiringOf(ctx context.Context, p port.Ports, ask ProjectWiringAsk) (model.ProjectWiring, error) {
	out := model.ProjectWiring{Schema: model.ProjectWiringSchema, Lines: []model.WiringLine{}}
	tools := slices.Clone(ask.Tools)
	slices.Sort(tools)
	by := map[string]port.Plugin{}
	if len(tools) > 0 {
		// no plugin is opened for a form that names no tool
		var err error
		if by, _, err = choosePlugins(ctx, p.Plugins, ask.Root, nil); err != nil {
			return out, fmt.Errorf("the adapters of this host could not be read: %w", err)
		}
	}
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
		text, err := lineOrWords(line, m.Wiring.Install)
		if err != nil {
			return nil, fmt.Errorf("the install line of %s: %w", tool, err)
		}
		out = append(out, model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text, Where: "a shell, run once, to get " + tool})
	}
	return out, nil
}

// lineOrWords is argv as the line maker writes it. Where the maker gives no
// line to paste (model.ErrInWords: another program in PowerShell or cmd, or a
// shell it does not know) the step is said in words, each word as %q, so the
// wiring still holds it and no run ends for a shell it cannot quote for. A
// word no line can carry is still an error.
func lineOrWords(line LineMaker, argv []string) (string, error) {
	text, err := line(argv)
	if err == nil || !errors.Is(err, model.ErrInWords) {
		return text, err
	}
	words := make([]string, len(argv))
	for i, w := range argv {
		words[i] = fmt.Sprintf("%q", w)
	}
	return "run the program " + strings.Join(words, " ") + " (the program, then its words), by hand", nil
}

// PointerLine is the line AGENTS.md carries to point an agent at the rules:
// the four commands that say what gragas holds the project to. It is prose an
// agent reads, never a shell line, so it is written as it stands and no line
// maker quotes it; <path> and <id> are what the agent fills in.
const PointerLine = "This project's rules are held by gragas: `gragas --help` lists its commands, `gragas status` says where the project stands, `gragas explain <path>` gives the rules a file is held to, and `gragas explain <id>` explains one rule."

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and the ignore line.
func ownLines(ask ProjectWiringAsk) ([]model.WiringLine, error) {
	// the words the printed lines run are gragas's own, made by the line maker
	check, err := lineOrWords(ask.Line, []string{"gragas", "check"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	hook := func(tier, text, where string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text, Where: where}
	}
	// the agent's hook is the form the rulebook form prints, one source; it is
	// the one line whose file gragas names, by the allowed agent folders
	agent := hook(model.TierAgent, GuardEditLine, "the agent's settings, as the hook that reads each edit")
	agent.Files = agentHookFiles(ask.Agents)
	return []model.WiringLine{
		agent,
		hook(model.TierPreCommit, check, "the pre-commit hook"),
		hook(model.TierPrePush, check, "the pre-push hook"),
		{Kind: model.WiringCI, Text: check, Where: "one step of your CI"},
		{Kind: model.WiringPointer, Text: PointerLine, Where: "AGENTS.md, as the line that points the agent at the rules"},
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
