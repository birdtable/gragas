package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/plugins"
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
	// Source and Version are the pin's, which an install line's {source} and
	// {version} name.
	Source, Version string
	// Build answers the build's package name a plugin's locate names, read
	// from the release, for an import target's {build}. It is asked only for
	// a target that holds {build}; nil answers that no release is read.
	Build func(ctx context.Context, l modelplugin.Locate) (string, error)
}

// PresetsDir is the folder init places a tool's files in, one folder per
// tool below it, relative to the folder that holds .gragas/.
const PresetsDir = ".gragas/presets"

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
// tool the extends line (an import of its real target) or the setting that
// points it at a placed file, and the install line of its adapter, read from
// the plugin host, then the hook lines per tier, the CI line, the pointer
// line for AGENTS.md and the ignore line of the state file. The files a tool
// that cannot extend gets placed are named in Placed, for init to write;
// this writes none of them. The agent's hook line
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
		lines, placed, lerr := toolLines(ctx, tool, pl.Manifest(), ask)
		if lerr != nil {
			return model.ProjectWiring{}, errors.Join(lerr, closePresetPlugins(by))
		}
		out.Lines = append(out.Lines, lines...)
		out.Placed = append(out.Placed, placed...)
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

// toolLines are the lines of one tool's adapter, and the files placed for it.
// A tool whose config extends the installed build gets the extends line: the
// import's target, its {build} filled with the build's package name. One that
// cannot gets each name of place as a file below PresetsDir/<tool>/, and the
// setting that points the tool at one, its {file} filled with that file's
// path. Either gets the install line, each word's {source} and {version}
// filled with the pin's. A filled text is the plugin's template and the
// project's or the release's values, so every one is made by the line maker
// or printed through plugin.Shown, and a tool or a name of place that is not
// one step is refused here again, as the opener refused it.
func toolLines(ctx context.Context, tool string, m modelplugin.Manifest, ask ProjectWiringAsk) ([]model.WiringLine, []model.WiringPlaced, error) {
	var out []model.WiringLine
	var placed []model.WiringPlaced
	if w := m.Wiring; m.Extends && w != nil && w.Import != nil {
		target, err := importTarget(ctx, tool, m, ask)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, model.WiringLine{
			Kind: model.WiringImport, Tool: tool, Text: target,
			Where: "the config of " + tool + " at " + modelplugin.Shown(w.Import.At) + ", as a " + string(w.Import.Form),
		})
	}
	if !m.Extends && m.Place != nil {
		var err error
		if placed, err = placedOf(tool, m.Place); err != nil {
			return nil, nil, err
		}
		line, err := settingLine(tool, m.Setting, ask.Line)
		if err != nil {
			return nil, nil, err
		}
		out = append(out, line)
	}
	if w := m.Wiring; w != nil && len(w.Install) > 0 {
		argv := make([]string, len(w.Install))
		for i, word := range w.Install {
			var err error
			if argv[i], err = modelplugin.Fill(word, map[string]string{modelplugin.HoleSource: ask.Source, modelplugin.HoleVersion: ask.Version}); err != nil {
				return nil, nil, fmt.Errorf("the install line of %s: %w", tool, err)
			}
		}
		text, err := lineOrWords(ask.Line, argv)
		if err != nil {
			return nil, nil, fmt.Errorf("the install line of %s: %w", tool, err)
		}
		out = append(out, model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text, Where: "a shell, run once, to get " + tool})
	}
	return out, placed, nil
}

// importTarget is the import's target with {build} filled, printed through
// plugin.Shown. The build's name is asked of ask.Build only when the target
// holds {build}, and a target that does with no locate or no reader of the
// release is refused, since its line would name no real target.
func importTarget(ctx context.Context, tool string, m modelplugin.Manifest, ask ProjectWiringAsk) (string, error) {
	t := m.Wiring.Import.Target
	holes, err := modelplugin.Holes(t, modelplugin.HoleBuild)
	if err != nil {
		return "", fmt.Errorf("the extends line of %s: %w", tool, err)
	}
	vals := map[string]string{}
	if len(holes) > 0 {
		if m.Locate == nil || ask.Build == nil {
			return "", fmt.Errorf("the extends line of %s names {build}, and no locate of its plugin and release names the build", tool)
		}
		if vals[modelplugin.HoleBuild], err = ask.Build(ctx, *m.Locate); err != nil {
			return "", fmt.Errorf("the extends line of %s: %w", tool, err)
		}
	}
	filled, err := modelplugin.Fill(t, vals)
	if err != nil {
		return "", fmt.Errorf("the extends line of %s: %w", tool, err)
	}
	return modelplugin.Shown(filled), nil
}

// placedOf is each name of place as the file init places below
// PresetsDir/<tool>/, the tool and each name held again to one step.
func placedOf(tool string, place []string) ([]model.WiringPlaced, error) {
	if !plugins.PlacedStep(tool) {
		return nil, fmt.Errorf("the tool %s is not one folder name below %s, so no file is placed for it", modelplugin.Shown(tool), PresetsDir)
	}
	out := make([]model.WiringPlaced, 0, len(place))
	for _, name := range place {
		if !plugins.PlacedStep(name) {
			return nil, fmt.Errorf("the plugin of %s names the file %s to place, which is not one name below %s/%s", tool, modelplugin.Shown(name), PresetsDir, tool)
		}
		out = append(out, model.WiringPlaced{Tool: tool, Path: placedPath(tool, name)})
	}
	return out, nil
}

// placedPath is where init places the file name of tool.
func placedPath(tool, name string) string { return PresetsDir + "/" + tool + "/" + name }

// settingLine is the setting that points tool at its placed file: the file's
// path at a key of its config, or the words of its command line with {file}
// filled, made by the line maker. The opener holds a setting to place, so a
// tool with files to place and no setting is refused here too.
func settingLine(tool string, s *modelplugin.Setting, line LineMaker) (model.WiringLine, error) {
	switch {
	case s != nil && s.At != nil && s.Argv == nil:
		if !plugins.PlacedStep(s.At.File) {
			return model.WiringLine{}, fmt.Errorf("the setting of %s names the file %s, which is not one name of place", tool, modelplugin.Shown(s.At.File))
		}
		return model.WiringLine{
			Kind: model.WiringSetting, Tool: tool, Text: placedPath(tool, s.At.File),
			Where: "the config of " + tool + " at " + modelplugin.Shown(s.At.At) + ", as a " + string(s.At.Form),
		}, nil
	case s != nil && s.Argv != nil && s.At == nil:
		if !plugins.PlacedStep(s.Argv.File) {
			return model.WiringLine{}, fmt.Errorf("the setting of %s names the file %s, which is not one name of place", tool, modelplugin.Shown(s.Argv.File))
		}
		argv := make([]string, len(s.Argv.Argv))
		for i, word := range s.Argv.Argv {
			var err error
			if argv[i], err = modelplugin.Fill(word, map[string]string{modelplugin.HoleFile: placedPath(tool, s.Argv.File)}); err != nil {
				return model.WiringLine{}, fmt.Errorf("the setting of %s: %w", tool, err)
			}
		}
		text, err := lineOrWords(line, argv)
		if err != nil {
			return model.WiringLine{}, fmt.Errorf("the setting of %s: %w", tool, err)
		}
		return model.WiringLine{Kind: model.WiringSetting, Tool: tool, Text: text, Where: "the words of the command line that runs " + tool}, nil
	}
	return model.WiringLine{}, fmt.Errorf("the plugin of %s places files and holds no one setting that points the tool at one", tool)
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

// CIFailOn are the kinds of finding the CI line init prints ends on, and no
// other: a file init placed that differs from the lock, and an upgrade owed.
// Every other finding leaves that run at exit 0 unless the project sets
// --fail-on itself.
func CIFailOn() []model.GateKind {
	return []model.GateKind{model.GateInstalledFileDiffers, model.GateUpgradeOwed}
}

// ciFailOnFlag is check's flag that names the kinds a run ends on, as the CI
// line passes it.
const ciFailOnFlag = "--fail-on"

// CIArgv is the words of the CI line: the check, with --fail-on set to
// CIFailOn, its kinds as one word joined by commas.
func CIArgv() []string {
	kinds := make([]string, 0, len(CIFailOn()))
	for _, k := range CIFailOn() {
		kinds = append(kinds, string(k))
	}
	return []string{"gragas", "check", ciFailOnFlag, strings.Join(kinds, ",")}
}

// ciKinds is CIFailOn as the CI line's place says it.
func ciKinds() string {
	words := make([]string, 0, len(CIFailOn()))
	for _, k := range CIFailOn() {
		words = append(words, string(k))
	}
	return strings.Join(words, " and ")
}

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and the ignore line. The CI step is the check with --fail-on set to
// CIFailOn, one word of its kinds joined by commas.
func ownLines(ask ProjectWiringAsk) ([]model.WiringLine, error) {
	// the words the printed lines run are gragas's own, made by the line maker
	check, err := lineOrWords(ask.Line, []string{"gragas", "check"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	ci, err := lineOrWords(ask.Line, CIArgv())
	if err != nil {
		return nil, fmt.Errorf("the line that runs check in CI: %w", err)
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
		{Kind: model.WiringCI, Text: ci, Where: "one step of your CI, which ends on " + ciKinds() + " alone"},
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
