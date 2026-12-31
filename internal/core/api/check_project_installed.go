package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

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

// theLock is who holds the digests of the files check reads.
const theLock = "the lock"

// installedChecks holds the files the project has installed to its lock, one
// file at a time (spec S14): the tool files the lock lists, from the pin's
// folder, and each file of the release in each installed build of it. A build
// is looked for where the tools' plugins say one lies (installedCopies), and
// every copy a monorepo installed is held to the one lock. A copy whose own
// manifest gives another version than the lock's is an upgrade owed
// (movedBuild), and its files are not held: they are another release's. A file
// whose digest is not the lock's, that is gone, that is over release.MaxFile, or
// that a link leads out of the project is a finding; a file the lock does not
// name is not looked for, since a package manager adds and drops files of its
// own. No tree is hashed.
//
// A tool whose plugin locates a build and builds nothing reads its release from
// that build, so a project with a lock and no installed build is one finding of
// its own, which names those tools: a pass never hides that no file was held, and
// heldInstall says whether it fails the run. A
// tool whose plugin builds is held by its placed file, with no build installed
// too; where its CI line runs a file of that build the finding names it as well,
// and unread, the tools whose rules lost their files by it, does not. With no
// The builds of each further rulebook of a pin of several are held the same
// way, to its own entry of the lock (heldFurther). With no
// lock there is nothing to hold a file to, and a run given no plugins, or whose
// plugins cannot be opened, does not know where a build lies, and says so in a
// row that names no tool: the tools' own rows say what their rules lost by it.
// Where a CI line runs a file of the build either is a finding besides
// (notHeldRuns). Nothing is written and nothing is fetched.
func installedChecks(l project.Loaded, units []unit, by installedRead) (found []model.GateFinding, rows []model.NotChecked, unread []string, lost string) {
	tree, held := by.release.tree, by.lock
	version := held.ReleaseVersion() // "" with no lock
	if version == "" {
		return nil, nil, nil, ""
	}
	// the lock's tool files are the ones gragas placed, the one at the root too
	out := heldFiles(tree, l.Root, l.Folder, held.Tools, theLock, project.PlacedEntry)
	further, furtherRows := heldFurther(tree, l.Root, units, by.further)
	out, rows = append(out, further...), furtherRows
	if by.err != nil {
		why := "the installed build was not held to the lock: " + by.err.Error()
		if errors.Is(by.err, errNoPlugins) {
			// a run given no plugins at all: no folder of the project was opened
			return out, append(rows, model.NotChecked{Msg: why}), nil, ""
		}
		return out, append(rows, model.NotChecked{Msg: why}), nil, why
	}
	copies, refused := installedCopies(tree, l.Root, units, by.locates)
	out = append(out, refused...)
	var ofLock []string
	for _, c := range copies {
		if f, moved := movedBuild(tree, c, version); moved {
			out = append(out, f)
			continue
		}
		ofLock = append(ofLock, c.at)
		out = append(out, heldInstalled(tree, l.Root, c.at, held.First().Files, theLock)...)
	}
	if len(copies) > 0 || len(refused) > 0 {
		return out, append(rows, placeUnnamed(held, ofLock)...), nil, ""
	}
	var named []string
	for _, l := range by.locates {
		unread = append(unread, l.read...)
		named = append(named, l.runs...)
	}
	slices.Sort(unread)
	named = append(named, unread...)
	slices.Sort(named)
	if len(named) > 0 {
		fix := "install the project's packages where a package manager installs the release"
		if len(unread) == 0 {
			fix += "; a project that installs none has nothing to mend"
		}
		out = append(out, gateFinding(model.GateNoBuildInstalled, "release "+version, by.at, 0,
			"no installed build of release "+version+" was found for "+strings.Join(named, ", ")+", so no installed file was held to the lock",
			fix))
	}
	return out, rows, unread, ""
}

// heldFurther holds the installed builds of each rulebook of further, found as
// the first's are, to the files its own entry of the lock holds. No tool reads
// a later rulebook's build, so one that is not installed is no finding.
func heldFurther(tree port.Tree, root model.Root, units []unit, further []installedRead) (out []model.GateFinding, rows []model.NotChecked) {
	for _, by := range further {
		if by.err != nil {
			// with no plugins at all the first rulebook's row says it
			if !errors.Is(by.err, errNoPlugins) {
				rows = append(rows, model.NotChecked{Msg: "the installed build of the rulebook " + by.rulebook + " was not held to the lock: " + by.err.Error()})
			}
			continue
		}
		copies, refused := installedCopies(tree, root, units, by.locates)
		out = append(out, refused...)
		for _, c := range copies {
			if f, moved := movedBuild(tree, c, by.lock.ReleaseVersion()); moved {
				out = append(out, f)
				continue
			}
			out = append(out, heldInstalled(tree, root, c.at, by.lock.First().Files, theLock)...)
		}
	}
	return out, rows
}

// heldInstalled is a finding for each file that is not, below the folder dir of
// root, the file its digest names, in the order given, by naming who holds the
// digests: the lock, or the release an upgrade moves to. Each is read by any of
// its names, and through a link that stays inside root, as a package manager
// lays files out: how a file came to its place decides nothing, its bytes do.
// A file gragas placed is in the project's repository, and a checkout may give
// it other line ends, which are no change of it (project.AsPlaced). A path that
// holds a login is hidden in the key and the message; the place stays the file's
// own, which a later check finds it by (placedCheck.named), and MaskedProject
// hides it.
func heldInstalled(tree port.Tree, root model.Root, dir string, files []model.LockFile, by string) []model.GateFinding {
	return heldFiles(tree, root, dir, files, by, project.Placed)
}

// heldFiles is heldInstalled where placed says which paths gragas placed.
func heldFiles(tree port.Tree, root model.Root, dir string, files []model.LockFile, by string, placed func(string) bool) []model.GateFinding {
	var out []model.GateFinding
	for _, f := range files {
		at := path.Join(dir, f.Path)
		key, said := f.Path, copyPath(at)
		if said != at {
			key = said
		}
		why, what, fix := "", "the installed file ", installedFix
		if placed(f.Path) {
			what, fix = "the placed file ", takeRelease
		}
		data, err := tree.ReadWithin(root, at, release.MaxFile, port.LinkedName)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			why = "is gone, and " + by + " holds " + f.Digest + " for it"
			if placed(f.Path) {
				fix = placeAgain
			}
		case errors.Is(err, port.ErrOutside):
			why = "is reached by a link that leads out of the project, so it was not read"
		case errors.Is(err, pluginbundle.ErrOverBound):
			why = fmt.Sprintf("is over the %d bytes a release's file holds at most", int64(release.MaxFile))
		case err != nil:
			why = "could not be read"
		default:
			got := digest.Prefixed(data)
			if asPlaced := placed(f.Path) && project.AsPlaced(data, f.Digest); got != f.Digest && !asPlaced {
				why = "has the digest " + got + ", and " + by + " holds " + f.Digest
			}
		}
		if why != "" {
			out = append(out, gateFinding(model.GateInstalledFileDiffers, "file "+key, at, 0, what+said+" "+why, fix))
		}
	}
	return out
}

// errNoPlugins is a run that was given no plugins to ask.
var errNoPlugins = errors.New("this run holds no plugin, so where one lies is not known")

// movedBuild is the finding of a copy installed at another version than locked,
// the lock's: the package manager moved it, and no upgrade was accepted, or one
// was and the copy was not installed since. A copy whose manifest gives no
// version that can be read is not one: its files are held to the lock, the
// manifest among them where the lock names it.
func movedBuild(tree port.Tree, c installedCopy, locked string) (model.GateFinding, bool) {
	version, err := plugins.BuildVersion(tree, c.dir, c.name, c.npm)
	if err != nil || version == locked {
		return model.GateFinding{}, false
	}
	fix := "accept the upgrade plan to release " + version + ", or install release " + locked + " again"
	if model.VersionOrdered(version) && model.VersionOrdered(locked) && model.CompareVersions(version, locked) < 0 {
		fix = "install release " + locked + ", which the lock holds"
	}
	return gateFinding(model.GateUpgradeOwed, "package "+c.name, path.Join(c.at, c.npm.Manifest), 0,
		"the installed build is at "+version+", the lock at "+locked+": the files of "+c.at+" were not held to the lock, which holds another release's", fix), true
}

// installLocate is where a tool's plugin says a project's installed build of the
// release lies: the package name, below resolveFrom, with the manifest npm
// names in it.
type installLocate struct {
	name, resolveFrom string
	npm               plugin.LocateNpm
	// read are the tools that read the release there: their plugins name this
	// place and build nothing. runs are those that build, and whose run line
	// starts a file of it.
	read, runs []string
}

// installedCopy is one installed build: its folder at, relative to the
// project's root, opened at dir.
type installedCopy struct {
	installLocate
	at  string
	dir model.Root
}

// installLocates are the places the chosen plugins (chosenPlugins) name, each
// once, in the order of the tools' names. A plugin that locates no package, as
// one of a Go tool, names none, and neither does one whose locate finds no
// package's name in the release: a release that is no package is installed by no
// package manager. Each plugin is closed once its manifest is read, and no call
// is made to it. A release's manifest that is not the one its list holds is an
// error (releaseAt.read), never a release that is no package.
func installLocates(ctx context.Context, rulebook releaseAt, by AuditPlugins, tested *model.Tested) (out []installLocate, opened map[string]plugin.Tool, err error) {
	if by.Root == "" {
		return nil, nil, errNoPlugins
	}
	chosen, err := chosenPlugins(ctx, by.Plugins, by.Root, tested)
	if err != nil {
		return nil, nil, err
	}
	opened = map[string]plugin.Tool{}
	for tool, pl := range chosen {
		opened[tool] = pl.Manifest()
	}
	if err := closePresetPlugins(chosen); err != nil {
		return nil, nil, err
	}
	for _, tool := range slices.Sorted(maps.Keys(opened)) {
		m := opened[tool]
		if m.Locate == nil || m.Locate.Npm == nil || m.ResolveFrom == nil {
			continue
		}
		name, err := rulebook.packageName(*m.Locate.Npm)
		if _, changed := errors.AsType[*release.Refused](err); changed {
			return nil, nil, err
		}
		if err != nil {
			continue
		}
		at := slices.IndexFunc(out, func(l installLocate) bool {
			return l.name == name && l.resolveFrom == *m.ResolveFrom && l.npm == *m.Locate.Npm
		})
		if at < 0 {
			at = len(out)
			out = append(out, installLocate{name: name, resolveFrom: *m.ResolveFrom, npm: *m.Locate.Npm})
		}
		switch {
		case m.Build == nil:
			out[at].read = append(out[at].read, tool)
		case takesTable(m):
			out[at].runs = append(out[at].runs, tool)
		}
	}
	return out, opened, nil
}

// installedCopies are the installed builds of the project: for each unit and
// each place of locates, the nearest one from the unit's folder up to root, as a
// package manager places a build in the package or above it. One folder is one
// copy, however many units or links lead to it. A place whose nearest one does
// not open, as a folder a link leads out of the project, is a finding, once, for
// its files cannot be held to the lock.
func installedCopies(tree port.Tree, root model.Root, units []unit, locates []installLocate) ([]installedCopy, []model.GateFinding) {
	var out []installedCopy
	var refused []model.GateFinding
	seen := map[string]bool{} // each copy by its root, each refused place by its path
	for _, u := range units {
		for _, l := range locates {
			c, err := nearestBuild(tree, root, dirOrDot(u.dir), l)
			switch {
			case errors.Is(err, fs.ErrNotExist):
			case err != nil:
				if seen[c.at] {
					continue
				}
				seen[c.at] = true
				why := "could not be opened as a folder"
				if errors.Is(err, port.ErrOutside) {
					why = "is reached by a link that leads out of the project"
				}
				refused = append(refused, gateFinding(model.GateInstalledFileDiffers, "package "+l.name, c.at, 0,
					"the installed build "+c.at+" "+why+", so its files were not held to the lock", installedFix))
			case !seen[string(c.dir)]:
				seen[string(c.dir)] = true
				out = append(out, c)
			}
		}
	}
	return out, refused
}

// nearestBuild is the build at the place l in the folder from, relative to root,
// or in the nearest folder above it that has one there, root itself the last.
// Its error matches fs.ErrNotExist where none has one; any other is of the place
// the copy it answers names, and nothing above that place is asked.
func nearestBuild(tree port.Tree, root model.Root, from string, l installLocate) (installedCopy, error) {
	for {
		below := path.Join(from, l.resolveFrom)
		dir, err := plugins.OpenBuild(tree, root, below, l.name)
		c := installedCopy{l, path.Join(below, l.name), dir}
		if err == nil {
			return c, nil
		}
		if !errors.Is(err, fs.ErrNotExist) || from == "." {
			return c, fmt.Errorf("open the installed build %s: %w", c.at, err)
		}
		from = path.Dir(from)
	}
}
