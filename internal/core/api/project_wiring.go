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

// ProjectWiringOf is every line the project form of init prints: for each
// tool the import and the install line of its adapter, read from the plugin
// host, then the hook lines per tier, the CI line, the pointer line for
// AGENTS.md and the ignore line of the state file. No line names a file. It reads and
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

// toolLines are the import lines and the install line of one tool's adapter:
// an import line for each preset file that names where it is imported.
func toolLines(tool string, m modelplugin.Tool, line LineMaker) ([]model.WiringLine, error) {
	out := importLines(tool, m)
	if m.Wiring == nil || len(m.Wiring.Install) == 0 {
		return out, nil
	}
	text, err := lineOrWords(line, m.Wiring.Install)
	if err != nil {
		return nil, fmt.Errorf("the install line of %s: %w", tool, err)
	}
	return append(out, model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text, Where: installPlace(tool, m.Programs)}), nil
}

// importLines are the lines that import m's preset files into the project's
// config: the first file's as wiring.import says it, each further file's as its
// own import does.
func importLines(tool string, m modelplugin.Tool) []model.WiringLine {
	if m.Preset == nil {
		return nil
	}
	var out []model.WiringLine
	add := func(file, at string, form modelplugin.WiringForm) {
		out = append(out, model.WiringLine{
			Kind: model.WiringImport, Tool: tool,
			Text:  modelplugin.Shown(file),
			Where: "the config of " + tool + " at " + modelplugin.Shown(at) + ", as a " + string(form),
		})
	}
	if m.Wiring != nil && m.Wiring.Import != nil {
		add(m.Preset.Path, m.Wiring.Import.At, m.Wiring.Import.Form)
	}
	for _, x := range m.Preset.More {
		if x.Import != nil {
			add(x.Path, x.Import.At, x.Import.Form)
		}
	}
	return out
}

// installPlace is where a tool's install line goes. A grant that names a place
// of its own below the project is of a tool whose install lands there, and a
// pinned find starts no program below the project: the words say so, and where
// to name one outside it. Any other tool is installed on the machine, and the
// short words are all it needs.
func installPlace(tool string, programs []modelplugin.Program) string {
	below := slices.ContainsFunc(programs, func(p modelplugin.Program) bool { return p.At != nil || p.Script != nil })
	if !below {
		return "a shell, run once, to get " + tool
	}
	return "a shell in the project, run once, to get " + tool + " for your own runs. gragas starts no program below the project: " +
		"install one outside it too, and name it under tool-paths in the settings file or in the tools file"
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
	return []model.WiringLine{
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
