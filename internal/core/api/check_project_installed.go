package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"

	"github.com/birdtable/gragas/internal/core/plugins"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// installedFix is what mends an installed file that is not the lock's.
const installedFix = "install the release the lock holds again, and change no installed file by hand"

// installedChecks holds the files the project has installed to its lock, one
// file at a time (spec S14): the tool files the lock lists, from the pin's
// folder, and each file of the release in each installed build of it. A build
// is looked for where the tools' plugins say one lies (installedCopies). A
// file whose digest is not the lock's, that is gone, that is over
// release.MaxFile, or that a link leads out of the project is a finding; a file
// the lock does not name is not looked for, since a package manager adds and
// drops files of its own. No tree is hashed.
//
// A project with a lock and no installed build is one finding of its own, so a
// pass never hides that no file was held. With no lock there is nothing to hold
// a file to, and nothing is said. A run given no plugins, or whose plugins
// cannot be opened, does not know where a build lies, and says so in a row that
// names no tool: the tools' own rows say what their rules lost by it.
// Nothing is written and nothing is fetched.
func installedChecks(ctx context.Context, tree port.Tree, l project.Loaded, units []unit, ask ProjectAsk, tested *model.Tested) ([]model.GateFinding, []model.NotChecked) {
	held := l.Records.Lock
	version := held.ReleaseVersion() // "" with no lock
	if version == "" {
		return nil, nil
	}
	out := heldInstalled(tree, l.Root, l.Folder, held.Tools)
	locates, err := installLocates(ctx, tree, l.Rulebook, ask.Plugins, tested)
	if err != nil {
		return out, []model.NotChecked{{Msg: "the installed build was not held to the lock: " + err.Error()}}
	}
	copies, refused := installedCopies(tree, l.Root, units, locates)
	out = append(out, refused...)
	for _, c := range copies {
		out = append(out, heldInstalled(tree, l.Root, c, held.Files)...)
	}
	if len(copies) == 0 && len(refused) == 0 {
		out = append(out, gateFinding(model.GateNoBuildInstalled, "release "+version, path.Join(l.Folder, ask.Files.Lock), 0,
			"no installed build of release "+version+" was found, so no installed file was held to the lock",
			"install the project's packages where a package manager installs the release; a project that installs none has nothing to mend"))
	}
	return out, nil
}

// heldInstalled is a finding for each file that is not, below the folder dir of
// root, the file its digest names, in the order given. Each is read by any of
// its names, and through a link that stays inside root, as a package manager
// lays files out: how a file came to its place decides nothing, its bytes do.
func heldInstalled(tree port.Tree, root model.Root, dir string, files []model.LockFile) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range files {
		at := path.Join(dir, f.Path)
		why := ""
		data, err := tree.ReadWithin(root, at, release.MaxFile, port.LinkedName)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			why = "is gone, and the lock holds " + f.Digest + " for it"
		case errors.Is(err, port.ErrOutside):
			why = "is reached by a link that leads out of the project, so it was not read"
		case errors.Is(err, pluginbundle.ErrOverBound):
			why = fmt.Sprintf("is over the %d bytes a release's file holds at most", int64(release.MaxFile))
		case err != nil:
			why = "could not be read"
		default:
			if got := digest.Prefixed(data); got != f.Digest {
				why = "has the digest " + got + ", and the lock holds " + f.Digest
			}
		}
		if why != "" {
			out = append(out, gateFinding(model.GateInstalledFileDiffers, "file "+f.Path, at, 0, "the installed file "+at+" "+why, installedFix))
		}
	}
	return out
}

// errNoPlugins is a run that was given no plugins to ask.
var errNoPlugins = errors.New("this run holds no plugin, so where one lies is not known")

// installLocate is where a tool's plugin says a project's installed build of the
// release lies: the package name, below resolveFrom.
type installLocate struct {
	name, resolveFrom string
}

// installLocates are the places the chosen plugins (chosenPlugins) name, each
// once, in the order of the tools' names. A plugin that locates no package, as
// one of a Go tool, names none, and neither does one whose locate finds no
// package's name in the release: a release that is no package is installed by no
// package manager. Each plugin is closed once its manifest is read, and no call
// is made to it.
func installLocates(ctx context.Context, tree port.Tree, rulebook model.Root, by AuditPlugins, tested *model.Tested) ([]installLocate, error) {
	if by.Root == "" {
		return nil, errNoPlugins
	}
	chosen, err := chosenPlugins(ctx, by.Plugins, by.Root, tested)
	if err != nil {
		return nil, err
	}
	var manifests []plugin.Tool
	for _, tool := range slices.Sorted(maps.Keys(chosen)) {
		manifests = append(manifests, chosen[tool].Manifest())
	}
	if err := closePresetPlugins(chosen); err != nil {
		return nil, err
	}
	var out []installLocate
	for _, m := range manifests {
		if m.Locate == nil || m.Locate.Npm == nil || m.ResolveFrom == nil {
			continue
		}
		name, err := plugins.PackageName(tree, rulebook, *m.Locate.Npm)
		if err != nil {
			continue
		}
		if at := (installLocate{name, *m.ResolveFrom}); !slices.Contains(out, at) {
			out = append(out, at)
		}
	}
	return out, nil
}

// installedCopies are the folders, relative to root, that hold an installed
// build: each place of locates below each unit's folder, one folder once
// however many links lead to it. A place with nothing at it is passed over. One
// that is there and does not open, as a folder a link leads out of the project,
// is a finding, for its files cannot be held to the lock.
func installedCopies(tree port.Tree, root model.Root, units []unit, locates []installLocate) ([]string, []model.GateFinding) {
	var out []string
	var refused []model.GateFinding
	seen := map[model.Root]bool{}
	for _, u := range units {
		for _, l := range locates {
			below := path.Join(u.dir, l.resolveFrom)
			at := path.Join(below, l.name)
			dir, err := plugins.OpenBuild(tree, root, below, l.name)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				why := "could not be opened as a folder"
				if errors.Is(err, port.ErrOutside) {
					why = "is reached by a link that leads out of the project"
				}
				refused = append(refused, gateFinding(model.GateInstalledFileDiffers, "package "+l.name, at, 0,
					"the installed build "+at+" "+why+", so its files were not held to the lock", installedFix))
			case !seen[dir]:
				seen[dir] = true
				out = append(out, at)
			}
		}
	}
	return out, refused
}
