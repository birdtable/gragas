package coreapi

// What the project's own linter files say against a waiver: a line of one that
// is weaker than the waived rule wins over the built file, so it wins over the
// waiver too, and waive's plan names it to be taken out. Nothing is written to
// those files.

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

const ownWinsTitle = "your own lines that still win over this waiver, each to take out of your file"

// ownStillWins is that section of the plan of g, none where no line of the
// project's own is weaker than the rule under the waived path, and for a project
// with no placed file, whose own files are all its tools read. A tool of the
// rule whose lines could not be compared is said to be so: the plan never reads
// as if the waiver were enough where that is not known. It ends no plan, since a
// waiver is recorded whatever the files say. byFolder is, of a waived folder,
// what is said of a tool whose next build does not leave the rule out there.
// stale is whether that build changes a file the project has placed.
func ownStillWins(ctx context.Context, p port.Ports, la LedgerAsk, g project.Waived, mask func(string) string) (byFolder map[string]project.Said, _ []model.Section, stale bool) {
	l, err := loadAtLock(ctx, p, la.Start, la.PinFile, la.Project)
	if err != nil || l.Records.Lock.ReleaseVersion() == "" || len(l.Records.Lock.Tools) == 0 {
		return nil, nil, false
	}
	rule := g.Skip.Rule
	// the files are built as the next build will, with this waiver in the pin
	with := newKeeping(p, l.PinPath, mask)
	with.added = []model.Skip{g.Skip}
	r, err := readProjectPlaces(ctx, p, PlacesAsk{Start: la.Start, PinFile: la.PinFile, Project: la.Project, keep: with}, mask)
	if err != nil {
		why := Reason(err)
		return unbuiltByFolder(g, waivedTools(g), why), weakerLines{own: ownSettings{say: mask}}.saidSection(ownWinsTitle, []project.Said{unreadOwn(rule, "your files were", why)}), false
	}
	w := r.weaker
	w.own.keep, w.seen = newKeeping(p, r.l.PinPath, mask), &weakerSeen{}
	tools := slices.DeleteFunc(waivedTools(g), func(tool string) bool { return !slices.Contains(r.files.tools(), tool) })
	if w.own.release != nil && len(w.own.release.open) > 0 {
		const why = "a plugin is not approved yet"
		return unbuiltByFolder(g, tools, why), w.saidSection(ownWinsTitle, []project.Said{unreadOwn(rule, "your files were", why)}), false
	}
	return notLeftOut(g, tools, r.l.Folder, r.files.undone), w.saidSection(ownWinsTitle, w.winsOver(ctx, g)), changesPlaced(ctx, p, la, r, mask)
}

// changesPlaced is whether a file the project has placed is built another way
// with the waiver, as with holds it, than without it. A file that was already
// old before the waiver is not the waiver's.
func changesPlaced(ctx context.Context, p port.Ports, la LedgerAsk, with projectPlaces, mask func(string) string) bool {
	ask := PlacesAsk{Start: la.Start, PinFile: la.PinFile, Project: la.Project, keep: newKeeping(p, with.l.PinPath, mask)}
	without, err := readProjectPlaces(ctx, p, ask, mask)
	if err != nil {
		return false
	}
	built := func(f toPlace) map[string]string {
		out := map[string]string{}
		for _, file := range slices.Concat(f.files, f.shown) {
			out[file.Path()] = string(file.Data)
		}
		return out
	}
	now, was := built(with.files), built(without.files)
	return slices.ContainsFunc(with.l.Records.Lock.Tools, func(t model.LockFile) bool {
		a, kept := now[t.Path]
		b, had := was[t.Path]
		return kept != had || a != b
	})
}

// waivedTools are the tools the rule of g binds, each once.
func waivedTools(g project.Waived) []string {
	var out []string
	for _, b := range g.Bindings {
		if !slices.Contains(out, b.Tool) {
			out = append(out, b.Tool)
		}
	}
	return out
}

// waivedFolderOf is the folder g waives its rule in, "" for the whole project.
func waivedFolderOf(g project.Waived) string {
	if len(g.Skip.In) == 0 || g.Skip.In[0] == "." {
		return ""
	}
	return g.Skip.In[0]
}

// notLeftOut is, by tool, the row of a waived folder that the tool's build
// answered it does not leave the rule out in. undone is what the builds of the
// project in folder answered.
func notLeftOut(g project.Waived, tools []string, folder string, undone map[string][]plugin.NotDone) map[string]project.Said {
	rule, at, out := g.Skip.Rule, waivedFolderOf(g), map[string]project.Said{}
	if at == "" {
		return out
	}
	for _, tool := range tools {
		for _, n := range undone[tool] {
			if n.Rule != rule || n.What != string(plugin.AbilityLeaveOutFolder) || len(n.Folders) > 0 && !slices.Contains(n.Folders, path.Join(folder, at)) {
				continue
			}
			out[tool] = func(say func(string) string) string {
				return plugin.Shown(say(tool)) + ": the built file does not leave " + say(rule) + " out there (" +
					plugin.Shown(saidWords(n.Why, say)) + "): write the comment"
			}
		}
	}
	return out
}

// unbuiltByFolder is, by tool, the row of a waived folder where no build could
// be asked, for why.
func unbuiltByFolder(g project.Waived, tools []string, why string) map[string]project.Said {
	out := map[string]project.Said{}
	if waivedFolderOf(g) == "" {
		return out
	}
	for _, tool := range tools {
		out[tool] = func(say func(string) string) string {
			return plugin.Shown(say(tool)) + ": whether the built file leaves " + say(g.Skip.Rule) + " out there is not known (" +
				say(why) + "): write the comment if it still reports"
		}
	}
	return out
}

// winsOver are the rows of the lines that win over g, tool by tool of the
// waived rule.
func (w weakerLines) winsOver(ctx context.Context, g project.Waived) []project.Said {
	rule, at := g.Skip.Rule, waivedFolderOf(g)
	c := w.comparing()
	var rows []project.Said
	for _, tool := range w.from.tools() {
		if !slices.ContainsFunc(g.Bindings, func(b model.Binding) bool { return b.Tool == tool }) {
			continue
		}
		for _, a := range w.compared(ctx, c, tool) {
			rows = append(rows, w.notWaived(tool, rule, at, a.files, a.got)...)
		}
		if why, failed := w.seen.failed[tool]; failed {
			rows = append(rows, unreadOwn(g.Skip.Rule, tool+": your files were", why))
		} else if slices.Contains(w.seen.later, tool) {
			rows = append(rows, unreadOwn(g.Skip.Rule, tool+": your files were", "this run does not run the tool"))
		}
	}
	return rows
}

// unreadOwn is the row for lines that could not be compared: who were not, and why.
func unreadOwn(rule, who, why string) project.Said {
	return func(say func(string) string) string {
		return say(who) + " not compared (" + say(why) + "): a line of your own that turns " + say(rule) + " off still wins over this waiver"
	}
}

// notWaived are the rows of one comparison of tool that the waiver of rule under
// at does not answer for: each file not seen whole, and each line of the rule
// there that is weaker or can't be told.
func (w weakerLines) notWaived(tool, rule, at string, files []plugin.File, got plugin.CompareResponse) []project.Said {
	var rows []project.Said
	for _, u := range got.Unseen {
		rows = append(rows, unseenOwn(rule, tool, u))
	}
	for _, line := range got.Lines {
		if line.Rule != rule || !reaches(line, w.l.Folder, at) {
			continue
		}
		switch {
		case line.Verdict == plugin.VerdictWeaker:
			rows = append(rows, weakerRow(weakerSaid(tool, w.l.Pin.Version, line), line, heldText(files, line)))
		case line.Looser == nil && line.Verdict != plugin.VerdictCovered && line.Verdict != plugin.VerdictExtra:
			rows = append(rows, unjudgedOwn(weakerSaid(tool, w.l.Pin.Version, line), line))
		}
	}
	return rows
}

// unseenOwn is the row for a file that tool's plugin read and could not see
// whole.
func unseenOwn(rule, tool string, u plugin.Unread) project.Said {
	return func(say func(string) string) string {
		return say(tool) + ": " + plugin.Shown(say(u.File)) + " was not seen whole (" + plugin.Shown(saidWords(u.Why, say)) +
			"): a line there that turns " + say(rule) + " off still wins over this waiver"
	}
}

// unjudgedOwn is the row for a line of the waived rule that its plugin can't
// tell is weaker or not.
func unjudgedOwn(said project.Said, line plugin.CompareLine) project.Said {
	return func(say func(string) string) string {
		row := said(say) + "; the plugin can't tell whether this is weaker"
		if line.Line > 0 {
			row += ", so read " + lineSpan(line)
		}
		return row
	}
}

// reaches says whether line holds somewhere under the path at of the project in
// folder, "" for the whole of it. A line that names no folder holds everywhere.
func reaches(line plugin.CompareLine, folder, at string) bool {
	if len(line.Folders) == 0 || at == "" {
		return true
	}
	return slices.ContainsFunc(asProjectNames(line.Folders, folder), func(f string) bool {
		return f == "" || f == at || strings.HasPrefix(f, at+"/") || strings.HasPrefix(at, f+"/")
	})
}
