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
	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// placeScope is every path a file is placed at below folder, as a plan's scope
// names it: one file of one tool's folder, and nothing deeper.
func placeScope(folder string) string { return path.Join(folder, ".gragas/presets/*/*") }

// placesOf is the files the release got places in a project: those the
// manifest of each of its tool plugins names in place, as the release ships
// them at presets/<tool>/<name>. A tool that extends an installed build has
// none, unless it can read them from either and the project in in has not the
// release's package. The manifest is read from the release, held to its list, and judged as
// a plugin opened here is; no module is opened, so nothing of the release runs.
// Which settings of the project's own merge into one is the manifest's too.
//
// A tool the book says is for some parts has its file placed only where parts,
// the pin's, hold one of them.
func placesOf(tree port.Tree, from pinnedRelease, parts []string, in placedProject) (toPlace, error) {
	got := from.held
	out := toPlace{unused: map[string]bool{}, merges: map[string]plugin.Merge{}, targets: map[string][]plugin.Target{}, settings: map[string]*plugin.Setting{}, packaged: map[string]string{}, configs: map[string][]string{}, beside: map[string][]string{}, tested: from.book.Identity.Tested}
	for _, e := range got.List.Files {
		steps := strings.Split(e.Path, "/")
		if len(steps) != 4 || steps[0] != folderPlugins || steps[3] != pluginbundle.ManifestFile {
			continue
		}
		m, err := releasedTool(tree, got, steps[1], steps[2])
		if err != nil {
			return toPlace{}, err
		}
		if m == nil || m.Extends && !mayPackage(*m) {
			continue
		}
		if toolUnused(from.book.ToolParts, m.Tool, parts) {
			out.unused[m.Tool] = true
			continue
		}
		if err := placeTool(tree, from, in, *m, &out); err != nil {
			return toPlace{}, err
		}
	}
	return out, nil
}

// placeTool adds to out what the manifest m says of its tool, and the files
// the release places for it.
func placeTool(tree port.Tree, from pinnedRelease, in placedProject, m plugin.Tool, out *toPlace) error {
	out.targets[m.Tool] = m.Targets
	out.settings[m.Tool] = m.Setting
	if m.Config != nil {
		out.configs[m.Tool], out.beside[m.Tool] = m.Config.Files, m.Config.Beside
	}
	if m.Merge != nil {
		out.merges[m.Tool] = *m.Merge
	}
	if m.Extends && takePackaged(tree, in, from, m, out) {
		return nil
	}
	for _, name := range m.Place {
		data, err := listedFile(tree, from.held, path.Join(presetsDir, m.Tool, name), "the file its plugin places for "+m.Tool+" cannot be placed")
		if err != nil {
			return err
		}
		out.files = append(out.files, project.PlaceFile{Tool: m.Tool, Name: name, Data: data})
	}
	return nil
}

// toolUnused says the book gives tool parts and parts holds none of them, so a
// project of parts has no use for its file and no line that wires it.
func toolUnused(toolParts map[string][]string, tool string, parts []string) bool {
	of := toolParts[tool]
	return len(of) > 0 && !slices.ContainsFunc(of, func(p string) bool { return slices.Contains(parts, p) })
}

// releasedTool is the manifest of the tool plugin the release ships at
// plugins/<tool>/<version>/, nil for a harness plugin. One that is not of that
// tool and version, that names another module than the one beside it, or that
// the engine's judge refuses, refuses the release.
func releasedTool(tree port.Tree, got release.Fetched, tool, version string) (*plugin.Tool, error) {
	at := path.Join(folderPlugins, tool, version)
	data, err := listedFile(tree, got, path.Join(at, pluginbundle.ManifestFile), "what it places cannot be read")
	if err != nil {
		return nil, err
	}
	bad := func(why string) error {
		return &release.Refused{Cause: release.PluginBad, Msg: "the plugin the release ships at " + at + " is refused: " + why}
	}
	m, err := pluginbundle.ReadManifest(tool+" "+version, data)
	if err != nil {
		return nil, bad(err.Error())
	}
	if m.Tool == nil {
		return nil, nil
	}
	if m.Tool.Tool != tool || m.Tool.Version != version {
		return nil, bad("its manifest is of " + plugin.Shown(m.Tool.Tool) + " " + plugin.Shown(m.Tool.Version))
	}
	if m.Tool.Wasm != digest.Prefix+listedDigest(got, path.Join(at, pluginbundle.ModuleFile)) {
		return nil, bad("its manifest names another module than the one beside it")
	}
	if err := plugins.Judge(*m.Tool); err != nil {
		return nil, bad(err.Error())
	}
	return m.Tool, nil
}

// placeWords are the words of a refusal to place: the line to type after it,
// and how each path and each line it quotes is said.
type placeWords struct {
	again string
	say   func(string) string
}

// placing is what placing files does to the project in folder, whose lock
// holds the tool files held, and the inputs it was decided from: each path a
// file is or was placed at, with what is there. A file that was changed, that
// nobody placed, or that is no plain file is refused by name, all of them in
// one refusal, with the lines that would go.
// The project's own settings from was made with are inputs too, and what was
// said of them is told when something becomes of a file.
func placing(tree port.Tree, root model.Root, folder string, from toPlace, held []model.LockFile, to placeWords) (project.Placing, []model.Input, error) {
	have, inputs, inWay, err := placedNow(tree, root, folder, from.files, held)
	if err != nil {
		return project.Placing{}, nil, fmt.Errorf("the files the release places: %w", err)
	}
	out, err := project.PlaceFiles(folder, from.files, held, have, slices.Sorted(maps.Keys(from.unused))...)
	if refused, ok := errors.AsType[*project.PlaceRefused](err); ok {
		inWay = append(inWay, refused.Files...)
	} else if err != nil {
		return project.Placing{}, nil, fmt.Errorf("the files the release places: %w", err)
	}
	if len(inWay) == 0 {
		if len(out.Lines) > 0 || len(from.packaged) > 0 {
			out.Lines, out.Said = append(out.Lines, from.notes...), append(out.Said, from.said...)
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
	for _, f := range inWay {
		at := saidBy("/", f.Path, to.say)
		why, paths = append(why, at+" "+f.Why+wouldGo(f, to.say)), append(paths, at)
	}
	return project.Placing{}, nil, &apply.RefusedError{Reason: strings.Join(why, "; "),
		Hint: "move " + strings.Join(paths, " and ") + " away, or delete it to take the release's, then type " + to.again, Advice: true}
}

// mostGone is how many of a refused file's lines a refusal shows.
const mostGone = 10

// wouldGo says which lines of a refused file the release's file does not have,
// which placing it would lose: the first mostGone, and how many more. A line
// that ends otherwise is not lost. It says nothing of what is no plain file.
func wouldGo(f project.PlaceRefusal, say func(string) string) string {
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
	if n := len(gone) - mostGone; n > 0 {
		gone, more = gone[:mostGone], fmt.Sprintf(" and %d more", n)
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
func placedNow(tree port.Tree, root model.Root, folder string, files []project.PlaceFile, held []model.LockFile) (map[string][]byte, []model.Input, []project.PlaceRefusal, error) {
	var paths []string
	for _, f := range files {
		paths = append(paths, f.Path())
	}
	for _, h := range held {
		if project.Placed(h.Path) {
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
