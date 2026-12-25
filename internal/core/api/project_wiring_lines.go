package coreapi

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
)

// toolLines are the lines of one tool's adapter. An install step that holds an
// address that may hold a login is said in words without it, so no run ends
// for a plugin's own words.
func toolLines(tool string, m modelplugin.Tool, ask ProjectWiringAsk, files wired) ([]model.WiringLine, error) {
	w := m.Wiring
	if w == nil {
		w = &modelplugin.Wiring{}
	}
	out, err := importLines(tool, m, ask, files)
	if err != nil {
		return nil, err
	}
	setting, err := settingLines(tool, m.Setting, m.Config, ask.Line, files, ask.Packaged)
	if err != nil {
		return nil, err
	}
	out = append(out, setting...)
	if len(w.Install) > 0 {
		text, err := installText(tool, w.Install, ask, packageManagerBelow(files.repo, files.above))
		if err != nil {
			return nil, fmt.Errorf("the install line of %s: %w", tool, err)
		}
		note := installPlace(tool, m.Programs)
		if raises := installRaises(w); raises != "" {
			note += ". " + raises
		}
		if waivesPeers(w.Install, ask, packageManagerBelow(files.repo, files.above)) {
			note += ". " + peersWaived
		}
		before, err := moduleFirst(tool, w.Install, ask.Line, files)
		if err != nil {
			return nil, err
		}
		out = append(out, before...)
		line := model.WiringLine{Kind: model.WiringInstall, Tool: tool, Text: text}
		// the note names the shell and that it is run once, so it is the whole place
		line.Place, line.Where = model.WiringPlace{How: model.WiringAsCommand}, note
		out = append(out, line)
	}
	command, _, err := filledRunLine(tool, m, runWords{Package: ask.Package, Table: ask.Table})
	if err != nil {
		return nil, err
	}
	if command != "" {
		run := model.WiringLine{Kind: model.WiringRun, Tool: tool, Text: command}
		out = append(out, atPlace(run, model.WiringPlace{How: model.WiringAsCommand}, "to run "+tool+" yourself"))
	}
	return out, nil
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
	text, err := modelplugin.Fill(*w.RunLine, map[string]string{"tool": tool})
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
	out.Lines = append(out.Lines, lines...)
	command, why, err := hookCommand(tool, m)
	if err != nil {
		return err
	}
	var line model.WiringLine
	if takesTable(m) {
		// a line that cannot be filled says why in place of why it has no hook
		_, unfilled, err := filledRunLine(tool, m, runWords{Package: ask.Package, Table: ask.Table})
		if err != nil {
			return err
		}
		why = firstSaid(unfilled, why)
	}
	if why == "" {
		line, why = hookLine(tool, command, ask.Hooks[tool], files)
	}
	if why != "" {
		out.NoHook = append(out.NoHook, model.WiringNoHook{Tool: tool, Why: why})
		return nil
	}
	note := "gragas prints it and never runs it; a slow one may go into the pre-push hook"
	if strings.Contains(command, presetsAt) && m.Merge == nil {
		note += "; with it the tool does not read the project's own config"
	}
	place := files.hook(line.Tier, tool, ask.Tiers.table.Wired[line.Tier])
	out.Lines = append(out.Lines, atPlace(line, place, note))
	return nil
}

// settingLines is the line that points tool at its file, placed or in the
// release's package, none when its plugin names no setting.
func settingLines(tool string, s *modelplugin.Setting, config *modelplugin.ToolConfig, line LineMaker, files wired, packaged map[string]string) ([]model.WiringLine, error) {
	at := func(file string) string { return wiredFile(packaged, tool, file) }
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
