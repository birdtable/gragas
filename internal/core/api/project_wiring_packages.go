package coreapi

// The lines that run a tool on each package's own config
// (wiring.run_line_config), which follow the tool's root CI line. A line is
// said and never run.

import (
	"context"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	modelplugin "github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// packageLines is what the package lines of a project are made of.
type packageLines struct {
	// dirs are the folders of the packages below the project's
	dirs []string
	// words and places are what reads the CI files for a line they have already
	words  project.Words
	places []string
}

// packageFolders are the folders of the packages below the project at root
// under pin, as check counts them (manifestDirs): a nested project's are not
// among them. None are looked for where no tool of released gives a line for
// one.
func packageFolders(ctx context.Context, p port.Ports, root model.Root, pin model.Pin, released map[string]modelplugin.Tool, ask ProjectAsk) ([]string, error) {
	gives := func(m modelplugin.Tool) bool { return m.Wiring != nil && m.Wiring.RunLineConfig != nil }
	if !slices.ContainsFunc(slices.Collect(maps.Values(released)), gives) {
		return nil, nil
	}
	repo, err := p.Tree.FS(root)
	if err != nil {
		return nil, err
	}
	dirs, _, _, _, err := manifestDirs(ctx, p, repo, project.Loaded{Root: root, Pin: pin, PinPath: projectPinPath}, project.Names(ask.Files).Manifest, ask)
	return dirs, err
}

// holdable says that a line holds the path at as it is written, with no
// quoting: a shell reads none of it (shellReads), and a tool reads no option.
func holdable(at string) bool {
	return !strings.HasPrefix(at, "-") && !strings.ContainsFunc(at, shellReads)
}

// command is the line of m that runs its tool on the config at config, counted
// from the project's folder, and whether a line can hold that path. m gives such
// a line.
func command(m modelplugin.Tool, config string) (string, bool) {
	text, err := modelplugin.FillLine(*m.Wiring.RunLineConfig, map[string]string{"tool": m.Tool, modelplugin.HoleConfig: config})
	return text, err == nil && holdable(config)
}

// runs says whether the CI of the project in folder of repo holds the line of m
// for one of the configs of its folder dir, counted from the project's, as
// lines prints it: the run of that config.
func (k packageLines) runs(m modelplugin.Tool, repo fs.FS, folder, dir string) bool {
	if m.Wiring == nil || m.Wiring.RunLineConfig == nil {
		return false
	}
	folder = path.Join(".", folder)
	return slices.ContainsFunc(m.Config.Files, func(name string) bool {
		config := path.Join(dir, name)
		if _, err := fs.Stat(repo, path.Join(folder, config)); err != nil {
			return false
		}
		text, ok := command(m, config)
		return ok && seeCI(k.words, repo, folder, k.places, text).held != ""
	})
}

// configs are the configs of m's tool in the packages' folders, sorted by path,
// one a folder: the first name of the tool's that a line of asked asks for, or,
// where there is set, that is in the folder. A package's manifest is a config
// where it holds the tool's key.
func (k packageLines) configs(m modelplugin.Tool, files wired, asked []model.WiringLine, there bool) []string {
	if m.Config == nil {
		return nil
	}
	var out []string
	for _, dir := range k.dirs {
		for _, name := range m.Config.Files {
			if !fs.ValidPath(name) || name == "." {
				continue
			}
			at := path.Join(dir, name)
			if slices.ContainsFunc(asked, func(l model.WiringLine) bool { return l.Tool == m.Tool && l.Place.File == at }) ||
				there && k.holds(m, name, at, files) {
				out = append(out, at)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// holds says whether at, a config of the name name, is there. The package
// manager's manifest is a config only where it holds the tool's key, as check
// reads it.
func (k packageLines) holds(m modelplugin.Tool, name, at string, files wired) bool {
	if found, _ := files.look(at); !found {
		return false
	}
	if m.Locate == nil || m.Locate.Npm == nil || name != m.Locate.Npm.Manifest {
		return true
	}
	data, err := fs.ReadFile(files.repo, at)
	if err != nil {
		return false
	}
	held, err := holdsKey(data, m.Tool)
	return err == nil && held
}

// lines are the package lines of m's tool for configs, each to stand where
// like stands, and the configs a line can't hold. A line the CI has already is
// left out; where the CI can't be read it is printed.
func (k packageLines) lines(m modelplugin.Tool, configs []string, files wired, like model.WiringLine) (out []model.WiringLine, unheld []string) {
	if m.Wiring == nil || m.Wiring.RunLineConfig == nil {
		return nil, nil
	}
	repo, folder := files.repo, "."
	if files.above != nil {
		repo, folder = files.above, files.below
	}
	for _, config := range configs {
		text, ok := command(m, config)
		if !ok {
			unheld = append(unheld, modelplugin.Shown(config))
			continue
		}
		if repo != nil && seeCI(k.words, repo, folder, k.places, text).held != "" {
			continue
		}
		line := like
		line.Text = modelplugin.Shown(text)
		out = append(out, line)
	}
	return out, unheld
}

// afterRoot is w with, after each tool's root CI line, the lines for the
// packages whose config is there or is asked for by a line of w.
func (k packageLines) afterRoot(w model.ProjectWiring, released map[string]modelplugin.Tool, files wired) model.ProjectWiring {
	var out []model.WiringLine
	for _, l := range w.Lines {
		out = append(out, l)
		if l.Kind != model.WiringCI || l.Tool == "" {
			continue
		}
		m := released[l.Tool]
		more, unheld := k.lines(m, k.configs(m, files, w.Lines, true), files, l)
		out = append(out, more...)
		w.NoPackageLine = append(w.NoPackageLine, unheld...)
	}
	w.Lines = out
	return w
}

// packageAsked are the lines preset prints for packages: one beside each line
// of the answer that asks for a package's config, and no root line. notes says
// each, and each config a line can't hold.
func (r projectPlaces) packageAsked(p port.Ports, say func(string) string) (out []model.WiringLine, notes []string) {
	gives, asked := r.files.gives, r.files.asked
	if len(gives) == 0 {
		return nil, nil
	}
	files := wiredBelow(p.Tree, r.l.Root, r.l.Folder)
	k := packageLines{words: LoadCIWords(p.Assets).read, places: LoadTiers(p.Assets).table.Wired[string(model.WiringCI)]}
	for _, l := range asked {
		if dir := packageOf(gives[l.Tool], l.Place.File); dir != "" {
			k.dirs = append(k.dirs, dir)
		}
	}
	slices.Sort(k.dirs)
	k.dirs = slices.Compact(k.dirs)
	var unheld []string
	for _, tool := range slices.Sorted(maps.Keys(gives)) {
		m := gives[tool]
		like := atPlace(model.WiringLine{Kind: model.WiringCI, Tool: tool}, files.ci(), "one step of your CI")
		more, cannot := k.lines(m, k.configs(m, files, asked, false), files, like)
		out, unheld = append(out, more...), append(unheld, cannot...)
	}
	var said toPlace
	noteLines(out, &said)
	for _, of := range said.said {
		notes = append(notes, of(say))
	}
	for _, config := range unheld {
		notes = append(notes, "no line was made for "+say(config)+", whose path a line can't hold as it is written")
	}
	return out, notes
}

// packageOf is the folder of the package whose config of m's tool is the file
// at: at without the longest of the tool's config names it ends in. A name may
// be a path below a folder. "" where at is one of the project's own.
func packageOf(m modelplugin.Tool, at string) string {
	if m.Config == nil || slices.Contains(m.Config.Files, at) {
		return ""
	}
	var out string
	for _, name := range m.Config.Files {
		if dir, ok := strings.CutSuffix(at, "/"+name); ok && (out == "" || len(dir) < len(out)) {
			out = dir
		}
	}
	return out
}

// wiredBelow is the files of the project in folder below root, and of the
// repository above them.
func wiredBelow(tree port.Tree, root model.Root, folder string) wired {
	files := wiredAt(tree, root)
	if folder == "" || folder == "." || files.repo == nil {
		return files
	}
	if files.above == nil {
		files.above = files.repo
	}
	files.repo, files.below = projectFolder(files.repo, folder), path.Join(files.below, folder)
	return files
}
