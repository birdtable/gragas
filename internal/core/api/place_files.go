package coreapi

// The files a release places in a project (spec S42): a tool whose config
// cannot extend an installed build reads a file of its own, so the release's
// file for it lies in the project at .gragas/presets/<tool>/<name>, with its
// digest in the lock. init, preset and upgrade place them here and nowhere
// else, and project.PlaceFiles judges each against the lock and the project.

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/link"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// placeScope is every path a file is placed at below folder, as a plan's scope
// names it: what is below one tool's folder.
func placeScope(folder string) string { return path.Join(folder, ".gragas/presets/*/**") }

// placedProject is the project files are placed in: folder, the one that holds
// .gragas/, from root.
type placedProject struct {
	root   model.Root
	folder string
}

// placesOf is what the release got places in a project: of each of its tool
// plugins whose manifest builds, what that build answers, and of the others
// those the manifest names in place, as the release ships them at
// presets/<tool>/<name>. A tool that extends an installed build and builds
// nothing has none. The manifest is read from the release, held to its list, and judged as
// a plugin opened here is; no module is opened, so nothing of the release runs.
// The name of the project's own file a build takes in is the manifest's too.
//
// A tool the book says is for some parts has its file placed only where parts,
// the pin's, hold one of them.
func placesOf(tree port.Tree, from pinnedRelease, parts []string, in placedProject) (toPlace, error) {
	got := from.held
	out := toPlace{unused: map[string]bool{}, owns: map[string]string{}, linters: map[string][]string{}, targets: map[string][]plugin.Target{}, settings: map[string]*plugin.Setting{}, runs: map[string]string{}, roots: map[string]string{}, manifests: map[string]plugin.Tool{}, configs: map[string][]string{}, beside: map[string][]string{}, tested: from.book().Identity.Tested}
	for _, e := range got.List.Files {
		steps := strings.Split(e.Path, "/")
		if len(steps) != 4 || steps[0] != folderPlugins || steps[3] != pluginbundle.ManifestFile {
			continue
		}
		m, err := releasedTool(tree, got, steps[1], steps[2])
		if err != nil {
			return toPlace{}, err
		}
		if m == nil || m.Extends && m.Build == nil {
			continue
		}
		// an unused tool's too: its root file is taken away with the rest
		if m.Config != nil {
			for _, name := range m.Config.Files {
				out.roots[name] = m.Tool
			}
		}
		if toolUnused(from.book().ToolParts, m.Tool, parts) {
			out.unused[m.Tool] = true
			continue
		}
		if err := placeTool(tree, from, *m, &out); err != nil {
			return toPlace{}, err
		}
	}
	return out, nil
}

// placeTool adds to out what the manifest m says of its tool, and the files
// the release places for it.
func placeTool(tree port.Tree, from pinnedRelease, m plugin.Tool, out *toPlace) error {
	out.targets[m.Tool] = m.Targets
	out.manifests[m.Tool] = m
	out.settings[m.Tool] = m.Setting
	var err error
	if out.runs[m.Tool], _, err = hookCommand(m.Tool, m); err != nil {
		return err
	}
	if m.Config != nil {
		out.configs[m.Tool], out.beside[m.Tool] = m.Config.Files, m.Config.Beside
		// a config is the project's own lines where it extends what is placed,
		// and where nothing of the project's is built into what is placed and
		// the plugin compares the two
		if m.Extends || m.Build != nil && m.Build.Own == nil && slices.Contains(m.Provides, plugin.OpCompare) {
			out.linters[m.Tool] = m.Config.Files
		}
	}
	if m.Build != nil && m.Build.Own != nil {
		out.owns[m.Tool] = *m.Build.Own
	}
	// a build's inputs are files of the release, so where one can't be written
	// the tool is not built either
	kept := filesKept(from)
	ofKept := func(name string) bool { return kept[path.Join(presetsDir, m.Tool, name)] }
	if m.Build != nil && !slices.ContainsFunc(m.Build.Inputs, ofKept) {
		out.builds = append(out.builds, m.Tool)
	}
	// a file a release ships is not cut, so none that only a private rulebook
	// ships is placed where its texts are not
	for _, name := range m.Place {
		if ofKept(name) {
			continue
		}
		data, err := listedFile(tree, from.held, path.Join(presetsDir, m.Tool, name), "the file its plugin places for "+m.Tool+" cannot be placed")
		if err != nil {
			return err
		}
		out.files = append(out.files, project.PlaceFile{Tool: m.Tool, Name: name, Data: data})
	}
	return nil
}

// filesKept are the paths of from's release files that are not written: those a
// private rulebook lists, its pin not saying private. A path a join shares is
// written only where a rulebook whose texts may be shown lists it with the
// bytes the join took.
func filesKept(from pinnedRelease) map[string]bool {
	took := map[string]string{}
	for _, f := range from.held.List.Files {
		took[f.Path] = f.Digest
	}
	kept, shown := map[string]bool{}, map[string]bool{}
	for _, e := range releasesOf(from) {
		cut := !e.pin.marked && e.whole.Unshown().Identity.Private
		for _, f := range e.held.List.Files {
			if cut {
				kept[f.Path] = true
			} else if f.Digest == took[f.Path] {
				shown[f.Path] = true
			}
		}
	}
	for at := range shown {
		delete(kept, at)
	}
	return kept
}

// uncutRules are the rules of book bound to a tool filesKept leaves a file of
// got out of: one it places, or one built from a file of its release.
func uncutRules(tree port.Tree, got pinnedRelease, book model.Book) (map[model.RuleID]bool, error) {
	out := map[model.RuleID]bool{}
	kept := filesKept(got)
	if len(kept) == 0 {
		return out, nil
	}
	withheld := map[string]bool{}
	for _, e := range releasesOf(got) {
		tools, err := releasedTools(tree, e.held)
		if err != nil {
			return nil, err
		}
		for name, m := range tools {
			files := m.Place
			if m.Build != nil {
				files = slices.Concat(files, m.Build.Inputs)
			}
			withheld[name] = withheld[name] || slices.ContainsFunc(files, func(f string) bool { return kept[path.Join(presetsDir, m.Tool, f)] })
		}
	}
	for _, r := range book.Rules {
		if slices.ContainsFunc(r.Bindings, func(b model.Binding) bool { return withheld[b.Tool] && b.Severity != model.SeverityOff }) {
			out[r.ID] = true
		}
	}
	return out, nil
}

// placeWords are the words of a refusal to place: the line to type after it,
// and how each path and each line it quotes is said.
type placeWords struct {
	again string
	say   func(string) string
	// noFresh says the command does not take --fresh, so no refusal names it.
	noFresh bool
}

// placing is what placing files does to the project in folder, whose lock
// holds the tool files held, and the inputs it was decided from: each path a
// file is or was placed at, with what is there. A file that was changed, that
// nobody placed, or that is no plain file is refused by name, all of them in
// one refusal, with the lines that would go.
// The project's own settings from was made with are inputs too, and what was
// said of them is told when something becomes of a file.
func placing(tree port.Tree, root model.Root, folder string, from toPlace, held []model.LockFile, to placeWords) (project.Placing, []model.Input, error) {
	files := from.all()
	have, inputs, inWay, err := placedNow(tree, root, folder, files, held, from.roots)
	if err != nil {
		return project.Placing{}, nil, fmt.Errorf("the files the release places: %w", err)
	}
	out, err := project.PlaceRooted(folder, files, held, have, project.Leaving{Roots: from.roots, Off: from.off, Unused: slices.Sorted(maps.Keys(from.unused))})
	if refused, ok := errors.AsType[*project.PlaceRefused](err); ok {
		inWay = append(inWay, refused.Files...)
	} else if err != nil {
		return project.Placing{}, nil, fmt.Errorf("the files the release places: %w", err)
	}
	inWay = append(inWay, ownConfigs(tree, root, folder, from)...)
	var replaced []project.Said
	if from.fresh {
		made, said, ok, err := freshCopy(folder, from, held, have, inWay)
		if err != nil {
			return project.Placing{}, nil, err
		}
		if ok {
			out, replaced, inWay = made, said, nil
		}
	}
	if len(inWay) == 0 {
		// said over files left as they are, too: what a file leaves out doesn't
		// hang on its write
		out.Lines, out.Said = append(out.Lines, from.notes...), append(out.Said, from.said...)
		for _, said := range replaced {
			out.Lines, out.Said = append(out.Lines, said(asIs)), append(out.Said, said)
		}
		for _, in := range from.inputs {
			if !slices.Contains(inputs, in) {
				inputs = append(inputs, in)
			}
		}
		return out, inputs, nil
	}
	slices.SortFunc(inWay, func(a, b project.PlaceRefusal) int { return strings.Compare(a.Path, b.Path) })
	var why, paths []string
	fresh := ", or type it with --fresh to be asked about replacing"
	if to.noFresh {
		fresh = ""
	}
	for _, f := range inWay {
		at := saidBy("/", f.Path, to.say)
		why, paths = append(why, at+" "+f.Why+wouldGo(f, to.say, mostGone)), append(paths, at)
		if !f.Changed() {
			fresh = ""
		}
	}
	return project.Placing{}, nil, &apply.RefusedError{Reason: strings.Join(why, "; "),
		Hint: "move " + strings.Join(paths, " and ") + " away, or delete it to take the release's, then type " + to.again + fresh, Advice: true}
}

// mostGone is how many of a refused file's lines a refusal shows.
const mostGone = 10

// wouldGo says which lines of a refused file the release's file does not have,
// which placing it would lose: the first most, and how many more, or all of
// them where most is 0. A line that ends otherwise is not lost. It says nothing
// of what is no plain file.
func wouldGo(f project.PlaceRefusal, say func(string) string, most int) string {
	if f.Have == nil {
		return ""
	}
	as := func(data []byte) link.Generated {
		return link.Generated{Files: []link.PresetFile{{File: model.File{Path: f.Path, Data: data}}}}
	}
	var gone []string
	for _, c := range link.DiffPresets(as(project.OneLineEnd(f.Have)), as(project.OneLineEnd(f.Want))) {
		gone = c.Removed
	}
	if len(gone) == 0 {
		return ", and the release's file has all its lines, in another order or with more"
	}
	more := ""
	if n := len(gone) - most; most > 0 && n > 0 {
		gone, more = gone[:most], fmt.Sprintf(" and %d more", n)
	}
	shown := make([]string, 0, len(gone))
	for _, line := range gone {
		shown = append(shown, saidLine(line, say))
	}
	return ", and what it holds that would go is " + strings.Join(shown, ", ") + more
}

// placedNow reads what is at each path a file is or was placed at. A link, a
// file with a second name, a folder and a file over a release file's bound are
// answered as refused, each with why: a write would go through them, or lose
// what they hold.
func placedNow(tree port.Tree, root model.Root, folder string, files []project.PlaceFile, held []model.LockFile, roots map[string]string) (map[string][]byte, []model.Input, []project.PlaceRefusal, error) {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path())
	}
	for _, h := range held {
		if project.Placed(h.Path) || roots[h.Path] != "" {
			paths = append(paths, h.Path)
		}
	}
	slices.Sort(paths)
	have := map[string][]byte{}
	var inputs []model.Input
	var refused []project.PlaceRefusal
	for _, at := range slices.Compact(paths) {
		shown := path.Join(folder, at)
		data, there, why, err := readPlaced(tree, root, shown)
		switch {
		case err != nil:
			return nil, nil, nil, err
		case why != "":
			refused = append(refused, project.PlaceRefusal{Path: shown, Why: why})
		case !there:
			inputs = append(inputs, model.Input{Path: shown})
		default:
			have[at] = data
			inputs = append(inputs, model.Input{Path: shown, Digest: apply.DigestBytes(data)})
		}
	}
	return have, inputs, refused, nil
}

// readPlaced is what is at a placed path, and whether anything is. why is not
// "" where it is no file gragas placed, and says so.
func readPlaced(tree port.Tree, root model.Root, at string) (data []byte, there bool, why string, err error) {
	data, err = tree.ReadWithin(root, at, release.MaxFile, port.SoleName)
	switch {
	case err == nil:
		return data, true, "", nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, "", nil
	}
	if why = notPlain(tree, root, at, err); why != "" {
		return nil, true, why, nil
	}
	return nil, false, "", fmt.Errorf("%s could not be read: %w", at, err)
}

// notPlain is why what is at a placed path is no file gragas placed, "" when
// err is the read's own failure.
func notPlain(tree port.Tree, root model.Root, at string, err error) string {
	switch {
	case errors.Is(err, port.ErrOutside):
		return "is a link, or lies below one, and gragas places no file through a link"
	case errors.Is(err, port.ErrManyNames):
		return "has a second name, by a hard link, and gragas places no file through one"
	case errors.Is(err, pluginbundle.ErrOverBound):
		return "is larger than any file of a release, so gragas did not place it"
	}
	if e, serr := tree.Stat(root, at); serr == nil && e.Dir {
		return "is a folder, and gragas did not place it"
	}
	return ""
}
