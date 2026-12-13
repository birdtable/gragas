package coreapi

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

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
