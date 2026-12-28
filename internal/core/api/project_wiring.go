package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/proof"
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
	// FromRules are Tools where Releasing took them from the rules, since
	// none was named.
	FromRules []string
	// OnTrial are the tools that Releasing found only rules on trial for, where
	// no tool was named: init places their files, so each gets its install line
	// and no other.
	OnTrial []string
	// Ignore is the state file's path, which the config's one path function
	// names, relative to the project root.
	Ignore string
	// Line makes every command line.
	Line LineMaker
	// Tiers names the hook files read for the lines of an older init.
	Tiers TierTable
	// Words hold the first line of a new hook script (Readers.Words); without
	// them none is printed, and its file says why.
	Words CIWords
	// Source and Version are the pin's, which an install line names.
	Source, Version string
	// Package is the name the release is published under, as a plugin's npm
	// locate reads it, nil or an error when no release was read.
	Package func(modelplugin.LocateNpm) (string, error)
	// Table is the digest of the release's checkers.jsonl as the lock writes it,
	// which fills {table} in a run line, "" when the release lists none.
	Table string
	// Hooks is the hook each tool's own command goes to, as hookTiers reads it from the release's book.
	Hooks map[string]string
	// Released are the manifests of the tool plugins the release ships, by
	// tool: every line of a tool comes from its own, and no plugin of this
	// host is listed or opened. Releasing fills it.
	Released map[string]modelplugin.Tool
	// From says which release Released was read from, "" when none was.
	From string
	// Unread is why a manifest of the release was refused; no line is made then.
	Unread error
	// Behind, when set, is told each tool of Tools that runs only behind the
	// network block, in the order of their names.
	Behind func(tool string)
	// peersWaived is set where an install line of the project keeps npm's waiver
	// (anyWaivesPeers): ProjectWiringOf and installMoves set it.
	peersWaived bool
	// used are the tools the parts use, which Releasing fills: Tools may hold
	// fewer, after a move of the parts or where a flag names them.
	used []string
	// Unused, when set, is told by Releasing each tool of Tools that no part
	// of the form uses, for which no line is made.
	Unused func(tool string)
}

// ProjectWiringOf is every line the project form of init prints: for each
// tool the import, setting, install and run lines of the adapter the release
// ships, then the hook lines per tier, the CI line, the pointer line for
// AGENTS.md and, where gragas does not write it, the ignore line of the state
// file. It writes nothing of the project, and reads its hook files only to
// name in Remove the lines of an older init. No plugin of this host is read,
// so none has to be approved. A tool the release ships no adapter for gets no
// import and no install line and is named in Without. A command line that the
// line maker cannot make is an error that names the line, and none is printed.
func ProjectWiringOf(_ context.Context, p port.Ports, ask ProjectWiringAsk) (model.ProjectWiring, error) {
	out := model.ProjectWiring{Schema: model.ProjectWiringSchema, Lines: []model.WiringLine{}, From: ask.From}
	if ask.Unread != nil {
		return model.ProjectWiring{}, ask.Unread
	}
	tools := slices.Clone(ask.Tools)
	slices.Sort(tools)
	// no manifest was read, so nothing is said of what the release ships
	if ask.Released == nil {
		tools = nil
	}
	if len(ask.FromRules) > 0 {
		out.FromRules = ShownPieces(slices.Clone(ask.FromRules), ask.FromRules)
	}
	files := wiredAt(p.Tree, ask.Root)
	ask.peersWaived = anyWaivesPeers(slices.Concat(tools, ask.used, ask.OnTrial), ask, packageManagerBelow(files.repo, files.above))
	for _, tool := range slices.Compact(tools) {
		m, ok := ask.Released[tool]
		if !ok {
			out.Without = append(out.Without, tool)
			continue
		}
		if err := oneTool(tool, m, ask, files, &out); err != nil {
			return model.ProjectWiring{}, err
		}
		if ask.Behind != nil && onlyBehind(m) {
			ask.Behind(tool)
		}
	}
	if err := trialLines(ask, files, &out); err != nil {
		return model.ProjectWiring{}, err
	}
	if len(out.Without) > 0 {
		out.Without = ShownPieces(out.Without, tools)
	}
	// gragas writes the .gitignore of the state file, the record of held rules and
	// the recorded runs where it is missing, so a line is the person's only where
	// a file there does not say it
	missing, state, holds, runs := stateIgnore(p.Tree, ask.Root, "")
	var ignore []string
	if !missing && !state {
		ignore = append(ignore, ask.Ignore)
	}
	// a file written before check kept the record does not name it
	if !missing && !holds {
		ignore = append(ignore, path.Join(path.Dir(ask.Ignore), holdsIgnoreName))
	}
	if !missing && !runs {
		ignore = append(ignore, proof.RunsDir+"/")
	}
	own, err := ownLines(ask, files, ignore)
	if err != nil {
		return model.ProjectWiring{}, err
	}
	out.Lines = stopAtTheFirst(append(out.Lines, own...), ask.Words.read)
	out.Files = withoutFirstLine(newFiles(out.Lines), ask.Words.read)
	out.Remove = removedLines(p, ask.Root, ask.Tiers)
	return out, nil
}

// OfNoTool is ask with no tool to print a line of, neither one of a rule in
// force nor one on trial: what init asks with over a release it refuses.
func (ask ProjectWiringAsk) OfNoTool() ProjectWiringAsk {
	ask.Tools, ask.FromRules, ask.OnTrial, ask.Unread, ask.From = nil, nil, nil, nil, ""
	return ask
}

// Releasing is ask filled with what the form's release fills the plugins'
// placeholders with. A release that cannot be read fills no package name: the
// plan of the form ends on why.
func (f ProjectInit) Releasing(ctx context.Context, p port.Ports, root model.Root, ask ProjectWiringAsk) ProjectWiringAsk {
	over, err := f.overPin(ctx, p, root)
	if err != nil {
		// the plan ends on why, and nothing a refused flag names is fetched
		return ask
	}
	f = over.overPackages(ctx, p, root)
	ask.Source, ask.Version = f.Source, f.Version
	if got, err := readRelease(ctx, p, f); err == nil {
		ask.Released, ask.Unread = releasedTools(p.Tree, got.held)
		ask.From = "from the manifests of " + f.Rulebook + " " + f.Version + "; no plugin was run"
		ask.Hooks = hookTiers(got.book, f.scopes(got.book, f.tags()))
		from := atRelease(p.Tree, "", &got).words()
		ask.Package, ask.Table = from.Package, from.Table
		// every tool of the parts, printed or not: one that is set up may hold npm's waiver
		ask.used = usedTools(got.book, f.scopes(got.book, f.tags()))
		noneNamed := len(ask.Tools) == 0
		if noneNamed {
			ask.Tools = usedTools(got.book, f.scopes(got.book, f.tags()))
			if f.moved != nil {
				// the lines of the tools the parts moved to need and the old ones did not
				had := usedTools(got.book, f.scopes(got.book, f.moved.Tags))
				ask.Tools = slices.DeleteFunc(slices.Clone(ask.Tools), func(tool string) bool { return slices.Contains(had, tool) })
			}
		}
		// a release whose places cannot be read is what the plan ends on
		if _, err := placesOf(p.Tree, got, f.Parts, placedProject{root: root}); err != nil {
			ask.Unread = err
		}
		ask.Tools = slices.DeleteFunc(slices.Clone(ask.Tools), func(tool string) bool {
			unused := toolUnused(got.book.ToolParts, tool, f.Parts)
			if unused && ask.Unused != nil {
				ask.Unused(tool)
			}
			return unused
		})
		if noneNamed {
			ask.FromRules = slices.Clone(ask.Tools)
			ask.OnTrial = trialTools(got.book, f.scopes(got.book, f.tags()))
			if f.moved != nil {
				had := slices.Concat(usedTools(got.book, f.scopes(got.book, f.moved.Tags)), trialTools(got.book, f.scopes(got.book, f.moved.Tags)))
				ask.OnTrial = slices.DeleteFunc(ask.OnTrial, func(tool string) bool { return slices.Contains(had, tool) })
			}
		}
	}
	return ask
}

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
		atPlace(model.WiringLine{Kind: model.WiringCI, Text: check}, files.ci(), needs+"; after the install"),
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
