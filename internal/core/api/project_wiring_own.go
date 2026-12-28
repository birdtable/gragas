package coreapi

// The lines of gragas itself: its hooks, its CI step and the pointer to it.

import (
	"fmt"
	"path"
	"slices"
	"strings"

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

// ownLines are gragas's own lines: the hook per tier, the CI step, the
// pointer and a line for each path of ignore, each with its place in files.
func ownLines(ask ProjectWiringAsk, files wired, ignore []string) ([]model.WiringLine, error) {
	// the words the printed lines run are gragas's own, made by the line maker
	check, err := lineOrWords(ask.Line, []string{"gragas", "check"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check: %w", err)
	}
	inCI, err := lineOrWords(ask.Line, []string{"gragas", "check", "--ci"})
	if err != nil {
		return nil, fmt.Errorf("the line that runs check in CI: %w", err)
	}
	rules, err := stagedRulesLine(ask.Line)
	if err != nil {
		return nil, fmt.Errorf("the line that lists the staged files' rules: %w", err)
	}
	hook := func(tier, key, text, note string) model.WiringLine {
		wl := model.WiringLine{Kind: model.WiringHook, Tier: tier, Text: text}
		place := files.hook(tier, key, ask.Tiers.table.Wired[tier])
		if path.Dir(place.File) == gitHooks {
			note = strings.TrimPrefix(note+". git's own hook is not in the repository, so check cannot see it", ". ")
		}
		return atPlace(wl, place, note)
	}
	pointer := model.WiringLine{Kind: model.WiringPointer, Text: PointerLine}
	node, said := nodeLines(ask, files)
	// what the step needs comes first: a finding ends in this note and the line
	needs := baseRefSays
	if gitlabAlone(files) {
		needs = baseRefGitLab
	}
	if said != "" {
		needs += "; " + said
	}
	out := []model.WiringLine{
		hook(model.TierPreCommit, "gragas", check, ""),
		hook(model.TierPrePush, "gragas", check, ""),
		atPlace(model.WiringLine{Kind: model.WiringCI, Text: inCI}, files.ci(), needs+"; after the install"),
		atPlace(pointer, files.in(model.WiringAsLine, "AGENTS.md", ""), "the line that points the agent at the rules"),
	}
	// the CI's node step stands before the line that runs check
	out = slices.Insert(out, 2, node...)
	// said once, for both hook lines: the setting it names moves every hook
	if path.Dir(out[0].Place.File) == gitHooks {
		out[0].Where += ". " + toTheRepositorysHooks
	}
	if rules != "" {
		// above check: a hook ends with its last command's code, which has to be check's
		optional := hook(model.TierPreCommit, "gragas-rules", rules, rulesSays)
		optional.Optional = true
		out = slices.Insert(out, 0, optional)
	}
	for _, line := range ignore {
		wl := model.WiringLine{Kind: model.WiringIgnore, Text: line}
		out = append(out, atPlace(wl, files.in(model.WiringAsLine, ".gitignore", ""), ""))
	}
	return out, nil
}
