package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// toolLines are the lines of one tool's adapter. An install step that holds an
// address that may hold a login is said in words without it, so no run ends
// for a plugin's own words.
func toolLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) ([]model.WiringLine, error) {
	setting, err := settingLines(tool, m.Setting, m.Config, ask.Line, files)
	if err != nil {
		return nil, err
	}
	// the words of a command line have no place where no line is asked for
	if why, _ := askedHere(m, ask, files); why != "" && m.Setting != nil && m.Setting.Argv != nil {
		setting = nil
	}
	install, err := installLines(tool, m, ask, files)
	if err != nil {
		return nil, err
	}
	run, err := toolRunLines(tool, m, ask, files)
	if err != nil {
		return nil, err
	}
	return slices.Concat(setting, install, run, toolCILine(tool, m, ask, files)), nil
}

// toolRunLines is the line that runs tool, none where its plugin gives none, or
// the project has no module or nothing to judge for it.
func toolRunLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) ([]model.WiringLine, error) {
	command, _, err := filledRunLine(tool, m, runWords{Package: ask.Package, Table: ask.Table})
	if why, _ := askedHere(m, ask, files); err != nil || command == "" || why != "" || files.noModule(tool, m) != "" {
		return nil, err
	}
	run := model.WiringLine{Kind: model.WiringRun, Tool: tool, Text: command}
	return []model.WiringLine{atPlace(run, model.WiringPlace{How: model.WiringAsCommand}, "to run "+tool+" yourself")}, nil
}

// installLines are the lines that install tool, none where its plugin gives no
// install step.
func installLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) ([]model.WiringLine, error) {
	w := m.Wiring
	if w == nil || len(w.Install) == 0 {
		return nil, nil
	}
	text, err := installText(tool, w.Install, ask, packageManagerBelow(files.repo, files.above))
	if err != nil {
		return nil, fmt.Errorf("the install line of %s: %w", tool, err)
	}
	outside, err := outsideLines(tool, m.Programs, w.Install, ask)
	if err != nil {
		return nil, fmt.Errorf("the install outside the project of %s: %w", tool, err)
	}
	note := installPlace(tool, m.Programs, ask.ToolsFile)
	if len(outside) > 0 {
		note += ", by the two lines below"
	}
	if raises := installRaises(w); raises != "" {
		note += ". " + raises
	}
	if waivesPeers(w.Install, ask, packageManagerBelow(files.repo, files.above)) {
		note += ". " + peersWaived
	}
	out, err := moduleFirst(tool, w.Install, ask.Line, files)
	if err != nil {
		return nil, err
	}
	line := model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text}
	// the note names the shell and that it is run once, so it is the whole place
	line.Place, line.Where = model.WiringPlace{How: model.WiringAsCommand}, note
	if pnpmInstalls(w.Install, packageManagerBelow(files.repo, files.above)) {
		line.Where += ". " + pnpmUndecided
	}
	return append(append(out, line), outside...), nil
}

// pnpmUndecided is said of an install line pnpm runs. gragas never prints the
// flag that lets a package's script run: the person decides.
const pnpmUndecided = "From pnpm 11, where a package has an install script the project hasn't decided on, pnpm adds " +
	"it and ends with ERR_PNPM_IGNORED_BUILDS: run pnpm approve-builds '!<package>' to refuse the script, or pnpm " +
	"approve-builds <package> to let it run, which is not tied to the installed version, and commit pnpm-workspace.yaml"

// pnpmInstalls says whether manager's own words for words are pnpm's.
func pnpmInstalls(words []string, manager packageManager) bool {
	own, unsaid := manager.Install(words)
	return unsaid == "" && len(own) > 0 && own[0] == "pnpm"
}

// onTrialSays is what is said of the install line of a tool whose rules are all
// on trial.
const onTrialSays = "Its rules are on trial and nothing asks for it yet"

// trialLines adds to out the install lines of each tool of ask.OnTrial whose
// plugin has a file placed: no setting, run, hook or CI line.
func trialLines(ask ProjectWiringAsk, files wired, out *model.ProjectWiring) error {
	for _, tool := range ask.OnTrial {
		m, ok := ask.Released[tool]
		if !ok || m.Build == nil && len(m.Place) == 0 {
			continue
		}
		lines, err := installLines(tool, m, ask, files)
		if err != nil {
			return err
		}
		for i := range lines {
			if lines[i].Kind == model.WiringInstall {
				lines[i].Where += ". " + onTrialSays
			}
		}
		out.Lines = append(out.Lines, lines...)
	}
	return nil
}

// peersWaived is what is said of an install line that keeps npm's waiver of its
// peer check (waivesPeers): given with one install, it sets nothing in the project.
const peersWaived = "Every later npm install in this project needs --legacy-peer-deps too, npm ci in CI as well"

// installRaises is what is said of an install line of w that raises the
// project's go line, "" for any other.
func installRaises(w *modelplugin.Wiring) string {
	if !slices.Contains(w.InstallRaises, modelplugin.InstallRaiseGo) {
		return ""
	}
	return "It also raises the go line of your project"
}

// runLine is the tool's own command as its plugin gives it, "" where it gives none. It is printed as written: it may
// hold a command substitution, which the line maker would quote away.
func runLine(tool string, w *modelplugin.Wiring) (string, error) {
	if w == nil || w.RunLine == nil {
		return "", nil
	}
	text, err := modelplugin.FillLine(*w.RunLine, map[string]string{"tool": tool})
	if err != nil {
		return "", fmt.Errorf("the run line of %s: %w", tool, err)
	}
	return modelplugin.Shown(text), nil
}

// oneTool adds to out the lines of one wired tool, and its hook line or why it has none.
func oneTool(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired, out *model.ProjectWiring) error {
	lines, err := toolLines(tool, m, ask, files)
	if err != nil {
		return err
	}
	hook, why, err := toolHook(tool, m, ask, files)
	if err != nil {
		return err
	}
	out.Lines = append(append(out.Lines, lines...), hook...)
	if why != "" {
		out.NoHook = append(out.NoHook, model.WiringNoHook{Tool: tool, Why: why})
	}
	return nil
}

// toolHook is the hook line of one wired tool, or why it has none.
func toolHook(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) ([]model.WiringLine, string, error) {
	nothing, forWorkflow := askedHere(m, ask, files)
	if nothing != "" {
		return nil, nothing, nil
	}
	if why := files.noModule(tool, m); why != "" {
		return nil, why + ": run it in the module's folder", nil
	}
	command, why, err := hookCommand(tool, m)
	if err != nil {
		return nil, "", err
	}
	var line model.WiringLine
	if takesTable(m) {
		// a line that cannot be filled says why in place of why it has no hook
		_, unfilled, err := filledRunLine(tool, m, runWords{Package: ask.Package, Table: ask.Table})
		if err != nil {
			return nil, "", err
		}
		why = firstSaid(unfilled, why)
	}
	if why == "" {
		line, why = hookLine(tool, command, ask.Hooks[tool], files)
	}
	if why != "" {
		return nil, why, nil
	}
	note := "gragas prints it and never runs it; a slow one may go into the pre-push hook"
	if strings.Contains(command, presetsAt) && (m.Build == nil || m.Build.Own == nil) {
		note += "; with it the tool does not read the project's own config"
	}
	if forWorkflow {
		note += "; it is for " + ownWorkflow + ", once that is saved"
	}
	place := files.hook(line.Tier, tool, ask.Tiers.table.Wired[line.Tier])
	text, how, err := files.fromTheTop(ask.Line, line.Text, place)
	if err != nil {
		return nil, "", fmt.Errorf("the hook line of %s: %w", tool, err)
	}
	if line.Text = text; how != "" {
		note += "; " + how
	}
	return []model.WiringLine{atPlace(line, place, note)}, "", nil
}

// settingLines is the line that points tool at its placed file, none when its
// plugin names no setting.
func settingLines(tool string, s *modelplugin.Setting, config *modelplugin.ToolConfig, line LineMaker, files wired) ([]model.WiringLine, error) {
	at := func(file string) string { return project.PlaceFile{Tool: tool, Name: file}.Path() }
	switch {
	case s == nil:
		return nil, nil
	case s.At != nil:
		wl := model.WiringLine{Kind: model.WiringSetting, Tool: tool, Text: modelplugin.Shown(at(s.At.File))}
		return []model.WiringLine{atPlace(wl, files.config(config, howAt(s.At.Form), modelplugin.Shown(s.At.At)), "")}, nil
	case s.Argv != nil:
		words, err := filled(s.Argv.Argv, map[string]string{modelplugin.HoleFile: at(s.Argv.File)})
		if err != nil {
			return nil, fmt.Errorf("the setting of %s: %w", tool, err)
		}
		text, err := lineOrWords(line, words)
		if err != nil {
			return nil, fmt.Errorf("the setting of %s: %w", tool, err)
		}
		wl := model.WiringLine{Kind: model.WiringSetting, Tool: tool, Text: text}
		return []model.WiringLine{atPlace(wl, model.WiringPlace{How: model.WiringAsWords}, "")}, nil
	}
	return nil, nil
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

// WithoutHook is the one row of the plan that names the wired tools no hook runs, each with why, "" when there are
// none.
func WithoutHook(w model.ProjectWiring) string {
	rows := make([]string, len(w.NoHook))
	for i, n := range w.NoHook {
		rows[i] = n.Tool + " (" + n.Why + ")"
	}
	if len(rows) == 0 {
		return ""
	}
	return "no hook line runs " + strings.Join(rows, ", ")
}

// ToolsFromRules is the one row of the plan that says which tools the rules
// chose, "" when the tools were named or the rules use none.
func ToolsFromRules(w model.ProjectWiring) string {
	if len(w.FromRules) == 0 {
		return ""
	}
	return fmt.Sprintf("--tools names no tool, so the rules of the parts and kinds choose them: %s", strings.Join(w.FromRules, ", "))
}

// WithoutAdapter is the one row of the plan that names the tools the release
// ships no adapter for, "" when every tool has one.
func WithoutAdapter(w model.ProjectWiring) string {
	if len(w.Without) == 0 {
		return ""
	}
	return fmt.Sprintf("the release ships no adapter for %s, so no import and no install line is printed for them", strings.Join(w.Without, ", "))
}
