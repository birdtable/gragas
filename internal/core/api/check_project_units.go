package coreapi

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
	"github.com/birdtable/gragas/internal/port"
)

// unit is a folder of the project that has a scope of its own: the pin's
// folder, and each folder that holds a package's manifest.
type unit struct {
	dir   string
	scope project.Scope
	// files are the files of the folder that no deeper unit holds, from the
	// repository's root: nil where none were listed.
	files []string
	// root is the project's folder, which the globs of rules are counted from
	// (project.InFolder).
	root string
}

// takenUnits are projectUnits under the pin's take (underTake): what a command
// asks that judges a project by its units. check takes the two apart, for its
// merge base.
func takenUnits(ctx context.Context, p port.Ports, repo fs.FS, l project.Loaded, ask ProjectAsk, imp project.Implications) ([]unit, int, project.Nested, error) {
	units, walked, nested, err := projectUnits(ctx, p, repo, l, ask, imp)
	return underTake(units, l), walked, nested, err
}

// projectUnits are the project's units, the pin's folder first, then the
// packages in path order, each with its scope (project.ScopeOf). With no
// manifest name there is one unit, of the pin's parts and kinds. Each scope has
// what imp says its tags imply. A manifest
// that cannot be read, is refused or widens the pin is the error ScopeOf
// answers, which the caller reads as not ready, as it reads a pin it refuses.
// The packages are found among the files git tracks; with no git, or a
// history that will not open or read, by a walk of the work tree, which skips
// .git. The count is the packages that walk found, 0 when git's index was
// read: the caller says so in a row (walkedRow), since a walk counts a
// manifest git does not track. A walk that finds none found what the index
// would have, so it is 0 too. A nested project's folders are no units, and the
// last answer says which folders those projects are (project.NestedOf).
func projectUnits(ctx context.Context, p port.Ports, repo fs.FS, l project.Loaded, ask ProjectAsk, imp project.Implications) ([]unit, int, project.Nested, error) {
	names := project.Names(ask.Files)
	if names.Manifest == "" {
		return []unit{{dir: l.Folder, root: l.Folder, scope: project.ScopeFrom(l.Pin.Tags).Implying(imp)}}, 0, project.Nested{}, nil
	}
	dirs, paths, nested, walked, err := manifestDirs(ctx, p, repo, l, names.Manifest, ask)
	if err != nil {
		return nil, 0, nested, err
	}
	out := make([]unit, 0, len(dirs)+1)
	for _, dir := range append([]string{l.Folder}, dirs...) {
		s, err := scopeOf(p, ask.NamesFile, l, names, dir)
		if err != nil {
			return nil, 0, nested, fmt.Errorf("the scope of a folder could not be read: %w", err)
		}
		if len(s.Widened) > 0 {
			err := maskedRefusal(p.Owned, ask.NamesFile, &project.FileError{Finding: s.Widened[0]})
			if (project.Nested{Projects: nested.New}).Holds(dir) {
				err = fmt.Errorf("%w; the folder is no project of its own yet: its pin is new since the merge base, so %s", err, landThePin)
			}
			return nil, 0, nested, err
		}
		out = append(out, unit{dir: dir, root: l.Folder, scope: s.Implying(imp), files: []string{}})
	}
	for _, f := range paths {
		if i := deepestUnit(out, f); i >= 0 && !nested.Holds(path.Dir(f)) {
			out[i].files = append(out[i].files, f)
		}
	}
	if !walked {
		return out, 0, nested, nil
	}
	return out, len(dirs), nested, nil
}

// manifestDirs are the folders below the pin's folder, in path order, that
// hold a manifest named manifest: from the index when the history opens and
// reads, else from a walk of the work tree, and whether they came from the
// walk. A folder of a nested project is left out, and the nested projects are
// answered too, with the paths they were found among. A project whose pin the
// change adds is none (nestedSinceBase).
func manifestDirs(ctx context.Context, ports port.Ports, repo fs.FS, l project.Loaded, manifest string, ask ProjectAsk) ([]string, []string, project.Nested, bool, error) {
	paths, walked, err := repoPaths(ctx, repo, l.Root, l.Folder, ask.OpenHistory)
	if err != nil {
		return nil, nil, project.Nested{}, false, fmt.Errorf("look for the packages' manifests: %w", err)
	}
	nested, err := nestedSinceBase(ctx, ports, l, ask, project.NestedOf(ports.Tree, ports.FileNames, l, paths))
	if err != nil {
		return nil, nil, nested, false, err
	}
	if nested, err = nested.Packaged(ports.Tree, ports.FileNames, l); err != nil {
		return nil, nil, nested, false, maskedRefusal(ports.Owned, ask.NamesFile, err)
	}
	var out []string
	for _, p := range paths {
		dir, ok := strings.CutSuffix(p, "/"+manifest)
		if !ok || dir == l.Folder || l.Folder != "" && !strings.HasPrefix(dir, l.Folder+"/") || nested.Holds(dir) {
			continue
		}
		out = append(out, dir)
	}
	slices.Sort(out)
	return slices.Compact(out), paths, nested, walked, nil
}

// repoPaths are the files check looks among: those git's index holds when the
// history opens and reads, else those a walk of the work tree finds below
// folder, which skips .git, and whether they came from the walk.
func repoPaths(ctx context.Context, repo fs.FS, root model.Root, folder string, open func() (port.History, error)) ([]string, bool, error) {
	if tracked, ok := trackedPaths(ctx, root, open); ok {
		return tracked, false, nil
	}
	start := folder
	if start == "" {
		start = "."
	}
	var paths []string
	err := fs.WalkDir(repo, start, func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case !d.IsDir():
			paths = append(paths, p)
		}
		return nil
	})
	if err != nil {
		return nil, true, fmt.Errorf("walk the work tree: %w", err)
	}
	return paths, true, nil
}

// unitRows are the not-checked rows of the units: a row for each unit that
// declares no kind while a rule there turns on one, then the walk's row when the packages were found by a walk of the work tree.
// Each names what the check could not narrow or vouch for, so neither passes
// in silence.
func unitRows(sc scoped, units []unit, pinPath string, walked int) []model.NotChecked {
	var out []model.NotChecked
	for i, ids := range sc.undecided {
		if len(ids) > 0 {
			out = append(out, model.NotChecked{Msg: fmt.Sprintf("kinds: %s names no kind, so these rules are undecided: %s", unitName(units[i], pinPath), strings.Join(ids, ", "))})
		}
	}
	if walked > 0 {
		out = append(out, model.NotChecked{Msg: walkedRow(walked)})
	}
	return out
}

// nestedRows name each nested project, which was not checked here, and each
// folder whose pin makes none or is new, with why. mask hides the listed names
// in a folder and in what the reason quotes, before the reason is escaped.
func nestedRows(n project.Nested, mask func(string) string) []model.NotChecked {
	var out []model.NotChecked
	for _, dir := range n.Projects {
		row := mask(dir) + ": a project of its own, not checked here"
		if slices.Contains(n.OldForm, dir) {
			row += ": its pin has the old form, with no rulebooks member. In that folder, " + pinAnew
		}
		out = append(out, model.NotChecked{Msg: row})
	}
	for _, dir := range n.New {
		row := mask(dir) + ": its pin is new since the merge base, so the folder is checked here: " + landThePin
		if slices.Contains(n.Gained, dir) {
			row += "; the level lines of the package's pin it had do not hold here"
		}
		out = append(out, model.NotChecked{Msg: row})
	}
	for _, dir := range n.Was {
		out = append(out, model.NotChecked{Msg: mask(dir) + ": was a project of its own at the merge base and is a package of this one now, so its own rulebook no longer holds there"})
	}
	if asked := slices.Concat(n.Projects, n.Packages); n.Unasked != "" && len(asked) > 0 {
		out = append(out, model.NotChecked{Msg: "whether the pin of " + mask(strings.Join(asked, ", ")) + " is new since the merge base was not checked: " + mask(n.Unasked)})
	}
	for _, r := range n.Refused {
		r.Mask(mask)
		out = append(out, model.NotChecked{Msg: mask(r.Path) + ": " + r.Msg + "; it is no project of its own, so it is checked here"})
	}
	return out
}

// brokenPackages are the findings of the pins of n that were packages' at the
// merge base and are read as none now, which drops what each had raised.
func brokenPackages(n project.Nested, pinName string, mask func(string) string) []model.GateFinding {
	var out []model.GateFinding
	for _, r := range n.Refused {
		if !slices.Contains(n.Broke, r.Path) {
			continue
		}
		file := path.Join(r.Path, pinName)
		r.Mask(mask)
		out = append(out, gateFinding(model.GateUnreadRecord, "package "+mask(r.Path), mask(file), 0,
			"the merge base holds a package's pin here, and this one is not read, so none of its lines holds: "+r.Msg,
			"mend the pin"))
	}
	return out
}

// walkedRow says that n packages were found by a walk of the work tree, not
// from git's index, as check says of a history it cannot open: with no reason,
// which would name the host.
func walkedRow(n int) string {
	return fmt.Sprintf("packages: git's index could not be read, so %d package(s) were found by a walk of the work tree, which counts a manifest git does not track", n)
}

// globsUnread is the first followed rule (followedRule), active or on trial, whose
// scope or exemption gives a path pathglob does not read, and pathglob's
// refusal, which names the glob; "" and nil when every path reads. Such a glob would match no folder: in a
// scope that drops the rule in silence, and in an exemption it lifts nothing.
func globsUnread(b model.Book, parts []string) (string, error) {
	for _, r := range b.Rules {
		if r.Status != model.Active && r.Status != model.Trial || !followedRule(r, parts) {
			continue
		}
		var paths []string
		if r.Scope != nil {
			paths = append(paths, r.Scope.Paths...)
		}
		for _, e := range r.Exemptions {
			paths = append(paths, e.Paths...)
		}
		for _, g := range paths {
			if _, err := pathglob.Parse(g); err != nil {
				return string(r.ID), err
			}
		}
	}
	return "", nil
}

// trackedPaths are the paths of the files git's index holds, and whether the
// history could be opened and read.
func trackedPaths(ctx context.Context, root model.Root, open func() (port.History, error)) ([]string, bool) {
	if open == nil {
		return nil, false
	}
	h, err := open()
	if err != nil {
		return nil, false
	}
	entries, err := indexFiles(ctx, h, root)
	if err != nil {
		return nil, false
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.Dir {
			out = append(out, e.Path)
		}
	}
	return out, true
}

// folderGlob is the matcher check judges a folder with. No glob outside the
// grammar reaches it: bookReady refuses the book first (globsUnread).
func folderGlob(glob, dir string) bool { return project.PathGlob(glob, dir) }

// noKindFindings are one red finding for each unit that names no kind while a
// rule there depends on one, with the line that declares it.
func noKindFindings(sc scoped, units []unit, pinPath string) []model.GateFinding {
	var out []model.GateFinding
	for i, ids := range sc.undecided {
		if len(ids) > 0 {
			at := unitName(units[i], pinPath)
			out = append(out, gateFinding(model.GateTierContract, at, pinPath, 0, fmt.Sprintf("%s names no kind, and %d rule(s) depend on it", at, len(ids)), "add kind:<name> to the tags in "+pinPath+", naming a kind of the rulebook"))
		}
	}
	return out
}

// unitName is what a finding calls u: its folder, or the pin for the root.
func unitName(u unit, pinPath string) string {
	if u.dir == "" {
		return pinPath
	}
	return u.dir
}

// narrowedRows is one row for the packages whose manifest names fewer parts or
// kinds than pin, each with what it leaves out, in path order: the rules of the
// rest are not held there, and nothing else says so. mask hides the listed
// names in a folder.
func narrowedRows(pin project.Scope, units []unit, mask func(string) string) []model.NotChecked {
	var named []string
	for _, u := range units {
		if u.scope.Manifest == "" {
			continue
		}
		var out []string
		for _, side := range []struct {
			what       string
			pins, held []string
		}{{"part", pin.Parts, u.scope.Parts}, {"kind", pin.Kinds, u.scope.Kinds}} {
			left := slices.DeleteFunc(slices.Clone(side.pins), func(n string) bool { return slices.Contains(side.held, n) })
			switch {
			case len(left) == 1:
				out = append(out, side.what+" "+left[0])
			case len(left) > 1:
				out = append(out, side.what+"s "+strings.Join(left, ", "))
			}
		}
		if len(out) > 0 {
			dir := u.dir
			if dir == "" {
				dir = "."
			}
			named = append(named, mask(dir)+"/ ("+strings.Join(out, "; ")+")")
		}
	}
	if len(named) == 0 {
		return nil
	}
	return []model.NotChecked{{Msg: "packages whose manifest names less than the pin, so of the rest only the repository-wide rules are held there: " + strings.Join(named, ", ")}}
}
