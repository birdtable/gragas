package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// maxRead is the most of one file the audit reads: a larger one is left
// unread and the run says so, never a part of it.
const maxRead = 8 << 20

// DefaultBase is the revision the counts and the range are taken against when
// the run names none.
const DefaultBase = "origin/main"

// RepoAudit is what the repository checks of gragas check read: the tracked
// files and the history, and the private list, which it is handed
// already read. Each check is a function of the audit package over what is
// read here; this reads it.
type RepoAudit struct {
	// ProgramEnds are what a program's file name may end in besides its name
	// (project.Words).
	ProgramEnds []string
	// NoGit says git cannot be set up, which leaves every check of the three
	// unjudged and History unset.
	NoGit bool
	// Parts are the pinned parts whose rules Rules are, none for a whole
	// rulebook.
	Parts   []string
	History port.History
	// Root is the repository, opened for History.
	Root model.Root
	// TOML reads a linter config written in TOML; with none it is not read.
	TOML func(data []byte) (map[string]any, error)
	// Exempt answers the live exemption row of a rule over a file, nil for
	// none.
	Exempt func(rule, file string) (string, bool)
	// Src reads the work tree by slash-separated paths relative to the root.
	Src fs.ReadFileFS
	// Names is the private list as readBookNames read it, nil for none. A list
	// the owned read refused is NamesErr, and the names check says it was not
	// made and why; the run never reads the list itself.
	Names    NameList
	NamesErr error
	// Texts are files outside the repository that the names check reads too,
	// each an absolute, clean path, read through Owned.ReadOwned and kept to
	// maxRead. A text that cannot be read, or that another account owns or
	// can write, is not checked, and says why.
	Texts []string
	Owned port.Owned
	// FileNames answers each tracked path's key, name by name: it is never nil in a run that reads the
	// tracked files.
	FileNames port.FileNames
	// Sets are the file sets to hold, each with its rule; Folder is the
	// project's, from the root, and Apart the folders below it that are projects
	// of their own, by their paths from it.
	Sets   []model.FolderSet
	Folder string
	Apart  []string
	// Base is the revision whose merge base with HEAD the counts compare
	// against; "" is DefaultBase. Range says the commit messages since that
	// merge base are read for names too.
	Base  string
	Range bool
	// TasksRead says the task runner was read, Raced that a test command of
	// its full or release task runs under -race, and RaceUnread why that could
	// not be told.
	TasksRead, Raced bool
	RaceUnread       string
	// targets runs a task or make target of a tree; ScriptLinters is Words'.
	targets                                       func(fs.FS) func(tool, name string) (audit.Target, string)
	ScriptLinters, GoCheckers, ScriptInterpreters []string
	// CheckFolders and Uncalled are the checks file's, TaskFiles, Tiers and
	// Hooks the tier table's names, and Today the day its rows are held to.
	CheckFolders            []string
	Uncalled                []model.UncalledScript
	TaskFiles, Tiers, Hooks []string
	Today                   string
	// Rules say which rule each check reports under; Counting is what the
	// count check reads of each tool (the readers table's, Countings).
	Rules map[string]string
	// Must names the keys of Rules that a must rule binds, and MustRules those
	// rules by key, less each that is cleared for the whole project: what a row
	// that ends the run names.
	Must      []string
	MustRules map[string][]model.RuleID
	Counting  []Counting
	// Shipped is the pinned preset's own config files: their counted lines
	// are the preset's, so the counts take them out of both sides. Pin is the
	// pin's path: where the merge base lacks it, the project is adopting, and
	// a first adoption is not a loosening.
	Shipped []ShippedFile
	Pin     string
	// Lines, when it is there, is given the ignore comments of the work tree,
	// new since the merge base and from before it (suppressionChecks).
	Lines *ignoreLines
	// Bare builds again each file gragas built from the project's own words, by
	// its path (lessBuilt).
	Bare map[string]bareBuild
}

// ShippedFile is a config file the pinned preset ships: its name as a
// project's copy is named, and its text.
type ShippedFile struct{ Path, Text string }

// RepoFindings is what the three checks found, twice: in the shapes of the
// config checks' findings, and in the project check's (Gate and Unjudged),
// which check below a pin lists. Both are masked alike.
type RepoFindings struct {
	Findings   []ConfigFinding
	NotChecked []ConfigNotChecked
	// Gate is each finding as the project check lists it, in the order of
	// model.ProjectKinds; Unjudged is each row that says a check was not made.
	Gate     []model.GateFinding
	Unjudged []model.NotChecked
	// FileSets are the sets judged, each with how many folders it matched.
	FileSets []model.FileSetRow
	// Open are the preset's keys whose check was not made.
	Open []string
}

// repoRun is what the checks have found so far, under the rules they report
// under, and which tracked paths there are.
type repoRun struct {
	rules audit.RepoRules
	// must names the keys of rules a must rule binds (RepoAudit.Must).
	must []string
	// mustRules are the rules a row that ends the run names, by key
	// (RepoAudit.MustRules).
	mustRules map[string][]model.RuleID
	sets      int
	judged    []model.FileSetRow
	tracked   map[string]bool
	// lines says the counts are reading the ignore comments (RepoAudit.Lines).
	lines    bool
	Findings []audit.Finding
	Rows     []repoRow
	// open names the checks not made.
	open []string
}

// NameList is the private list as the run asks of it: whether it has a name,
// and whether a text holds one. The list readBookNames returns is one.
type NameList interface {
	Find(text string) string
	Mask(text string) string
	Len() int
}

// maskName is s with each name of the list in it hidden, so that no row of a
// run, whatever check it comes from, says a name: the path of a tracked file
// can hold one. With no list it is s.
func maskName(l NameList, s string) string {
	if l == nil {
		return s
	}
	return l.Mask(s)
}

// said is v, a value a config holds, as a row of this run writes it out: each
// word without its login and then without a name of the list.
func (a RepoAudit) said(v any) any {
	return wholeSaid(v, func(word string) string {
		out, _ := hideLogins(word)
		return maskName(a.Names, out)
	})
}

// matcher is the list as the names check asks of it.
type matcher struct{ n NameList }

func (m matcher) Find(text string) bool { return m.n.Find(text) != "" }

// CheckRepo runs the names, tracked-files and count checks.
func CheckRepo(ctx context.Context, a RepoAudit) RepoFindings {
	if n, ok := a.Names.(*format.Names); ok && n == nil {
		a.Names = nil // a nil list pointer is no list, not an empty one
	}
	return checkRepo(ctx, a).masked(a.Names)
}

func checkRepo(ctx context.Context, a RepoAudit) repoRun {
	out := repoRun{rules: audit.RepoRules(a.Rules), must: a.Must, mustRules: a.MustRules, tracked: map[string]bool{}}
	out.sets = len(a.Sets)
	if a.NoGit {
		out.cannotAll(model.CauseHistory, "git is not set up here, so the tracked files and the history cannot be read")
		return out
	}
	listed, err := a.History.Files(ctx, a.Root, "")
	files := slices.DeleteFunc(slices.Clone(listed), func(e model.Entry) bool { return e.Submodule })
	if err != nil {
		out.cannotAll(model.CauseHistory, "the tracked files could not be read: "+err.Error())
		return out
	}
	if len(files) == 0 {
		for _, k := range out.wholeChecks() {
			out.cannot(k, model.CauseNoFiles, "no file of its own is tracked by git yet, so there is nothing to judge: git add the project's files")
		}
		if out.sets > 0 {
			out.cannot(audit.KeyLayout, model.CauseNoFiles, "no file of its own is tracked by git yet, so no file set was judged: git add the project's files")
		}
		return out
	}
	tracked := make([]audit.Tracked, 0, len(files))
	for _, f := range files {
		if !f.Dir {
			t := audit.Tracked{Path: f.Path, Link: f.Link}
			t.Key, t.Refused = portableKey(a.FileNames, f.Path)
			tracked = append(tracked, t)
			out.tracked[f.Path] = true
		}
	}
	out.nodeMajor(a, tracked)
	out.race(a, tracked)
	out.scripts(ctx, a, tracked)
	out.gates(ctx, a, tracked)
	found, unchecked := audit.CheckTracked(out.rules, tracked)
	out.Findings = append(out.Findings, found...)
	out.unfolded(unchecked)
	out.layout(a, listed)

	a.Lines.linked(a, tracked)
	a.Lines.flagged(ctx, a, tracked)
	takes, skipped, unread, deleted, lost := a.readTracked(tracked)
	for _, p := range skipped {
		out.namesUnread(a, model.CauseFile, p+" is larger than "+fmt.Sprint(maxRead>>20)+" MiB and was not read")
	}
	more, refused := a.readTexts()
	takes = append(takes, more...)
	links, linksErr := a.readLinks(ctx, tracked)
	takes = append(takes, links...)
	if linksErr != nil {
		out.namesUnread(a, model.CauseHistory, "the tracked links could not be read and were not read for names: "+linksErr.Error())
	}
	if n := binaryCount(takes); n > 0 {
		// Not checked, and never a halt: a tracked image would make every
		// repository not ready.
		out.part(audit.KeyNames, fmt.Sprint(n)+" files hold a NUL byte and were not read for names")
	}
	out.unreadTracked(a, unread, deleted)
	base, baseErr := a.mergeBase(ctx)
	out.names(ctx, a, namesIn{tracked: tracked, takes: takes, refused: refused}, base, baseErr)
	out.counts(ctx, a, takes, lost, base, baseErr)
	return out
}

// portableKey is the key the FileNames port gives a tracked path, each of its names asked through
// Portable and joined by "/", a name the port refuses standing for itself so the names beside it are still
// compared, and why for the first such name, "" when none is. The core keeps no table of what a disk does
// with a name.
func portableKey(file port.FileNames, p string) (key, why string) {
	names := strings.Split(p, "/")
	keys := make([]string, len(names))
	for i, name := range names {
		k, err := file.Portable(name)
		if err != nil {
			if why == "" {
				why = err.Error()
			}
			k = "\x00" + name
		}
		keys[i] = k
	}
	return strings.Join(keys, "/"), why
}

// Document is the repository object of check's --json: the findings and the
// checks that could not be made, each a list and never null.
func (r RepoFindings) Document() map[string]any {
	return map[string]any{"findings": append([]ConfigFinding{}, r.Findings...), "not_checked": append([]ConfigNotChecked{}, r.NotChecked...)}
}

// UnopenedRepo says, a row for each of the three checks, that the repository
// could not be opened and so none of them ran. The reason is masked as
// CheckRepo masks its rows: the repository's path can hold a login, and a
// login may be on the list. A check a rule binds halts the run, as in
// CheckRepo.
func UnopenedRepo(l NameList, rules map[string]string, err error) RepoFindings {
	return unopenedRepo(RepoAudit{Names: l, Rules: rules}, err)
}

// unopenedRepo is UnopenedRepo for the run a describes, whose file sets are
// not checked either.
func unopenedRepo(a RepoAudit, err error) RepoFindings {
	l := a.Names
	if n, ok := l.(*format.Names); ok && n == nil {
		l = nil
	}
	r := repoRun{rules: audit.RepoRules(a.Rules), mustRules: a.MustRules, sets: len(a.Sets)}
	r.cannotAll(model.CauseHistory, "the repository could not be opened: "+err.Error())
	return r.masked(l)
}
