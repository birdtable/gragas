package coreapi

// The lines of gragas itself: its hooks, its CI step and the pointer to it.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
)

// PointerLine is the line AGENTS.md carries to point an agent at the rules:
// the four commands that say what the project's rules are. It is prose an
// agent reads, never a shell line, so it is written as it stands and no line
// maker quotes it; <id> is what the agent fills in.
const PointerLine = "This project's rules come from gragas: `gragas query` answers a question over them, `gragas schema` says what a query can ask, `gragas status` says where the project stands, and `gragas explain <id>` explains one rule."

// toTheRepositorysHooks is said where a hook line's place is git's own folder,
// which check does not read.
const toTheRepositorysHooks = "check reads a hook in the repository alone, so one in .git/hooks does not count. " +
	"To have both there, save the pre-commit and the pre-push file in .githooks at the repository's root in place of .git/hooks, " +
	"make them executable, and run once in each clone: git config core.hooksPath .githooks. " +
	"Git runs a hook in .githooks only once that is set, and from then on runs none that lies in .git/hooks. " +
	"It then runs whatever hooks the checked-out branch holds, another person's branch too"

// What init says beside the push hook's line where a must rule of the parts
// binds a key that is judged by what the gates run, which no line it prints
// does. It names no test command: gragas knows none of the project's.
const (
	runTestsSays = "Run the tests from a push hook in the repository or from a workflow step: a rule of this project asks what the test runs are like, and check does not pass where it sees none"
	gateScripts  = "Lint and test the project's scripts from a push hook in the repository: a rule of this project asks for it"
)

// gatesSay is what is said of the keys a must rule binds, each sentence once.
func gatesSay(keys []string) []string {
	var out []string
	if slices.ContainsFunc(keys, func(k string) bool { return k == audit.KeyCached || k == audit.KeySelected || k == audit.KeyGolden }) {
		out = append(out, runTestsSays)
	}
	if slices.Contains(keys, audit.KeyOwnScripts) {
		out = append(out, gateScripts)
	}
	return out
}

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and a line for each path of ignore, each with its place in files.
func ownLines(ask ProjectWiringAsk, files wired, ignore []string) ([]model.WiringLine, error) {
	// the words the printed lines run are gragas's own, made by the line maker
	check, err := lineOrWords(ask.Line, []string{"gragas", "check"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	inCI, err := ciLines(ask, files)
	if err != nil {
		return nil, err
	}
	rules, err := stagedRulesLine(ask.Line)
	if err != nil {
		return nil, fmt.Errorf("the line that lists the staged files' rules: %w", err)
	}
	// check takes a folder, which says the line's own where it is run from above it
	var checkAbove string
	if files.below != "" {
		if checkAbove, err = lineOrWords(ask.Line, []string{"gragas", "check", files.below}); err != nil {
			return nil, fmt.Errorf("the line that runs check from the repository's root: %w", err)
		}
	}
	hook := func(tier, key, text, note string) model.WiringLine {
		place := files.hook(tier, key, ask.Tiers.table.Wired[tier])
		if inGitsHooks(place.File) {
			note = strings.TrimPrefix(note+". git's own hook is not in the repository, so check cannot see it", ". ")
		}
		return atPlace(model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text}, place, note)
	}
	checkHook := func(tier string) model.WiringLine {
		wl := hook(tier, "gragas", check, "")
		if files.runsAbove(wl.Place) {
			wl.Text = checkAbove
		}
		return wl
	}
	pointer := model.WiringLine{Kind: model.WiringPointer, Text: PointerLine}
	out := []model.WiringLine{checkHook(model.TierPreCommit), checkHook(model.TierPrePush)}
	out = append(append(out, inCI...), atPlace(pointer, files.in(model.WiringAsLine, "AGENTS.md", ""), "the line that points the agent at the rules"))
	for _, say := range gatesSay(ask.bound) {
		out[1].Where += ". " + say
	}
	// said once, for both hook lines: the setting it names moves every hook
	if inGitsHooks(out[0].Place.File) {
		out[0].Where += ". " + toTheRepositorysHooks
	}
	if rules != "" {
		// above check: a hook ends with its last command's code, which has to be check's
		optional := hook(model.TierPreCommit, "gragas-rules", rules, rulesSays)
		optional.Optional = true
		text, how, err := files.fromTheTop(ask.Line, optional.Text, optional.Place)
		if err != nil {
			return nil, fmt.Errorf("the line that lists the staged files' rules: %w", err)
		}
		optional.Text = text
		if how != "" {
			optional.Where += "; " + how
		}
		out = slices.Insert(out, 0, optional)
	}
	for _, line := range ignore {
		wl := model.WiringLine{Kind: model.WiringIgnore, Text: line}
		out = append(out, atPlace(wl, files.in(model.WiringAsLine, ".gitignore", ""), ""))
	}
	return out, nil
}
