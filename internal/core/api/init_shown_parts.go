package coreapi

// What init and upgrade say of the parts the files show and the pin doesn't
// name. check asks for those parts' tools, so a plan that names none of them
// ends at a first check that is red.

import (
	"context"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// partsShown is what a plan reads to say its lines.
type partsShown struct {
	p    port.Ports
	l    project.Loaded
	rows []Reader
	open func() (port.History, error)
	// take says how the part of the tags given is taken.
	take func(tags string) string
}

// look is what ofOtherParts looks at in the project, whose files repo holds,
// and in the release got, of which no plugin is opened.
func (s partsShown) look(ctx context.Context, repo fs.FS, book model.Book, got *pinnedRelease, units []unit, nested project.Nested) partsLook {
	tracked := sync.OnceValue(func() audit.TrackedFiles { return trackedFiles(ctx, s.l.Root, s.open) })
	return partsLook{
		configured: configIn(repo), noPlugin: noPluginOf(lockedTools(s.p.Tree, got), pluginTools{}.installed),
		signs: signsOf(book.Signs, s.l.Folder, tracked, units, nested.Projects, readManifests(s.p.Dependencies, s.l.Root, s.l.Folder)),
	}
}

// keptTools are the tools asked for in a unit whose parts are not theirs, by
// the unit's folder as check's rows name it.
type keptTools struct {
	all map[string][]string
	// configured are those of all that a config in the unit keeps asked for.
	configured map[string][]string
	// seen are check's rows of the parts that the files of those units show:
	// ofOtherParts looks for no sign where a config is there.
	seen map[string]bool
	// unread is why the look for a sign of a configured tool's part did not come
	// to its end, "" where it did.
	unread string
}

func keptIn(book model.Book, units []unit, asked scoped, sources []audit.Source, look partsLook) keptTools {
	kept := keptTools{all: map[string][]string{}, configured: map[string][]string{}, seen: map[string]bool{}}
	for i, u := range units {
		dir := u.dir
		if dir == "" || dir == "." {
			dir = "the project's root"
		}
		for _, b := range asked.inUnit[i] {
			if !toolUnused(book.ToolParts, b.Tool, u.scope.Parts) {
				continue
			}
			kept.all[dir] = append(kept.all[dir], b.Tool)
			if at := slices.IndexFunc(sources, func(src audit.Source) bool { return src.Takes(b) }); at >= 0 &&
				len(sources[at].Files) > 0 && !sources[at].WholeRepo() && look.configured(sources[at], u.dir) {
				kept.configured[dir] = append(kept.configured[dir], b.Tool)
				noSign(book.Signs, seenFor(look.signs(i), &kept.unread), u.dir, book.ToolParts[b.Tool], kept.seen)
			}
		}
	}
	return kept
}

// lines are check's row of each part the files of units show and the pin does
// not name, with the tools it then asks for, and check's row where the files
// could not be looked through. A tool of another part that a config alone keeps asked for
// has no row of check's, and gets a line of its own. Each part and each such
// tool ends with the two ways on.
func (s partsShown) lines(ctx context.Context, book model.Book, got *pinnedRelease, units []unit, nested project.Nested) []string {
	const unknown = "whether a unit shows a part of another tool is not known: "
	repo, err := s.p.Tree.FS(s.l.Root)
	if err != nil {
		return []string{unknown + model.Shown(err.Error())}
	}
	manifests, refused := releasedManifests(s.p.Tree, got)
	if len(refused) > 0 {
		return []string{unknown + refused[0].said()}
	}
	sources, _ := withReleased(manifests, givingWay(sourcesOf(s.rows), manifests, refused))
	look := s.look(ctx, repo, book, got, units, nested)
	asked, rows := ofOtherParts(book, units, scopeBook(book, units), sources, look)
	kept := keptIn(book, units, asked, sources, look)
	out, said := s.signLines(book, rows, kept)
	return append(out, s.configLines(book, kept, said)...)
}

// ofPart are the tools of part asked for in the folders that the row of check
// ending in rest is about, and those of them that have a config there, both in
// order. said is told each tool, by folder and name.
func (k keptTools) ofPart(book model.Book, part, rest string, said map[string]bool) (tools, configs []string) {
	for dir, of := range k.all {
		if !strings.Contains(rest, " the parts of "+dir+" don't name it") {
			continue
		}
		for _, tool := range of {
			if !slices.Contains(book.ToolParts[tool], part) {
				continue
			}
			tools = append(tools, tool)
			said[dir+"\x00"+tool] = true
			if slices.Contains(k.configured[dir], tool) {
				configs = append(configs, tool)
			}
		}
	}
	slices.Sort(tools)
	slices.Sort(configs)
	return slices.Compact(tools), slices.Compact(configs)
}

// signLines are rows that count no rule and the rows of kept.seen, a row of a
// part with the tools of kept that are of it and the ways on, which name the
// configs of those of them that have one. said holds each of those tools, by
// folder and name.
func (s partsShown) signLines(book model.Book, rows []model.NotChecked, kept keptTools) (out []string, said map[string]bool) {
	said = map[string]bool{}
	ofParts := maps.Clone(kept.seen)
	// ofOtherParts looks for no sign of a tool with a config, so it may hold no
	// row of a look that only kept made
	if kept.unread != "" && !slices.ContainsFunc(rows, func(r model.NotChecked) bool { return r.Msg == partsUnread(kept.unread) }) {
		rows = append(slices.Clone(rows), model.NotChecked{Msg: partsUnread(kept.unread)})
	}
	for _, r := range rows {
		switch {
		case r.Left != nil:
		case strings.Contains(r.Msg, ": seen in "):
			ofParts[r.Msg] = true
		default:
			out = append(out, model.Shown(r.Msg))
		}
	}
	for _, row := range slices.Sorted(maps.Keys(ofParts)) {
		part, rest, _ := strings.Cut(row, ": seen in ")
		tools, configs := kept.ofPart(book, part, rest, said)
		line := row
		if len(tools) > 0 {
			line += " (" + strings.Join(tools, ", ") + ")"
		}
		out = append(out, model.Shown(line)+"; "+s.take("part:"+part)+", "+removeWays(configs))
	}
	return out, said
}

// removeWays is the other way on from a part a file shows: to remove the file,
// and with it the config of each of configs, which would keep its tool asked
// for.
func removeWays(configs []string) string {
	switch len(configs) {
	case 0:
		return "or remove the file if it doesn't belong there"
	case 1:
		return "or remove the file and the config of " + configs[0] + " if they don't belong there"
	}
	return "or remove the file and the configs of " + strings.Join(configs, " and ") + " if they don't belong there"
}

// configLines is a line for each tool of kept that a config keeps asked for and
// said does not hold.
func (s partsShown) configLines(book model.Book, kept keptTools, said map[string]bool) []string {
	var out []string
	for _, dir := range slices.Sorted(maps.Keys(kept.configured)) {
		for _, tool := range slices.Compact(slices.Sorted(slices.Values(kept.configured[dir]))) {
			if said[dir+"\x00"+tool] {
				continue
			}
			parts := book.ToolParts[tool]
			line := tool + ": a config of it is there, and the parts of " + dir + " don't name " + strings.Join(parts, " or ") + ", so it is asked for as before"
			out = append(out, model.Shown(line)+"; "+s.take(strings.Join(model.DeclaredTags(parts, nil), " or "))+", or remove the config if it doesn't belong there")
		}
	}
	return out
}

// belowMoves is what an upgrade's plan says below the lines that move: the
// places opened and the parts the files show, each where it has a line.
func (r upgradeRead) belowMoves(ctx context.Context, to pinnedRelease, opened model.Section) []model.Section {
	return slices.DeleteFunc([]model.Section{opened, r.shownParts(ctx, to)}, func(s model.Section) bool { return len(s.Lines) == 0 })
}

// shownParts is what an upgrade's plan says of the parts the files of the
// project show and its pin doesn't name, by the release to. Where the units
// cannot be read, the plan says so.
func (r upgradeRead) shownParts(ctx context.Context, to pinnedRelease) model.Section {
	out := model.Section{Title: "parts the files show"}
	repo, err := r.p.Tree.FS(r.l.Root)
	if err == nil {
		var units []unit
		var nested project.Nested
		if units, _, nested, err = projectUnits(ctx, r.p, repo, r.l, r.ask, project.ImplicationsOf(to.book().Vocabulary)); err == nil {
			s := partsShown{p: r.p, l: r.l, rows: r.ask.Readers.Rows, open: r.ask.OpenHistory,
				take: func(tags string) string { return "take the part with " + tags + " in tags of " + r.l.PinPath }}
			out.Lines = s.lines(ctx, to.book(), &to, units, nested)
			return out
		}
	}
	out.Lines = []string{"whether a unit shows a part of another tool is not known: " + r.say(model.Shown(err.Error()))}
	return out
}
