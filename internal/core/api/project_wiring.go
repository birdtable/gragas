package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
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
	// Tiers names the hook files read for the lines of an older init.
	Tiers TierTable
	// Source and Version are the pin's, which an install line names.
	Source, Version string
	// Package is the name the release is published under, as a plugin's npm
	// locate reads it, nil or an error when no release was read.
	Package func(modelplugin.LocateNpm) (string, error)
	// Behind, when set, is told each tool of Tools that runs only behind the
	// network block, in the order of their names.
	Behind func(tool string)
}

// ProjectWiringOf is every line the project form of init prints: for each
// tool the import, setting, install and run lines of its adapter, read from
// the plugin host, then the hook lines per tier, the CI line, the pointer
// line for AGENTS.md and, where gragas does not write it, the ignore line of
// the state file. It writes nothing of the project, and reads its hook files
// only to name in Remove the lines of an older init. A tool with no adapter on
// this host gets no import and no install line and is named in Without. A command line that the line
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
		lines, lerr := toolLines(tool, pl.Manifest(), ask)
		if lerr != nil {
			return model.ProjectWiring{}, errors.Join(lerr, closePresetPlugins(by))
		}
		out.Lines = append(out.Lines, lines...)
		if ask.Behind != nil && onlyBehind(pl.Manifest()) {
			ask.Behind(tool)
		}
	}
	if len(out.Without) > 0 {
		out.Without = ShownPieces(out.Without, tools)
	}
	if err := closePresetPlugins(by); err != nil {
		return model.ProjectWiring{}, err
	}
	// gragas writes the .gitignore of the state file where it is missing, so
	// the line is the person's only where a file there does not say it
	missing, names := stateIgnore(p.Tree, ask.Root, "")
	own, err := ownLines(ask, !missing && !names)
	if err != nil {
		return model.ProjectWiring{}, err
	}
	out.Lines = append(out.Lines, own...)
	out.Remove = removedLines(p, ask.Root, ask.Tiers)
	return out, nil
}

// toolLines are the lines of one tool's adapter. An install step that holds an
// address that may hold a login is said in words without it, so no run ends
// for a plugin's own words.
func toolLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk) ([]model.WiringLine, error) {
	w := m.Wiring
	if w == nil {
		w = &modelplugin.Wiring{}
	}
	out, err := importLines(tool, m, ask)
	if err != nil {
		return nil, err
	}
	setting, err := settingLines(tool, m.Setting, ask.Line)
	if err != nil {
		return nil, err
	}
	out = append(out, setting...)
	if len(w.Install) > 0 {
		text, err := installText(tool, w.Install, ask)
		if err != nil {
			return nil, fmt.Errorf("the install line of %s: %w", tool, err)
		}
		where := installPlace(tool, m.Programs)
		if slices.Contains(w.InstallRaises, modelplugin.InstallRaiseGo) {
			where += ". It also raises the go line of your project"
		}
		out = append(out, model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text, Where: where})
	}
	if w.RunLine != nil {
		// printed as written: it holds a command substitution, which the line
		// maker would quote away
		text, err := modelplugin.Fill(*w.RunLine, map[string]string{"tool": tool})
		if err != nil {
			return nil, fmt.Errorf("the run line of %s: %w", tool, err)
		}
		out = append(out, model.WiringLine{Kind: model.WiringRun, Tool: tool, Text: modelplugin.Shown(text), Where: "a shell in the project, to run " + tool + " yourself"})
	}
	return out, nil
}

// importLines are the lines that import m's preset files into the project's
// config: the first file's as wiring.import says it, each further file's as its
// own import does.
func importLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk) ([]model.WiringLine, error) {
	var imports []modelplugin.PresetImport
	if m.Wiring != nil && m.Wiring.Import != nil {
		imports = append(imports, modelplugin.PresetImport(*m.Wiring.Import))
	}
	if m.Preset != nil {
		for _, x := range m.Preset.More {
			if x.Import != nil {
				imports = append(imports, *x.Import)
			}
		}
	}
	var out []model.WiringLine
	for _, im := range imports {
		text, err := modelplugin.Fill(im.Target, map[string]string{modelplugin.HoleBuild: buildName(m.Locate, ask.Package)})
		if err != nil {
			return nil, fmt.Errorf("the extends line of %s: %w", tool, err)
		}
		out = append(out, model.WiringLine{
			Kind: model.WiringImport, Tool: tool,
			Text:  modelplugin.Shown(text),
			Where: configAt(tool, im.At, im.Form),
		})
	}
	return out, nil
}

// settingLines is the line that points tool at its placed file, none when its
// plugin names no setting.
func settingLines(tool string, s *modelplugin.Setting, line LineMaker) ([]model.WiringLine, error) {
	placed := func(file string) string { return project.PlaceFile{Tool: tool, Name: file}.Path() }
	switch {
	case s == nil:
		return nil, nil
	case s.At != nil:
		return []model.WiringLine{{Kind: model.WiringSetting, Tool: tool, Text: modelplugin.Shown(placed(s.At.File)), Where: configAt(tool, s.At.At, s.At.Form)}}, nil
	case s.Argv != nil:
		words, err := filled(s.Argv.Argv, map[string]string{modelplugin.HoleFile: placed(s.Argv.File)})
		if err != nil {
			return nil, fmt.Errorf("the setting of %s: %w", tool, err)
		}
		text, err := lineOrWords(line, words)
		if err != nil {
			return nil, fmt.Errorf("the setting of %s: %w", tool, err)
		}
		return []model.WiringLine{{Kind: model.WiringSetting, Tool: tool, Text: text, Where: "the words of the command line that runs " + tool}}, nil
	}
	return nil, nil
}

// configAt is where in tool's config a line goes.
func configAt(tool, at string, form modelplugin.WiringForm) string {
	return "the config of " + tool + " at " + modelplugin.Shown(at) + ", as a " + string(form)
}

// filled is words with each placeholder filled from vals.
func filled(words []string, vals map[string]string) ([]string, error) {
	out := make([]string, len(words))
	for i, w := range words {
		var err error
		if out[i], err = modelplugin.Fill(w, vals); err != nil {
			return nil, fmt.Errorf("word %d: %w", i, err)
		}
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

// Releasing is ask filled with what the form's release fills the plugins'
// placeholders with. A release that cannot be read fills no package name: the
// plan of the form ends on why.
func (f ProjectInit) Releasing(ctx context.Context, p port.Ports, root model.Root, ask ProjectWiringAsk) ProjectWiringAsk {
	if over, err := f.overPin(ctx, p, root); err == nil {
		f = over
	}
	ask.Source, ask.Version = f.Source, f.Version
	if got, err := readRelease(ctx, p, f); err == nil {
		ask.Package = atRelease(p.Tree, "", &got).packageName
	}
	return ask
}

// PointerLine is the line AGENTS.md carries to point an agent at the rules:
// the four commands that say what gragas holds the project to. It is prose an
// agent reads, never a shell line, so it is written as it stands and no line
// maker quotes it; <id> is what the agent fills in.
const PointerLine = "This project's rules are held by gragas: `gragas query` answers a question over them, `gragas schema` says what a query can ask, `gragas status` says where the project stands, and `gragas explain <id>` explains one rule."

// hookSays is what a hook line's place adds: check ends 0 on findings (S40),
// so a hook that runs it as printed stops nothing.
const hookSays = ", where check lists the findings and ends 0: name with --fail-on the kinds to stop on"

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and, when ignore says so, the ignore line. The CI step alone names
// kinds to fail on: a pin moved with no lock, and an installed file that
// differs.
func ownLines(ask ProjectWiringAsk, ignore bool) ([]model.WiringLine, error) {
	// the words the printed lines run are gragas's own, made by the line maker
	check, err := lineOrWords(ask.Line, []string{"gragas", "check"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	ci, err := lineOrWords(ask.Line, []string{"gragas", "check",
		"--fail-on", string(model.GateUpgradeOwed), "--fail-on", string(model.GateInstalledFileDiffers)})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check in CI: %w", err)
	}
	rules, err := stagedRulesLine(ask.Line)
	if err != nil {
		return nil, fmt.Errorf("the line that lists the staged files' rules: %w", err)
	}
	hook := func(tier, text, where string) model.WiringLine {
		return model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text, Where: where}
	}
	out := []model.WiringLine{
		hook(model.TierPreCommit, check, "the pre-commit hook"+hookSays),
		hook(model.TierPrePush, check, "the pre-push hook"+hookSays),
		{Kind: model.WiringCI, Text: ci, Where: "one step of your CI, after the install"},
		{Kind: model.WiringPointer, Text: PointerLine, Where: "AGENTS.md, as the line that points the agent at the rules"},
	}
	if rules != "" {
		// above check: a hook ends with its last command's code, which has to be check's
		out = slices.Insert(out, 0, model.WiringLine{Kind: model.WiringHook, Tier: model.TierPreCommit, Text: rules, Where: rulesSays, Optional: true})
	}
	if ignore {
		out = append(out, model.WiringLine{Kind: model.WiringIgnore, Text: ask.Ignore, Where: ".gitignore"})
	}
	return out, nil
}

// WithoutAdapter is the one row of the plan that names the tools with no
// adapter on this host, "" when every tool has one.
func WithoutAdapter(w model.ProjectWiring) string {
	if len(w.Without) == 0 {
		return ""
	}
	return fmt.Sprintf("no adapter on this host for %s, so no import and no install line is printed for them", strings.Join(w.Without, ", "))
}
