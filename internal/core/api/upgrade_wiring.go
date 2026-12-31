package coreapi

// The lines of the project's own files that an upgrade changes: what init would
// print over the release the lock holds beside what it prints over the target,
// both over the project as it stands. An upgrade writes none of them.

import (
	"context"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// wiringSide is what one release asks for: the lines of its tools, and those of
// the CI for a tool that runs as node, or in words what such a CI needs.
type wiringSide struct {
	lines, node []model.WiringLine
	said        string
}

// projectWired is the project's files as the printed lines name them. A root
// that cannot be opened holds none, as wiredAt has it.
func (w upgradeWrite) projectWired() wired {
	l := w.r.l
	repo, err := w.r.p.Tree.FS(l.Root)
	if err != nil {
		return wired{}
	}
	if l.Folder == "" || l.Folder == "." {
		return wired{repo: repo}
	}
	return wired{repo: projectFolder(repo, l.Folder), above: repo, below: l.Folder}
}

// wiringAsk is what the lines of the release got are made from, for the tools
// its rules use in scopes.
func (w upgradeWrite) wiringAsk(got pinnedRelease, scopes []project.Scope) (ProjectWiringAsk, error) {
	return releaseWiring(w.r.p, w.r.line, w.r.ask.Tiers, got, scopes)
}

// releaseWiring is what the lines of the release got are made from, in a project
// whose packages have scopes: its manifests, and the tools its rules use there.
func releaseWiring(p port.Ports, line LineMaker, tiers TierTable, got pinnedRelease, scopes []project.Scope) (ProjectWiringAsk, error) {
	shipped, err := releasedTools(p.Tree, got.held)
	if err != nil {
		return ProjectWiringAsk{}, err
	}
	ask := ProjectWiringAsk{Line: line, Tools: usedTools(got.book(), scopes), Words: LoadCIWords(p.Assets), Tiers: tiers, Released: shipped, Hooks: hookTiers(got.book(), scopes)}
	if ask.Line == nil {
		ask.Line = plainWords
	}
	return ask, nil
}

// movedLines are the lines that differ between the two releases of got. ci is
// what the plan says of the CI already, which is not said a second time. The
// project's files are read and are no input of the plan, which writes none.
func (w upgradeWrite) movedLines(ctx context.Context, got upgradeGot, ci model.ProjectWiring) (AskedLines, error) {
	out := AskedLines{From: w.r.say(got.in.From), To: w.r.say(got.in.To)}
	if got.in.From == got.in.To {
		return out, nil
	}
	ask := func(of pinnedRelease) (ProjectWiringAsk, error) {
		return w.wiringAsk(of, packageScopes(ctx, w.r.p, w.r.l, w.r.ask, of.book()))
	}
	to, err := ask(got.to)
	if err != nil {
		return out, w.r.manifestsUnread(got.to, err)
	}
	from, unread := ask(got.from)
	from.Tools = w.heldOn(from)
	to.Tools = slices.DeleteFunc(to.Tools, func(tool string) bool {
		return w.off[tool] || w.waits[tool] && !slices.Contains(from.Tools, tool)
	})
	files, built := w.projectWired(), w.builtSettings(to)
	files.judged = judgedAt(ctx, w.r.p.Tree, w.r.l.Root, w.r.ask.OpenHistory).below(w.r.l.Folder)
	now, err := sideOf(to, files, built)
	if err != nil {
		return out, fmt.Errorf("upgrade: %w", err)
	}
	var was wiringSide
	folders, went := goneFolders(from, to, files)
	maps.Copy(went, built)
	if unread == nil {
		was, unread = sideOf(from, files, went)
	}
	if unread != nil {
		// the held release's lines are only what the target's are compared
		// with, so none of them stops the move away from it
		was, folders, out.Unknown = wiringSide{}, nil, "the lines release "+out.From+" asked for could not be read"
	}
	out.New, out.Changed, out.Gone = pairedLines(was.lines, now.lines)
	out.Gone = append(out.Gone, folders...)
	switch {
	case len(now.node) > 0 && len(was.node) == 0 && !saysText(ci.Lines, now.node[0]):
		out.New = append(out.New, now.node...)
	case len(was.node) > 0 && len(now.node) == 0:
		out.Gone = append(out.Gone, was.node...)
	}
	if was.said == "" && len(ci.Lines) == 0 {
		out.CIStep = now.said
	}
	for _, lines := range []*[]model.WiringLine{&out.New, &out.Changed, &out.Gone} {
		*lines = SaidWiring(w.r.say, model.ProjectWiring{Lines: *lines}).Lines
	}
	return out, nil
}

// heldOn are the tools of from that had lines in the project: one whose files are
// built and of which the lock holds none was built to no file, and nothing ran it.
func (w upgradeWrite) heldOn(from ProjectWiringAsk) []string {
	placed := w.heldTools()
	return slices.DeleteFunc(slices.Clone(from.Tools), func(tool string) bool { return from.Released[tool].Build != nil && !placed[tool] })
}

// builtSettings are the tools whose setting line is its build's to say: those
// whose build asked for a line, and while a plugin of the release waits for its
// approval each that has a build.
func (w upgradeWrite) builtSettings(to ProjectWiringAsk) map[string]bool {
	out := map[string]bool{}
	for _, l := range w.built {
		out[l.Tool] = true
	}
	if w.brings != nil && len(w.brings.open) > 0 {
		for tool, m := range to.Released {
			out[tool] = out[tool] || m.Build != nil
		}
	}
	return out
}

// goneFolders is a line for each tool of from that to has none of and whose files
// were built: the folder they are in, since which lines its build asked for is
// not known without a run of it, and each names a file there. The second answer
// is those tools, whose manifest's own setting line is not the one a person has.
func goneFolders(from, to ProjectWiringAsk, files wired) ([]model.WiringLine, map[string]bool) {
	var out []model.WiringLine
	tools := map[string]bool{}
	for _, tool := range from.Tools {
		m := from.Released[tool]
		if _, stays := to.Released[tool]; m.Build == nil || stays && slices.Contains(to.Tools, tool) {
			continue
		}
		tools[tool] = true
		wl := model.WiringLine{Kind: model.WiringSetting, Tool: tool, Text: path.Dir(project.PlaceFile{Tool: tool, Name: "x"}.Path()) + "/"}
		place, note := files.config(m.Config, model.WiringAsLine, ""), "each line that names a file of this folder"
		if isModule(place.File) {
			note += ", and each entry of the exported list with the name such a line imports"
		}
		out = append(out, atPlace(wl, place, note))
	}
	return out, tools
}

// sideOf is what the release of ask asks for in files, without the setting line
// of a tool of built. An install line is not made, and neither is a run line that
// holds the release's table: the plan says both.
func sideOf(ask ProjectWiringAsk, files wired, built map[string]bool) (wiringSide, error) {
	var out wiringSide
	for _, tool := range ask.Tools {
		m, ok := ask.Released[tool]
		if !ok {
			continue
		}
		if !built[tool] {
			setting, err := settingLines(tool, m.Setting, m.Config, ask.Line, files)
			if err != nil {
				return wiringSide{}, err
			}
			out.lines = append(out.lines, setting...)
		}
		run, err := toolRunLines(tool, m, ask, files)
		if err != nil {
			return wiringSide{}, err
		}
		hook, _, err := toolHook(tool, m, ask, files)
		if err != nil {
			return wiringSide{}, err
		}
		out.lines = append(append(out.lines, run...), hook...)
	}
	out.node, out.said = nodeLines(ask, files)
	return out, nil
}

// pairedLines are the lines of now that was has none of the kind and tool of,
// those it has in another form, each with what it was, and those of was that now
// has none of. A tool has one line of a kind at most.
func pairedLines(was, now []model.WiringLine) (added, changed, gone []model.WiringLine) {
	same := func(a model.WiringLine) func(model.WiringLine) bool {
		return func(b model.WiringLine) bool { return a.Kind == b.Kind && a.Tool == b.Tool }
	}
	for _, line := range now {
		at := slices.IndexFunc(was, same(line))
		switch {
		case at < 0:
			added = append(added, line)
		// a remark beside the place is no part of what a person has in a file
		case was[at].Text != line.Text || was[at].Tier != line.Tier || was[at].Place != line.Place:
			old := was[at]
			line.Was = &old
			changed = append(changed, line)
		}
	}
	for _, line := range was {
		if !slices.ContainsFunc(now, same(line)) {
			gone = append(gone, line)
		}
	}
	return added, changed, gone
}

// saysText says that lines hold the text of line.
func saysText(lines []model.WiringLine, line model.WiringLine) bool {
	return slices.ContainsFunc(lines, func(l model.WiringLine) bool { return l.Text == line.Text })
}

// openPlaces are the places of book that pin names nothing for and a rule in
// force fills from, each with those rules.
func openPlaces(book model.Book, pin model.Pin) (map[string][]string, error) {
	fill, err := newPlaceFill(book, pin.Places)
	if err != nil {
		return nil, err
	}
	out := map[string][]string{}
	for id, place := range fill.places {
		if len(place.Values) > 0 || len(place.Groups) > 0 {
			continue
		}
		for _, r := range book.Rules {
			if ruleFills(book, r, pin, id) {
				out[id] = append(out[id], string(r.ID))
			}
		}
	}
	return out, nil
}

// placesTitle heads what an upgrade's plan says of the places not named.
const placesTitle = "places the project has not named"

// openedSection is what the plan says of the places open with the book now:
// each that was not with the book was, with the rules that wait for it, and the
// others on one line. It has no lines where none is open.
func openedSection(was, now model.Book, pin model.Pin, say func(string) string) (model.Section, error) {
	open, err := openPlaces(now, pin)
	if err != nil {
		return model.Section{}, fmt.Errorf("the places of the release: %w", err)
	}
	before, err := openPlaces(was, pin)
	if err != nil {
		before = nil // the held release refuses what the pin names, so each is said whole
	}
	out := model.Section{Title: placesTitle}
	if len(open) == 0 {
		return out, nil
	}
	var stay []string
	for _, id := range slices.Sorted(maps.Keys(open)) {
		if _, there := before[id]; there {
			stay = append(stay, id)
			continue
		}
		waits := " waits for it"
		if len(open[id]) > 1 {
			waits = " wait for it"
		}
		out.Lines = append(out.Lines, "new: "+id+": "+strings.Join(open[id], ", ")+waits)
	}
	if len(stay) > 0 {
		out.Lines = append(out.Lines, "open before too: "+strings.Join(stay, ", "))
	}
	out.Lines = append(out.Lines, "to name them, after the yes: gragas init --places, with a JSON file of the places")
	shown := model.Section{Title: out.Title}
	for _, line := range out.Lines {
		shown.Lines = append(shown.Lines, saidSentence(line, say))
	}
	out.Shown = &shown
	return out, nil
}
