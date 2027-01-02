package coreapi

// What check says of a must rule that waits for a place, on every run and with
// nothing saved: whether there is anything in the project the rule could be
// about, and whether something shows that the project has what the place holds.

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// lookAt is what marks are looked for among: the files about, and the
// dependencies of the manifests among all, but those of a nested project.
func lookAt(deps port.Dependencies, root model.Root, nested project.Nested, about, all []string) markLook {
	var out markLook
	for _, file := range about {
		if !nested.Holds(path.Dir(file)) {
			out.paths = append(out.paths, file)
		}
	}
	for _, file := range all {
		if nested.Holds(path.Dir(file)) {
			continue
		}
		// one path a call, so a manifest that cannot be read costs its own only
		got, err := project.Gather(deps, root, "", []string{file}, nil)
		if err != nil {
			out.unread = append(out.unread, file+" could not be read, so no sign of a place was looked for in it: "+err.Error())
			continue
		}
		out.deps = append(out.deps, got.Dependencies...)
	}
	return out
}

// waitingLook is what a waiting must rule is weighed by.
type waitingLook struct {
	// known says the project's files could be listed.
	known bool
	// look is asked only where a rule waits, on a release that has marks.
	look func() markLook
}

// ruleWaits is what the placed files' check weighs a waiting must rule by.
type ruleWaits struct {
	book  model.Book
	named map[string]link.Place
	by    waitingLook
	// stood are the rules whose standing line has been said, with that line.
	stood map[model.RuleID]string
}

// weighedBy is nil where the release refuses the pin's places, and then no
// rule is weighed.
func weighedBy(book model.Book, by pluginTools, look waitingLook) *ruleWaits {
	f, err := newPlaceFill(book, by.pinned)
	if err != nil {
		return nil
	}
	return &ruleWaits{book: book, named: f.places, by: look, stood: map[model.RuleID]string{}}
}

// weigh is weighWaiting of the rule by every binding of it that waits with the
// places the pin names, of any tool, with the places they wait for: none where
// none waits. A tool its plugin does not read has its file placed all the same,
// so its bindings are asked too, though no read of it counts them as waiting.
func (w *ruleWaits) weigh(id model.RuleID) (places []string, missing, standing string) {
	all := map[waitingBinding]bool{}
	for _, rule := range w.book.Rules {
		for _, bd := range rule.Bindings {
			all[waitingBinding{string(rule.ID), bd.Tool, bd.Key}] = true
		}
	}
	if places = waitedFor(w.book, id, all, w.named); len(places) == 0 {
		return nil, "", ""
	}
	missing, standing = weighWaiting(w.book, id, places, waitingBindings(w.book, id, all, w.named), w.by)
	return places, missing, standing
}

// said is whether the rule's standing line has been said.
func (w *ruleWaits) said(id model.RuleID) bool {
	if w == nil {
		return false
	}
	_, said := w.stood[id]
	return said
}

// aboutFiles are the paths of the project in folder, but those no rule is about:
// a tool file the lock holds and a tool's own config file, which init puts in an
// empty folder.
func aboutFiles(paths []string, folder string, lock *model.LockRecord, configs []audit.Source) []string {
	held := map[string]bool{}
	if lock != nil {
		for _, f := range lock.Tools {
			held[path.Join(folder, f.Path)] = true
		}
	}
	var names []string
	for _, c := range configs {
		names = append(names, c.Files...)
	}
	return slices.DeleteFunc(slices.Clone(paths), func(file string) bool {
		return !ofTheProject(folder, file) || held[file] || slices.ContainsFunc(names, func(name string) bool {
			return file == name || strings.HasSuffix(file, "/"+name)
		})
	})
}

// ofTheProject is whether the file is in folder, "" and "." being the whole tree.
func ofTheProject(folder, file string) bool {
	return folder == "" || folder == "." || strings.HasPrefix(file, folder+"/")
}

// allWaits are the places the rule's bindings wait for where none is named.
func allWaits(book model.Book, id model.RuleID, none map[string]link.Place) []string {
	var out []string
	for _, rule := range book.Rules {
		if rule.ID != id {
			continue
		}
		for _, bd := range rule.Bindings {
			if bd.Fills == nil {
				continue
			}
			if filled, err := link.Fill(bd.Options, bd.Fills, none); err == nil {
				out = addNew(out, filled.Waits)
			}
		}
	}
	return out
}

// hasMarks is whether the release says of any binding what shows its place. A
// release made before the column says it of none; one made after says it of
// every binding of a must rule that waits (unmarked).
func hasMarks(book model.Book) bool {
	return slices.ContainsFunc(book.Rules, func(r model.Rule) bool {
		return slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return len(b.ShownBy) > 0 })
	})
}

// weighWaiting is what check says of the must rule id, which waits for places
// by the bindings waiting: missing is what ends the run, "" where nothing
// does, and then standing is the line said of the rule.
func weighWaiting(book model.Book, id model.RuleID, places []string, waiting []model.Binding, by waitingLook) (missing, standing string) {
	list := strings.Join(places, ", ")
	missing = "waits for " + list
	if !hasMarks(book) {
		return "", string(id) + " is not judged: this rulebook release has no marks for a place. If the project has " + list + ", name " + list
	}
	if !by.known {
		return missing + ", and the project's files could not be listed", ""
	}
	look := by.look()
	if len(look.unread) > 0 {
		return missing + ", and " + look.unread[0], ""
	}
	files := filesOfRule(book, id)
	first := ""
	if at := slices.IndexFunc(look.paths, func(file string) bool { return takes(files, file) }); at >= 0 {
		first = look.paths[at]
	} else if len(files) > 0 {
		return "", string(id) + " has no file to judge yet (" + strings.Join(files, ", ") + "); it asks for " + list + " with the first one"
	}
	return weighMarks(string(id), list, first, waiting, look)
}

// weighMarks is weighWaiting of a rule by the marks of its waiting bindings:
// first is a file of the rule's, "" where its files are not known.
func weighMarks(id, list, first string, waiting []model.Binding, look markLook) (missing, standing string) {
	missing = "waits for " + list
	var looked []string
	for _, b := range waiting {
		if len(b.ShownBy) == 0 {
			if first != "" {
				missing += ", and " + first + " is among its files"
			}
			return missing, ""
		}
		if mark, file, ok := look.seen(b.ShownBy); ok {
			if mark.Dependency != "" {
				return missing + ", and " + file + " depends on " + mark.Dependency, ""
			}
			return missing + ", and " + file + " is there", ""
		}
		for _, m := range b.ShownBy {
			said := m.Path
			if m.Dependency != "" {
				said = "the dependency " + m.Dependency
			}
			looked = addNew(looked, []string{said})
		}
	}
	return "", id + " is not judged: nothing shows that the project has " + list + " (looked for: " + strings.Join(looked, ", ") + "). If it has them, name " + list
}

// filesOfRule are the path patterns of the files the rule is about, none where it
// names none or the repository.
func filesOfRule(book model.Book, id model.RuleID) []string {
	for _, r := range book.Rules {
		if r.ID == id && !slices.Equal(r.Files, []string{"repository"}) {
			return r.Files
		}
	}
	return nil
}

// waitingBindings are the bindings of the rule that wait for a place.
func waitingBindings(book model.Book, id model.RuleID, waits map[waitingBinding]bool, named map[string]link.Place) []model.Binding {
	var out []model.Binding
	for _, rule := range book.Rules {
		if rule.ID != id {
			continue
		}
		for _, bd := range rule.Bindings {
			if bd.Fills == nil || !waits[waitingBinding{string(id), bd.Tool, bd.Key}] {
				continue
			}
			if filled, err := link.Fill(bd.Options, bd.Fills, named); err == nil && len(filled.Waits) > 0 {
				out = append(out, bd)
			}
		}
	}
	return out
}

// leftWaiting is leftOut of the rules left out for a place nobody named. Each
// must rule is weighed as where nothing is placed (unplacedRules), and one the
// project is not shown to have anything for is said by its standing line alone
// (docs/spec.md: "`check` is red over a waiting must rule only where the
// project shows it has the thing, or the release forgot to say what shows it,
// or the files cannot be read"). The line and its row keep every other rule.
func (c *placedCheck) leftWaiting(l lackingLine, must []model.RuleID) {
	var kept, ends []model.RuleID
	var shown []string
	for _, id := range l.rules {
		if !slices.Contains(must, id) {
			kept = append(kept, id)
			continue
		}
		places, missing, standing := c.waiting.weigh(id)
		// A release with no marks at all says nothing of what shows a place:
		// weighWaiting then gives no missing, and here the run ends as it did.
		// That is the release that forgot to say what shows it.
		if len(places) > 0 && missing == "" && hasMarks(c.waiting.book) {
			c.standing(id, standing)
			continue
		}
		kept, ends = append(kept, id), append(ends, id)
		if missing != "" {
			shown = append(shown, string(id)+" "+missing)
		}
	}
	if len(kept) == 0 {
		return
	}
	c.unjudged(l.tool, ends, strings.Join(append([]string{l.without(kept)}, shown...), "; "))
}

// standing counts the rule as not judged and says its standing line, once
// however many tools' files lack it.
func (c *placedCheck) standing(id model.RuleID, line string) {
	c.mustUnread([]model.RuleID{id})
	if !c.waiting.said(id) {
		c.waiting.stood[id] = line
		c.unchecked(line)
	}
}
