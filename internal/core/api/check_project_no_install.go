package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// absent is what a check makes of a place where nothing of the release is
// installed, the one answer for both places it can meet that in: a release that
// is not in the releases cache (uncheckedFor), and a project with no installed
// build (heldInstall). owed says the project should have one there. With
// NeedInstall it fails the run; without, it is said first and fails nothing.
// What is there and is not the release is never absent: it fails either way.
func (a ProjectAsk) absent(owed bool) (fails, said bool) { return owed && a.NeedInstall, owed }

// nothingThere says err is a project's release that the releases cache does not
// hold, with nothing at the place of the installed package. It is not that
// where the package is there and was not taken or its source did not confirm
// it, where the pin was bumped past the lock (an upgrade is owed), or where the
// cache could not be read.
func nothingThere(err error) bool {
	nr, ok := errors.AsType[*project.NotReady](err)
	if !ok || nr.Next != project.FetchLine || !errors.Is(err, port.ErrNotFetched) {
		return false
	}
	if left, ok := errors.AsType[*packageLeft](err); ok {
		return errors.Is(left.why, errNotThere)
	}
	_, asked := errors.AsType[*unconfirmed](err)
	return !asked
}

// uncheckedFor is the check of l whose release err says could not be read: one
// listed finding and no rule checked, where nothing is installed and the run
// does not need it, and err in every other case. A project whose CI files call
// gragas check without --ci, or may, is not ready: that CI would pass with no
// rule checked. Whether this run is that CI is never asked.
func uncheckedFor(p port.Ports, l project.Loaded, ask ProjectAsk, err error) (model.ProjectCheck, error) {
	fails, said := ask.absent(nothingThere(err))
	if !said {
		return model.ProjectCheck{}, projectNotReady(err)
	}
	names, _, unread := readBookNames(p.Owned, ask.NamesFile)
	if unread != nil {
		return model.ProjectCheck{}, maskErr(names, unread)
	}
	// notChecked ends the check not ready, saying first that no rule was checked
	notChecked := func(why string) (model.ProjectCheck, error) {
		stop := &project.NotReady{Why: "no rule was checked: " + err.Error() + why, Err: err, Next: project.FetchLine}
		return model.ProjectCheck{}, projectNotReady(maskErr(names, stop))
	}
	if fails {
		return notChecked("")
	}
	if why := passesUnchecked(p, l, ask); why != "" {
		return notChecked("; " + why)
	}
	f := gateFinding(model.GateNoBuildInstalled, "release "+l.Pin.Version, l.PinPath, 0, err.Error(), "")
	f.Advisory = true
	return model.ProjectCheck{
		Findings: []model.GateFinding{f}, Exempt: []string{}, NotChecked: []model.NotChecked{}, Names: names,
		NotInstalled: &model.NotInstalled{Said: "no rule was checked: the release the lock names is not on this machine", NoRule: true, Next: project.FetchLine},
	}, nil
}

// passesUnchecked is why a CI of l could pass with no rule checked, by the CI
// files the wiring check reads (seeCI): one calls gragas check without --ci, or
// whether one does cannot be said. It is empty where every file was read and
// none does, and where there is none; a tier table that names no place to look
// in leaves it unknown.
func passesUnchecked(p port.Ports, l project.Loaded, ask ProjectAsk) string {
	repo, err := p.Tree.FS(l.Root)
	if err != nil {
		return "the project's CI files cannot be read: " + err.Error()
	}
	places := ask.Tiers.table.Wired[string(model.WiringCI)]
	seen := seeCI(ask.Readers.Words.read, repo, l.Folder, places, checkInCI)
	if len(places) == 0 {
		seen.unjudged = []string{firstSaid(ask.Tiers.Refused, "this gragas holds no tier table that names the CI files")}
	}
	switch {
	case len(seen.plain) > 0:
		return "gragas check runs without --ci at " + strings.Join(calledAt(seen.plain), " and ") + ", and would pass there with nothing installed: write " + checkInCI + " for every such line, since only the first of each file is named"
	case len(seen.unjudged) > 0:
		return "whether the project's CI runs gragas check without --ci is not known: " + strings.Join(seen.unjudged, "; ") + "; the line to run there is " + checkInCI
	default:
		return ""
	}
}

// calledAt are the calls of plain, each as file:line.
func calledAt(plain []model.WiringPlain) []string {
	out := make([]string, 0, len(plain))
	for _, p := range plain {
		out = append(out, p.File+":"+strconv.Itoa(p.Line))
	}
	return out
}

// heldInstall settles the findings of out that say no build, or no package, is
// installed: each fails the run or is listed, as absent says. The project
// should have a build where its lock names the place of a package, or where a
// binding in play is of a tool that reads the release from one (unread) or whose
// run line starts a file of one in CI (starts). A tool with nothing on is asked
// for no such line, so it owes no build where gragas could tell that no CI file
// starts one (ciTools.startsNone). A project that installs none has nothing to
// mend, and nothing is said of it first. With no such finding nothing is asked:
// starts may read every file git tracks.
func heldInstall(ask ProjectAsk, l project.Loaded, inPlay []audit.Binding, unread []string, starts func(tool string) bool, out model.ProjectCheck) model.ProjectCheck {
	if !slices.ContainsFunc(out.Findings, nothingInstalled) {
		return out
	}
	owed := slices.ContainsFunc(project.Rulebooks(l.Root, l.Pin, l.Records.Lock), func(at model.ProjectRelease) bool { return at.Package != "" })
	for _, tool := range unread {
		owed = owed || countOf(inPlay, tool) > 0
	}
	owed = owed || slices.ContainsFunc(toolsInPlay(inPlay), starts)
	fails, said := ask.absent(owed)
	for i, f := range out.Findings {
		if !nothingInstalled(f) {
			continue
		}
		out.Findings[i].Advisory = !fails
		if said {
			out.NotInstalled = &model.NotInstalled{Said: "no installed build was held to the lock: the project's packages are not installed"}
		}
	}
	return out
}

// nothingInstalled is whether f says that no build, or no package, is there.
func nothingInstalled(f model.GateFinding) bool {
	return f.Kind == model.GateNoBuildInstalled || f.Kind == model.GatePackageNotThere
}

// startsNone says that tool, whose run line starts a file of the installed
// release, needs no copy there: gragas counted nothing of it on (off, which holds
// no refused build and no plugin that did not open), no CI file starts the line
// of any manifest of it, those by ships and the one opened, and no file of the
// project may name the file that line starts or its package (mayName). Where
// gragas cannot tell, a line it cannot fill among them, the copy is needed: a step
// after this check would start one that nothing held to the lock.
func (c ciTools) startsNone(in wiredProject, by installedRead, tool string, tracked func() audit.TrackedFiles) bool {
	if !c.off[tool] {
		return false
	}
	shipped, _ := by.release.manifestsOf(tool) // with one refused nothing was placed, and off is empty
	var names []lineNames
	for _, m := range append(shipped, by.opened[tool]) {
		if !takesTable(m) {
			continue
		}
		command, _ := commandInCI(tool, m, c.words, asIs)
		line := c.lineOf(in, m, command)
		if line.Start == "" || !seePlaces(in, in.ask.Tiers.table.Wired[string(model.WiringCI)], line).nowhere() {
			return false
		}
		published, err := c.words.Package(*m.Locate.Npm) // a line that is filled has one
		if err != nil {
			return false
		}
		names = append(names, lineNames{start: line.Start, published: published})
	}
	return !mayName(in.repo, tracked(), by.at, names)
}

// lineNames is what a call of a run line's file is known by: the file it starts
// and the name its package is published under.
type lineNames struct{ start, published string }

// in says that text holds the last name of the file, or names the package.
func (n lineNames) in(text string) bool {
	return strings.Contains(text, path.Base(n.start)) || namesPackage(text, n.published)
}

// namesPackage says that text names the package published, whole or by a path to
// it: a call by a glob, by the folder or with no ending holds no file's name. A
// path may stop at the scope, before a change of folder, or be written with \, so
// the scope is looked for, and passed over only where it is the start of another
// scope or another package of it follows.
func namesPackage(text, published string) bool {
	const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-_.~"
	scope, own, scoped := strings.Cut(published, "/")
	if !scoped {
		return strings.Contains(text, published)
	}
	return slices.ContainsFunc(strings.Split(text, scope)[1:], func(after string) bool {
		inside := strings.TrimLeft(after, `/\`)
		next := inside[:len(inside)-len(strings.TrimLeft(inside, letters))]
		return strings.HasPrefix(next, own) || strings.HasPrefix(own, next) // a glob may stand after a part of the name
	})
}

// mayName says that a file git tracks holds one of names as text (lineNames.in),
// or that gragas cannot tell. The calls it follows are not all there are: a
// program, a hook manager or another repository's action starts a file by a call
// that only that program's own files hold. So each name is looked for in every
// file, whatever the file is, the workflows too, for a path may be shorter after
// a change of folder. lock is not looked in: it lists the release's files. gragas
// cannot tell without the list, with a submodule, whose files it does not hold,
// and with a file it cannot read whole, a link among them. A call that holds
// neither name is not seen: one put together as it runs, a loop or a glob over
// all of node_modules, or a program of the package that has another name.
func mayName(repo fs.FS, tracked audit.TrackedFiles, lock string, names []lineNames) bool {
	if !tracked.Known || len(tracked.Submodules) > 0 {
		return true
	}
	return slices.ContainsFunc(tracked.Paths, func(file string) bool {
		if file == lock {
			return false
		}
		text, err := readCapped(repo, file)
		return err != nil || slices.ContainsFunc(names, func(n lineNames) bool { return n.in(text) })
	})
}
