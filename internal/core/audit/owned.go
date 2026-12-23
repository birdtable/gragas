package audit

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// Owned is one line of the owners file that holds: what the binding of Rule
// and Key bans is given to At, a path from the project's root, and everything
// below it where Folder. Named is At as the line writes it, and Since what is
// listed after it where the merge base gave it otherwise.
type Owned struct {
	Rule, Key, At, Named string
	Since                string
	Folder               bool
}

// OwnerRefused is one line of the owners file that holds nothing, with why. It
// is a finding where the line asks for more than the binding gives.
type OwnerRefused struct {
	Line    model.PlacedOwner
	Why     string
	Finding bool
}

// PlaceOwners reads each line of the owners file against the bindings in force
// and the tracked files. folder is the folder of the file's .gragas, "." for
// the project's root, and linked says a path or a folder above it is a
// symbolic link.
func PlaceOwners(lines []model.PlacedOwner, bindings []Binding, folder string, tracked TrackedFiles, linked func(string) bool) (held []Owned, refused []OwnerRefused) {
	for _, line := range lines {
		at := path.Join(folder, line.At)
		var place string
		inForce := false
		for _, b := range bindings {
			if b.Rule == line.Rule && b.Key == line.Key {
				inForce, place = true, max(place, b.Owner)
			}
		}
		isFile := slices.Contains(tracked.Paths, at)
		isFolder := slices.ContainsFunc(tracked.Paths, func(p string) bool { return strings.HasPrefix(p, at+"/") })
		why, finding := "", false
		switch {
		case !inForce:
			why = "no rule in force binds that key"
		case place == "":
			why = "the rulebook's binding gives its ban to no one place"
		case !tracked.Known:
			why = "the list of tracked files is not held"
		case linked(at):
			why = "a symbolic link stands at or above it, or it cannot be looked at"
		case !isFile && !isFolder:
			why = "no tracked file is at it"
		case isFolder && place != model.PlaceFolder:
			why, finding = "it is a folder, and the rulebook's binding gives its ban to one file", true
		}
		if why != "" {
			refused = append(refused, OwnerRefused{Line: line, Why: why, Finding: finding})
			continue
		}
		held = append(held, Owned{Rule: line.Rule, Key: line.Key, At: at, Named: line.At, Folder: isFolder})
	}
	return held, refused
}

// ownerOf is the line whose place that holds for b where every path of x is that place or
// lies inside it, nil where there is none. A folder holds only for a binding that
// gives a folder, though another binding of the same key may. base is the folder
// of the config.
func ownerOf(in Input, b Binding, base string, x plugin.Except) *Owned {
	for i, o := range in.Owners {
		if b.Owner != "" && (!o.Folder || b.Owner == model.PlaceFolder) && o.Rule == b.Rule && o.Key == b.Key && inside(o, base, x) {
			return &in.Owners[i]
		}
	}
	return nil
}

// inside is judged on the text of the globs, joined to the config's folder: a
// file is its own path, letter for letter, and a folder's glob starts with it
// by whole names. A . or .. part, a negation, an outside list and one glob of
// several that does not pass are never inside.
func inside(o Owned, base string, x plugin.Except) bool {
	if x.Outside != nil || len(x.Files) == 0 {
		return false
	}
	return !slices.ContainsFunc(x.Files, func(g string) bool {
		parts := strings.Split(g, "/")
		if strings.HasPrefix(g, "!") || slices.Contains(parts, ".") || slices.Contains(parts, "..") {
			return true
		}
		if base != "" {
			g = base + "/" + g
		}
		if o.Folder {
			return !strings.HasPrefix(g, o.At+"/")
		}
		return g != o.At
	})
}
