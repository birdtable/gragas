package coreapi

// What shows that a project has what a waiting binding is about (the
// binding's shown_by), looked for in its tracked files, and what init's plan
// says of it: each mark that is seen, and the line that names the places.

import (
	"context"
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// markLook is what marks are looked for among: the project's tracked files,
// none of a nested project, the dependencies of their manifests, and why each
// manifest that could not be read was not.
type markLook struct {
	paths  []string
	deps   []project.Dependency
	unread []string
}

// initLook looks at the project at root, which init sets up. A project whose
// files cannot be listed shows nothing.
func initLook(ctx context.Context, p port.Ports, root model.Root, open func() (port.History, error)) func() markLook {
	return func() markLook {
		tracked := trackedFiles(ctx, root, open)
		nested := project.NestedOf(p.Tree, p.FileNames, project.Loaded{Root: root, PinPath: projectPinPath}, tracked.Paths)
		var out markLook
		for _, file := range tracked.Paths {
			if nested.Holds(path.Dir(file)) {
				continue
			}
			out.paths = append(out.paths, file)
			if p.Dependencies == nil {
				continue
			}
			// one path a call, so a manifest that cannot be read costs its own only
			got, err := project.Gather(p.Dependencies, root, "", []string{file}, nil)
			if err != nil {
				out.unread = append(out.unread, file+" could not be read, so no sign of a place was looked for in it: "+err.Error())
				continue
			}
			out.deps = append(out.deps, got.Dependencies...)
		}
		return out
	}
}

// seen is the first of marks that look shows, with the file it was seen in.
func (look markLook) seen(marks []model.ShownMark) (model.ShownMark, string, bool) {
	for _, m := range marks {
		sign := model.Sign{Dimension: "place", Tag: "shown", Pattern: m.Path, Dependency: m.Dependency}
		if got := project.Seen([]model.Sign{sign}, "", look.paths, look.deps); len(got) > 0 {
			return m, got[0].File, true
		}
	}
	return model.ShownMark{}, "", false
}

// waitingRule is a binding of a rule in force, of those that apply to a pin,
// that waits: the places it waits for and its marks.
type waitingRule struct {
	rule  model.RuleID
	waits []string
	marks []model.ShownMark
}

// waitingOf are those of book under pin, nothing for places the book does not
// know.
func waitingOf(book model.Book, pin model.Pin) []waitingRule {
	named, err := newPlaceFill(book, pin.Places)
	if err != nil {
		return nil
	}
	scope := project.DeclaredScope(book, pin.Tags)
	var out []waitingRule
	for _, rule := range book.Rules {
		if rule.Status != model.Active && rule.Status != model.Trial || !project.Applies(rule, scope) {
			continue
		}
		for _, bd := range rule.Bindings {
			if bd.Fills == nil {
				continue
			}
			if filled, err := link.Fill(bd.Options, bd.Fills, named.places); err == nil && len(filled.Waits) > 0 {
				out = append(out, waitingRule{rule: rule.ID, waits: filled.Waits, marks: bd.ShownBy})
			}
		}
	}
	return out
}

// sighting is where a mark of a place was first seen: the file, and the mark's
// path, "" for a dependency.
type sighting struct{ file, path string }

// shownIn are a line for each rule of waiting whose mark look shows, and each
// place's first sighting.
func shownIn(waiting []waitingRule, look markLook) ([]string, map[string]sighting) {
	var lines []string
	at := map[string]sighting{}
	for _, w := range waiting {
		mark, file, ok := look.seen(w.marks)
		if !ok {
			continue
		}
		said := file + " is there"
		if mark.Dependency != "" {
			said = file + " depends on " + mark.Dependency
		}
		if line := said + ", and " + string(w.rule) + " waits for " + strings.Join(w.waits, ", "); !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
		for _, id := range w.waits {
			if _, there := at[id]; !there {
				at[id] = sighting{file: file, path: mark.Path}
			}
		}
	}
	return lines, at
}

// markLines are the plan's lines on the places that a rule of pin waits for:
// why each manifest was not read, a line for each rule whose mark look shows,
// and the line that names every one of those places. The project is looked at
// only where a binding that waits has a mark.
func markLines(book model.Book, pin model.Pin, look func() markLook) []string {
	waiting := waitingOf(book, pin)
	if len(waiting) == 0 {
		return nil
	}
	var waited []string
	marked := false
	for _, w := range waiting {
		waited = append(waited, w.waits...)
		marked = marked || len(w.marks) > 0
	}
	slices.Sort(waited)
	var lines []string
	at := map[string]sighting{}
	if marked {
		found := look()
		lines, at = shownIn(waiting, found)
		lines = append(slices.Clone(found.unread), lines...)
	}
	return append(lines, namingLine(book, pin.Places, slices.Compact(waited), at))
}

// namingLine is the line that names each place of waited beside those of was:
// with the book's example, or, where the example takes in none of the file a
// mark was seen in, with that mark's path (namedBy). A group of a set keeps its
// example, since one mark cannot tell two groups apart.
func namingLine(book model.Book, was map[string]any, waited []string, at map[string]sighting) string {
	values, _ := examples(book.Vocabulary.Places)
	places := maps.Clone(was)
	if places == nil {
		places = map[string]any{}
	}
	for _, id := range waited {
		set, group, grouped := strings.Cut(id, ".")
		if grouped {
			all, ok := values[set].(map[string]any)
			if !ok {
				continue
			}
			have, ok := places[set].(map[string]any)
			if !ok {
				have = map[string]any{}
			}
			have = maps.Clone(have)
			have[group] = all[group]
			places[set] = have
			continue
		}
		places[id] = values[id]
		if value, ok := namedBy(book.Vocabulary.Places, id, values[id], at[id]); ok {
			places[id] = value
		}
	}
	text, err := json.Marshal(map[string]any{"places": places})
	if err != nil {
		return "to name them: gragas init --places <file>"
	}
	return "to name them: gragas init --places <file>, the file holding " + string(text) + " (put your own patterns where these stand)"
}

// namedBy is the value that names the place id by the mark seen, in the form the
// place takes, and whether it stands for the example. It does where the place
// is one of paths, its example does not take the seen file, and the mark's path
// does, as it is or below any folder: a mark with no folder fits a file by its
// bare name, which a place does not.
func namedBy(declared []model.Place, id string, example any, seen sighting) (any, bool) {
	i := slices.IndexFunc(declared, func(d model.Place) bool { return d.ID == id })
	if i < 0 || declared[i].Shape == "words" || seen.path == "" {
		return nil, false
	}
	has := stringsOf(example)
	if text, ok := example.(string); ok {
		has = []string{text}
	}
	if takes(has, seen.file) {
		return nil, false
	}
	for _, pattern := range []string{seen.path, "**/" + seen.path} {
		if !takes([]string{pattern}, seen.file) {
			continue
		}
		if declared[i].One {
			return pattern, true
		}
		return []string{pattern}, true
	}
	return nil, false
}

// stringsOf are the strings of a list that was read from JSON.
func stringsOf(v any) []string {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, one := range list {
		if s, ok := one.(string); ok {
			out = append(out, s)
		}
	}
	return out
}
