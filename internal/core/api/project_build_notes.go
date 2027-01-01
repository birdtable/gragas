package coreapi

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// noteNoBuild adds to to's notes that the lines of tool wait for its build,
// where its plugin is not approved: none is guessed, the wait is said, and so
// is the line to type, again, that shows them then.
func noteNoBuild(tool, again string, to *toPlace) {
	said := func(say func(string) string) string {
		line := "the lines for " + say(tool) + "'s own config come with its first build, after the approval"
		if again == "" {
			return line
		}
		return line + ": then `" + again + "` shows them"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
}

// noteBuilt adds to to's notes the lines m's build answers for the project.
func (o ownSettings) noteBuilt(m plugin.Tool, in projectBooked, answered []plugin.AddLine, to *toPlace) error {
	if o.noLines || len(answered) == 0 {
		return nil
	}
	repo, err := o.tree.FS(o.root)
	if err != nil {
		return err
	}
	w := wired{repo: projectFolder(repo, o.folder), above: repositoryAbove(o.tree, o.root)}
	var named func(plugin.LocateNpm) (string, error)
	if m.Locate != nil && m.Locate.Npm != nil {
		named = releaseAt{tree: o.tree, root: o.root, held: &in.release}.packageName
	}
	// a line's path is read from its file's folder, which a link would move
	for i, l := range answered {
		if linked(repo, lineFile(o.folder, l.File)) {
			return &plugin.AnswerError{Path: "/lines/" + strconv.Itoa(i) + "/file", Why: "is a link or is reached through one, so the line would be read from another folder"}
		}
	}
	lines, err := builtLines(m, answered, buildName(m.Locate, named), w)
	if err != nil {
		return err
	}
	// init's document holds the lines and says them with the other things to
	// add; a command with no such document says them with its plan
	if o.ways == nil {
		noteLines(lines, to)
		to.asked = append(to.asked, lines...)
		if m.Wiring != nil && m.Wiring.RunLineConfig != nil {
			if to.gives == nil {
				to.gives = map[string]plugin.Tool{}
			}
			to.gives[m.Tool] = m
		}
	}
	noteOtherConfig(repo, o.folder, m, o.known, answered, to)
	o.ways.take(m.Tool, lines...)
	return nil
}

// noteOtherConfig adds to to's notes each config of the project's own that is
// there beside a file a line asks to be made, so that neither the line nor the
// project's settings are lost in the one the tool passes over.
func noteOtherConfig(repo fs.FS, folder string, m plugin.Tool, known []audit.Source, answered []plugin.AddLine, to *toPlace) {
	var names []string
	if m.Config != nil {
		names = m.Config.Files
	} else if i := slices.IndexFunc(known, func(s audit.Source) bool { return s.Tool == m.Tool }); i >= 0 {
		names = known[i].Files
	}
	seen := map[string]bool{}
	for _, l := range answered {
		if !missing(repo, lineFile(folder, l.File)) {
			continue
		}
		for _, name := range names {
			there := path.Join(path.Dir(l.File), name)
			// a program asks for two lines of one file, which are said once
			if there == l.File || seen[there] || missing(repo, lineFile(folder, there)) {
				continue
			}
			seen[there] = true
			said := func(say func(string) string) string { return otherConfig(say(there), say(m.Tool)) }
			to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
		}
	}
}

// readsNoOwn says of a tool's plugin that no file of the project's own
// reaches it.
const readsNoOwn = "reads no file of the project's own here"

// noteUnread adds to to's notes each file the project keeps in the folder of
// tool that nothing reads: nothing of a project's is lost without a line. ownName
// is the one file of the project's own the tool's plugin reads, nil for none.
func (o ownSettings) noteUnread(tool string, ownName *string, held []model.LockFile, to *toPlace) error {
	repo, err := o.tree.FS(o.root)
	if err != nil {
		return err
	}
	kept, err := keptBelow(repo, o.folder)
	if err != nil {
		return err
	}
	own, why := "", readsNoOwn
	if ownName != nil {
		own = *ownName
		why = "reads " + own + " of the project's own, and no other file"
	}
	for _, at := range kept {
		switch {
		case !strings.HasPrefix(at, path.Join(".gragas", presetsDir, tool)+"/"), own != "" && at == path.Join(".gragas", presetsDir, tool, own),
			slices.ContainsFunc(held, func(h model.LockFile) bool { return model.SameName(h.Path, at) }),
			slices.ContainsFunc(to.files, func(f project.PlaceFile) bool { return model.SameName(f.Path(), at) }):
			continue
		}
		said := func(say func(string) string) string {
			return saidFolder(path.Join(o.folder, at), say) + " is not read: the plugin of " + say(tool) + " " + why
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	return nil
}

// noteUnacted adds to to's notes what got, the build answer of tool, holds that
// no command acts on yet: nothing of an answer is dropped in silence.
func noteUnacted(tool string, got plugin.BuildResponse, to *toPlace) {
	note := func(said func(say func(string) string) string) {
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
	if len(got.NotDone) > 0 {
		if to.undone == nil {
			to.undone = map[string][]plugin.NotDone{}
		}
		to.undone[tool] = append(to.undone[tool], to.judgedUndone(tool, got.NotDone)...)
	}
	for _, n := range got.NotDone {
		note(func(say func(string) string) string {
			where := inFolders(n.Folders, say)
			return fmt.Sprintf("%s can't do %s of %s%s: %s", say(tool), plugin.Shown(say(n.What)), say(n.Rule), where, plugin.Shown(saidWords(n.Why, say)))
		})
	}
}

// noteUnsaidLevels names each level of the pin that tool's build can't be told,
// of a rule in packages: the rule stays there as loud as the release has it.
func (o ownSettings) noteUnsaidLevels(tool string, packages []plugin.BuildPackage, unsaid []project.Levelled, to *toPlace) {
	asked := rulesAsked(packages)
	for _, u := range unsaid {
		if !asked[u.Rule] {
			continue
		}
		said := func(say func(string) string) string {
			return fmt.Sprintf("%s of %s is not at the pin's %s%s: %s can't be told it there, so it stays as the release has it",
				say(string(u.Rule)), say(tool), u.Is, inFolders(u.In, say), say(tool))
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	}
}

// pinCanName is whether the project's pin can name what the rules wait for.
func (l leftFor) pinCanName() bool { return l.why == leftForPlace || l.why == leftForKind }

// noteLeftOut names each rule that applies in the project, binds m's tool and
// is in no entry of packages, a line for each reason. check says them too.
// A rule in any package's entries counts as held, and is not named for a
// package that lacks it. That rests on no tag implying a kind: a package whose
// manifest names no kind takes the pin's.
func (o ownSettings) noteLeftOut(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, out dropped, to *toPlace) {
	asked := rulesAsked(packages)
	pin := path.Join(o.folder, projectPinPath)
	var reasons []leftFor
	rules := map[leftFor][]model.RuleID{}
	for _, r := range boundTo(in.book, m.Tool, nil) {
		if asked[r.ID] {
			continue
		}
		why, left := whyLeft(r, m, in.units, out)
		if !left {
			continue
		}
		if len(rules[why]) == 0 {
			reasons = append(reasons, why)
		}
		rules[why] = append(rules[why], r.ID)
	}
	for _, why := range reasons {
		said := func(say func(string) string) string {
			names := make([]string, len(rules[why]))
			for i, id := range rules[why] {
				names[i] = say(string(id))
			}
			line := "the file placed for " + say(m.Tool) + " leaves out "
			if to.off[m.Tool] {
				line = say(m.Tool) + " is not given "
			}
			line += strings.Join(names, ", ") + ", "
			switch why.why {
			case leftUnserved:
				return line + "for a target the tool's plugin doesn't cover"
			case leftReplaced:
				return line + "since another binding of the entry stands in its place"
			case leftInConflict:
				return line + "for an open entry conflict"
			case leftForPlace:
				return line + "for a place the project hasn't named (" + say(why.places) + "): name it in the places of " +
					project.SaidBy("/", pin, say)
			case leftForKind:
			}
			return line + "for a kind the project hasn't named: name the project's kinds in the tags of " +
				project.SaidBy("/", pin, say) + ", as kind:<name>"
		}
		to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
		to.lacking = append(to.lacking, lackingLine{tool: m.Tool, rules: rules[why], msg: said(o.say), ends: why.pinCanName()})
	}
}

// rulesAsked are the rules that an entry of packages is for.
func rulesAsked(packages []plugin.BuildPackage) map[model.RuleID]bool {
	asked := map[model.RuleID]bool{}
	for _, p := range packages {
		for _, e := range p.Entries {
			for _, id := range e.Rules {
				asked[model.RuleID(id)] = true
			}
		}
	}
	return asked
}

// leftFor is a reason a rule is in no entry, with the places it waits for.
type leftFor struct {
	why    leftWhy
	places string
}

type leftWhy int

const (
	leftUnserved leftWhy = iota + 1
	leftReplaced
	leftInConflict
	leftForPlace
	leftForKind
)

// whyLeft is why r, which is in no entry, is left out. left is false for a rule
// that applies in no unit, and for one no reason is known for.
func whyLeft(r model.Rule, m plugin.Tool, units []unit, out dropped) (why leftFor, left bool) {
	applies, undecided := false, false
	for _, u := range units {
		v := u.scope.Applies(r).Verdict
		applies, undecided = applies || v == project.InScope, undecided || v == project.Undecided
	}
	if !applies && !undecided {
		return leftFor{}, false
	}
	var served []model.Binding
	for _, b := range r.Bindings {
		if b.Tool == m.Tool && b.Rung < model.MaxRung && b.Key != "" && servedAt(m.Targets, b) {
			served = append(served, b)
		}
	}
	if len(served) == 0 {
		return leftFor{why: leftUnserved}, true
	}
	held := slices.DeleteFunc(slices.Clone(served), func(b model.Binding) bool { return out.chain.Withholds(b.Ref(r.ID)) })
	if len(held) == 0 {
		if slices.ContainsFunc(served, func(b model.Binding) bool { return out.chain.Blocks(b.Ref(r.ID)) }) {
			return leftFor{why: leftInConflict}, true
		}
		return leftFor{why: leftReplaced}, true
	}
	for _, w := range out.waits {
		if w.Rule == r.ID && slices.ContainsFunc(held, func(b model.Binding) bool { return b.Key == w.Key }) {
			return leftFor{why: leftForPlace, places: strings.Join(w.Places, ", ")}, true
		}
	}
	return leftFor{why: leftForKind}, !applies
}

// boundTo are the active and trial rules of book that bind tool below the last
// rung at one of targets, or at any target where targets is nil.
func boundTo(book model.Book, tool string, targets []plugin.Target) []model.Rule {
	var out []model.Rule
	for _, r := range book.Rules {
		if (r.Status == model.Active || r.Status == model.Trial) && slices.ContainsFunc(r.Bindings, func(b model.Binding) bool {
			return b.Tool == tool && b.Rung < model.MaxRung && b.Key != "" &&
				(targets == nil || slices.Contains(targets, plugin.Target(b.Target)))
		}) {
			out = append(out, r)
		}
	}
	return out
}
