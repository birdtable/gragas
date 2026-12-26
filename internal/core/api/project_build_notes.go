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
// where its plugin is not approved: none is guessed and the wait is said.
func noteNoBuild(tool string, to *toPlace) {
	said := func(say func(string) string) string {
		return "the lines for " + say(tool) + "'s own config come with its first build, after the approval"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
}

// noteBuilt adds to to's notes the lines m's build answers for the project.
func (o ownSettings) noteBuilt(m plugin.Tool, in projectBooked, answered []plugin.AddLine, to *toPlace) error {
	if len(answered) == 0 {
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
	lines, err := builtLines(m, answered, buildName(m.Locate, named), w)
	if err != nil {
		return err
	}
	noteLines(lines, to)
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
			return fmt.Sprintf("%s can't do %s of %s%s: %s", say(tool), say(n.What), say(n.Rule), where, plugin.Shown(saidWords(n.Why, say)))
		})
	}
}

// noteKindless says that rules of m's tool are left out of its file since they
// depend on a kind the project hasn't named, and where one is named.
func (o ownSettings) noteKindless(m plugin.Tool, in projectBooked, to *toPlace) {
	n := 0
	for _, r := range boundTo(in.book, m.Tool, m.Targets) {
		if slices.ContainsFunc(in.units, func(u unit) bool { return u.scope.Applies(r).Verdict == project.Undecided }) {
			n++
		}
	}
	if n == 0 {
		return
	}
	left := "1 rule that depends"
	if n > 1 {
		left = strconv.Itoa(n) + " rules that depend"
	}
	at := path.Join(o.folder, projectPinPath)
	said := func(say func(string) string) string {
		return "the file placed for " + say(m.Tool) + " leaves out " + left + " on a kind the project hasn't named: " +
			"name the project's kinds in the tags of " + project.SaidBy("/", at, say) + ", as kind:<name>"
	}
	to.notes, to.said = append(to.notes, said(asIs)), append(to.said, said)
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
	to.ruleless = append(to.ruleless, said(o.say))
}
