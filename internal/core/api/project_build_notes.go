package coreapi

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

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
		if linked(repo, path.Join(o.folder, l.File)) {
			return &plugin.AnswerError{Path: "/lines/" + strconv.Itoa(i) + "/file", Why: "is a link or is reached through one, so the line would be read from another folder"}
		}
	}
	lines, err := builtLines(m, answered, buildName(m.Locate, named), w)
	if err != nil {
		return err
	}
	noteLines(lines, to)
	o.ways.take(m.Tool)
	return nil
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
	for _, f := range got.Files {
		if f.Role != plugin.RoleBuilt {
			note(func(say func(string) string) string {
				return fmt.Sprintf("%s shows %s, which is not written", say(tool), say(f.Path))
			})
		}
	}
	for _, q := range got.Requires {
		note(func(say func(string) string) string {
			return fmt.Sprintf("the file of %s needs the package %s, for %s", say(tool), say(q.Name), say(strings.Join(q.Rules, ", ")))
		})
	}
	for _, n := range got.NotDone {
		note(func(say func(string) string) string {
			where := ""
			if len(n.Folders) > 0 {
				where = " in " + say(strings.Join(n.Folders, ", "))
			}
			return fmt.Sprintf("%s can't do %s of %s%s: %s", say(tool), plugin.Shown(say(n.What)), say(n.Rule), where, plugin.Shown(saidWords(n.Why, say)))
		})
	}
}

// noteLeftOut names each rule that applies in the project, binds m's tool and
// is in no entry of packages, a line for each reason. check says them too.
// A rule in any package's entries counts as held, and is not named for a
// package that lacks it. That rests on no tag implying a kind: a package whose
// manifest names no kind takes the pin's.
func (o ownSettings) noteLeftOut(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, out dropped, to *toPlace) {
	asked := map[model.RuleID]bool{}
	for _, p := range packages {
		for _, e := range p.Entries {
			for _, id := range e.Rules {
				asked[model.RuleID(id)] = true
			}
		}
	}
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
			line := "the file placed for " + say(m.Tool) + " leaves out " + strings.Join(names, ", ") + ", "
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
		to.lacking = append(to.lacking, said(o.say))
	}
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

// noteNoRule says of tool that its file holds none of the release's rules for
// it, where no package is given an entry, and that the project's parts have
// none where that is why. A rule bound to the tool decides whether the line is
// said, and only those at a target the plugin serves decide the reason.
func (o ownSettings) noteNoRule(m plugin.Tool, in projectBooked, packages []plugin.BuildPackage, to *toPlace) {
	if slices.ContainsFunc(packages, func(p plugin.BuildPackage) bool { return len(p.Entries) > 0 }) {
		return
	}
	tool := m.Tool
	if len(boundTo(in.book, tool, nil)) == 0 {
		return
	}
	served := boundTo(in.book, tool, m.Targets)
	var parts []string
	// with no rule at a served target the parts are not why
	have := len(served) == 0
	for _, u := range in.units {
		parts = append(parts, u.scope.Parts...)
		have = have || slices.ContainsFunc(served, func(r model.Rule) bool {
			part, _, _ := strings.Cut(string(r.ID), ".")
			return slices.Contains(u.scope.Parts, part)
		})
	}
	slices.Sort(parts)
	parts = slices.Compact(parts)
	said := func(say func(string) string) string {
		line := "the file placed for " + say(tool) + " holds none of the release's rules for it"
		if have {
			return line
		}
		named := make([]string, len(parts))
		for i, p := range parts {
			named[i] = say(p)
		}
		return line + ", since the project's parts (" + strings.Join(named, ", ") + ") have none"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
	to.lacking = append(to.lacking, said(o.say))
}

// noteNoRuleUnbuilt says of each of tools no rule of which applies in the
// project that its file holds none, which the release's manifest is enough to
// tell: no plugin is opened.
func (o ownSettings) noteNoRuleUnbuilt(tools []string, in projectBooked, to *toPlace) error {
	var shipped map[string]plugin.Tool
	for _, tool := range tools {
		if len(boundTo(in.book, tool, nil)) == 0 {
			continue
		}
		if shipped == nil {
			var err error
			if shipped, err = releasedTools(o.tree, in.release); err != nil {
				return err
			}
		}
		m, found := shipped[tool]
		if found && !slices.ContainsFunc(boundTo(in.book, tool, m.Targets), func(r model.Rule) bool {
			return slices.ContainsFunc(in.units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.InScope })
		}) {
			o.noteNoRule(m, in, nil, to)
		}
	}
	return nil
}
