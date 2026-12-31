package coreapi

// The rows and findings a project check says about its units.

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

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
	said, of := "manifest", "the pin"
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
			if u.scope.Pinned {
				said, of = "manifest or pin", "the root's pin"
			}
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
	return []model.NotChecked{{Msg: "packages whose " + said + " names less than " + of + ", so of the rest only the repository-wide rules are held there: " + strings.Join(named, ", ")}}
}
