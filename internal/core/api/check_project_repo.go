package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// The three repository checks in the project check: what
// checkProject hands CheckRepo, and the rows about the names list.

// repoChecks runs the names, tracked-files and counts checks over the project
// l: its tracked files and its history, read through the History the ask
// opens, and the work tree through src, the Tree port's confined view of the
// project's root. The list is the one the book's load read (rep), never read
// a second time; the rules are the pinned parts' (repoRules); the merge base
// is HEAD's with the ask's base ref. The commit messages are not read, and no
// text outside the repository is, so the check is handed no Owned port. p's FileNames
// port gives each tracked path its key for the tracked-files check and is asked on the first tracked path.
//
// When no rule of the pinned parts binds any of the three, nothing is opened
// and nothing is read: the names check and the counts say so, as CheckRepo
// says it of a repository it read. A build with no git (no opener) leaves each
// of the three not checked, and so does a History that cannot be opened, with
// its reason masked: either ends the run not ready when a rule of the pinned
// parts binds the check.
//
// A key of the program that a rule of the pinned parts binds and none of the
// three judges is a row of its own after theirs (unjudgedKeys).
func repoChecks(ctx context.Context, p port.Ports, l project.Loaded, rep BookReport, src fs.FS, ask repoAsk) RepoFindings {
	rules := repoRules(rep.Book, l.Pin.Parts())
	sets, idle, refused := layoutSets(rep.Book, l.Pin.Parts(), l.Records.Layout)
	shipped, unread := shippedRows(ask.rulebook, ask.Readers.Rows)
	checks := model.HeldChecks{}
	if l.Records.Checks != nil {
		checks = *l.Records.Checks
	}
	var tiers []string
	for _, t := range ask.Tiers.table.Tiers {
		tiers = append(tiers, t.Name)
	}
	out := repoJudged(ctx, ask.OpenHistory, RepoAudit{
		Root: l.Root, Src: readFS{src}, TasksRead: ask.tasksRead, Raced: ask.race.Raced, RaceUnread: ask.race.Unread,
		CheckFolders: checks.CheckFolders, Uncalled: checks.Uncalled, Today: dateOf(ask.Today),
		TaskFiles: ask.Tiers.table.Taskfiles, Tiers: tiers, Hooks: ask.Tiers.hookAndCIFiles(), FileNames: p.FileNames, Names: rep.names, Base: ask.BaseRef,
		Rules: rules, Must: mustKeys(rep.Book, l.Pin.Parts()), MustRules: mustRules(rep.Book, l.Pin.Parts(), sets, ask.cleared), Parts: l.Pin.Parts(), Counting: Countings(ask.Readers.Rows), ProgramEnds: ask.Readers.Words.read.ProgramEnds,
		Shipped: shipped, Pin: l.PinPath, TOML: audit.TOML(ask.TOML),
		Exempt: underFormer(liveRowsNamed(src, dateOf(ask.Today)), rep.Book.Rules),
		Sets:   sets, Folder: l.Folder, Apart: ask.apart,
		Lines: ask.lines, Bare: ask.bare,
	})
	out.Unjudged = append(out.Unjudged, unjudgedKeys(rules, l.Pin.Version != "" && l.Records.Lock.ReleaseVersion() != "", mustKeys(rep.Book, l.Pin.Parts()))...)
	for _, why := range idle {
		out.Unjudged = append(out.Unjudged, model.NotChecked{Msg: audit.Unjudged(audit.KeyLayout, model.Shown(maskName(rep.listed(), why))).String()})
	}
	for _, why := range refused {
		// a set that cannot be held is no pass: the run ends not ready
		out.Unjudged = append(out.Unjudged, model.NotChecked{Tool: audit.Program + " " + audit.KeyLayout, Bindings: 1, Cause: model.CauseConfig, Msg: model.Shown(maskName(rep.listed(), why))})
	}
	if unread != nil {
		out.Unjudged = append(out.Unjudged, model.NotChecked{Msg: "the files the release ships were not counted: " + unread.Error()})
	}
	return out
}

// repoJudged is what the three checks found in the run a describes, and their
// rows: a's history is the one open opens, and only when a rule binds a check.
func repoJudged(ctx context.Context, open func() (port.History, error), a RepoAudit) RepoFindings {
	if len(a.Sets) == 0 && a.Lines == nil && !slices.ContainsFunc(repoKeys(), func(k string) bool { return a.Rules[k] != "" }) {
		r := repoRun{}
		r.row(audit.KeyNames, noNamesRule(a.Parts))
		r.row(audit.KeyCounts, noCountRule(a.Parts))
		return r.masked(nil)
	}
	if open == nil {
		return CheckRepo(ctx, RepoAudit{NoGit: true, Names: a.Names, Rules: a.Rules, MustRules: a.MustRules, Sets: a.Sets})
	}
	h, err := open()
	if err != nil {
		return unopenedRepo(a, err)
	}
	a.History = h
	return CheckRepo(ctx, a)
}

// unjudgedKeys is a row for each key of the program that a rule of the pinned
// parts binds and none of the three checks judges. The installed and placed
// keys are not of these where the project has a lock of a
// release (released), since check then judges the files they name outside the
// repository checks; with no such lock nobody judges them, so each has its row.
// The row names the key and the rule, so the run says the rule was not checked
// and never passes it in silence. It leaves the ending as it is, since the
// project cannot cure it; one a must rule binds is counted as not judged.
func unjudgedKeys(rules map[string]string, released bool, must []string) []model.NotChecked {
	var out []model.NotChecked
	for _, k := range slices.Sorted(maps.Keys(rules)) {
		// the record's check says under the baselines key what it could not judge
		if k == audit.KeyBaselines || released && (k == audit.KeyInstalled || k == audit.KeyPlaced) {
			continue
		}
		if !slices.Contains(repoKeys(), k) {
			why := rules[k] + " binds the " + k + " key, which no check below a pin judges"
			if k == audit.KeyInstalled || k == audit.KeyPlaced {
				why = rules[k] + " binds the " + k + " key, and the project has no lock of a release"
			}
			out = append(out, model.NotChecked{Msg: audit.Unjudged(k, why).String(), Counted: slices.Contains(must, k)})
		}
	}
	return out
}

// repoKeys is the keys the repository checks judge under.
func repoKeys() []string {
	return []string{audit.KeyNames, audit.KeyLink, audit.KeyFold, audit.KeyLayout, audit.KeyDebt, audit.KeyDirective, audit.KeyNodeMajor, audit.KeyRace, audit.KeyScripts}
}

// repoRules is the rule each computed key of the program is checked under: the
// rung 0 bindings of the active and trial rules of the parts that name the
// program and a key it computes, which configBindings leaves to these checks.
func repoRules(b model.Book, parts []string) map[string]string {
	var out []RepoBinding
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial {
			continue
		}
		id := string(r.ID)
		if !followedRule(r, parts) {
			continue
		}
		for _, bd := range r.Bindings {
			if bd.Rung == 0 && bd.Tool == audit.Program && audit.Computed(bd.Key) {
				out = append(out, RepoBinding{Rule: id, Tool: bd.Tool, Key: bd.Key})
			}
		}
	}
	return RepoRulesOf(out)
}

// boundKey is the rule that binds a key of the program, none where no rule of
// the parts does, and whether a must rule does.
type boundKey struct {
	rule        string
	must, trial bool
}

// keyOf is how the rules of the parts bind key.
func keyOf(b model.Book, parts []string, key string) boundKey {
	out := boundKey{rule: repoRules(b, parts)[key], must: slices.Contains(mustKeys(b, parts), key)}
	out.trial = slices.ContainsFunc(b.Rules, func(r model.Rule) bool { return string(r.ID) == out.rule && r.Status == model.Trial })
	return out
}

// mustKeys is the keys of the program a must rule of the parts binds at rung 0.
func mustKeys(b model.Book, parts []string) []string {
	var out []string
	for _, r := range mustOfParts(b, parts) {
		out = append(out, programKeys(r)...)
	}
	return out
}

// mustRules are the must rules of the parts by the key of the program each is
// checked under, less those cleared answers. A rule is under the layout key
// where it has a set of sets, which the project's own file may give it.
func mustRules(b model.Book, parts []string, sets []model.FolderSet, cleared func(rule string) (string, bool)) map[string][]model.RuleID {
	out := map[string][]model.RuleID{}
	for _, r := range mustOfParts(b, parts) {
		if _, ok := cleared(string(r.ID)); ok {
			continue
		}
		keys := slices.DeleteFunc(programKeys(r), func(k string) bool { return k == audit.KeyLayout })
		if slices.ContainsFunc(sets, func(s model.FolderSet) bool { return s.Rule == string(r.ID) }) {
			keys = append(keys, audit.KeyLayout)
		}
		for _, k := range keys {
			out[k] = addNew(out[k], []model.RuleID{r.ID})
		}
	}
	return out
}

// followedRule is whether a project that follows parts is held to r: its part
// is followed, or it is the project's own, as Scope.Applies has it.
func followedRule(r model.Rule, parts []string) bool {
	part := r.ID.Part()
	return r.Own || slices.Contains(parts, part)
}

// followedID is followedRule for the id of a rule that the book may not hold:
// an own rule's id is one that starts with the pin's name.
func followedID(pin model.Pin, id string) bool {
	part, _, _ := strings.Cut(id, ".")
	return followedRule(model.Rule{ID: model.RuleID(id), Own: part == pin.Name}, pin.Parts())
}

// mustOfParts are the must rules in force of the parts.
func mustOfParts(b model.Book, parts []string) []model.Rule {
	var out []model.Rule
	for _, r := range b.Rules {
		if r.Status == model.Active && isMust(r) && followedRule(r, parts) {
			out = append(out, r)
		}
	}
	return out
}

// programKeys are the keys of the program r binds at rung 0.
func programKeys(r model.Rule) []string {
	var out []string
	for _, bd := range r.Bindings {
		if bd.Rung == 0 && bd.Tool == audit.Program {
			out = append(out, bd.Key)
		}
	}
	return out
}

// readFS reads a whole file of an fs.FS by name, as the repository checks ask.
type readFS struct{ fs.FS }

func (r readFS) ReadFile(name string) ([]byte, error) {
	b, err := fs.ReadFile(r.FS, name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return b, nil
}

// namesRows say when the book's names check did not run: no list named, or the
// load's notice that says why it did not.
func namesRows(namesFile string, notices []model.Notice) []model.NotChecked {
	if namesFile == "" {
		return []model.NotChecked{{Msg: "names: no list named, so the names check did not run"}}
	}
	var out []model.NotChecked
	for _, n := range notices {
		if strings.HasPrefix(n.Msg, "the names check did not run") {
			out = append(out, model.NotChecked{Msg: "names: " + n.Msg})
		}
	}
	return out
}

// shippedRows is the config files the pinned preset ships for each counted
// tool, each read at presets/<tool>/<name> below the rulebook. A file the
// rulebook does not ship is none; one that is not the file the release's list
// holds is an error, and none is answered.
func shippedRows(rulebook releaseAt, rows []Reader) ([]ShippedFile, error) {
	var out []ShippedFile
	for _, r := range rows {
		if len(Countings([]Reader{r})) == 0 {
			continue
		}
		for _, name := range slices.Concat(r.Files, r.Ignores) {
			b, err := rulebook.read(path.Join(presetsDir, r.Tool, name))
			if errors.Is(err, errNotListed) {
				continue
			}
			if err != nil {
				return nil, err
			}
			out = append(out, ShippedFile{Path: name, Text: string(b)})
		}
	}
	return out, nil
}

// repoAsk is the project check's ask and the release the repository checks
// read its shipped files from.
type repoAsk struct {
	ProjectAsk
	rulebook releaseAt
	// tasksRead and race are what the tier contract's read said of -race.
	tasksRead bool
	race      audit.RaceRead
	// apart are the projects of their own below this one.
	apart []string
	// lines is given the tools' ignore comments, for suppressionChecks
	lines *ignoreLines
	bare  map[string]bareBuild
	// cleared answers a rule that an exemption or a skip leaves out of the
	// whole project
	cleared func(rule string) (string, bool)
}

// listed is the names list the book's load read, nil for none.
func (r BookReport) listed() NameList {
	if r.names == nil {
		return nil
	}
	return r.names
}
