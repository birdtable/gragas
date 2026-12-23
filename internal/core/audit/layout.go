package audit

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pathglob"
)

// KeyLayout is the key of the gragas preset whose value is a rule's file sets.
const KeyLayout = "layout"

// The bounds of a file set: a project's file is read by check, so what it can
// make check do is bounded before anything is matched. A glob with few ** parts
// bounds how often its match goes back over a path.
const (
	MaxFolderSets  = 200
	maxSetNames    = 100
	maxGlobBytes   = 200
	maxAnyFolders  = 3
	maxSetFindings = 20
)

// ErrFileSet is what a refusal of a file set matches.
var ErrFileSet = errors.New("the file set is refused")

// JudgedSet is why the set cannot be held to, or nil.
func JudgedSet(s model.FolderSet) error {
	if len(s.In) > maxGlobBytes {
		return fmt.Errorf("%w: \"in\" is over %d bytes", ErrFileSet, maxGlobBytes)
	}
	if _, err := pathglob.Parse(s.In); err != nil {
		// the parser quotes the glob, which can hold a login
		return fmt.Errorf("%w: \"in\" is no glob of folders", ErrFileSet)
	}
	parts := strings.Split(s.In, "/")
	// a glob that climbs or starts at a root would name a folder outside
	if slices.Contains(parts, "..") || slices.Contains(parts, ".") {
		return fmt.Errorf("%w: \"in\" reaches outside the folder", ErrFileSet)
	}
	if n := len(parts) - len(slices.DeleteFunc(slices.Clone(parts), func(p string) bool { return p == "**" })); n > maxAnyFolders {
		return fmt.Errorf("%w: \"in\" has ** more than %d times", ErrFileSet, maxAnyFolders)
	}
	if len(s.Holds) == 0 || len(s.Holds) > maxSetNames {
		return fmt.Errorf("%w: \"holds\" takes 1 to %d names", ErrFileSet, maxSetNames)
	}
	if slices.ContainsFunc(s.Holds, func(n string) bool { return !onePart(n) }) {
		return fmt.Errorf("%w: a name of \"holds\" is not one part of a path", ErrFileSet)
	}
	return nil
}

// Unlogged is s as a word of a file set may be said: a word with a colon before
// an @ reads as a login and is not shown.
func Unlogged(s string) string {
	if _, after, ok := strings.Cut(s, ":"); ok && strings.Contains(after, "@") {
		return "(not shown: it reads as a login)"
	}
	return s
}

// onePart is whether n names one file or folder directly in a folder.
func onePart(n string) bool {
	return n != "" && n != "." && n != ".." && !strings.ContainsAny(n, `/\`) && !strings.ContainsFunc(n, unicode.IsControl)
}

// Standing are the paths a set is judged by. Files are tracked and stand in the
// folder. Unsure are tracked and not seen there, as in a sparse checkout, so a
// folder that holds one, or lies in one, is not judged. A submodule is a name
// of its parent, and as a folder is not looked into, so not judged.
type Standing struct {
	Files, Unsure, Submodules []string
}

// SetResult is one set judged: how many folders its glob matched, how many of
// them could not be judged, the findings, and how many more were left out.
type SetResult struct {
	Folders, Unjudged int
	Findings          []Finding
	LeftOut           int
}

// CheckFolders judges each set alone, so that no set adds a name to what
// another's Only allows. The results stand in the order of sets; show is how a
// name is said in a finding. Every set is one JudgedSet passed.
func CheckFolders(sets []model.FolderSet, t Standing, show func(string) string) ([]SetResult, error) {
	if len(sets) > MaxFolderSets {
		return nil, fmt.Errorf("%w: more than %d sets", ErrFileSet, MaxFolderSets)
	}
	// a submodule is a name of its parent
	held := folders(slices.Concat(t.Files, t.Submodules))
	// a folder of unsure files alone, or a submodule, is still a folder the
	// glob may match
	for f := range folders(t.Unsure) {
		if _, ok := held[f]; !ok {
			held[f] = nil
		}
	}
	for _, p := range t.Submodules {
		held[p] = nil
	}
	paths := make([]string, 0, len(held))
	for f := range held {
		paths = append(paths, f)
	}
	slices.Sort(paths)
	// the folders that are or hold an unsure file, worked out once for all sets
	unsure := folders(t.Unsure)
	out := make([]SetResult, len(sets))
	for i, s := range sets {
		g, err := pathglob.Parse(s.In)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrFileSet, err)
		}
		for _, f := range paths {
			if !g.Match(f) {
				continue
			}
			out[i].Folders++
			if _, ok := unsure[f]; ok || inSubmodule(t, f) {
				out[i].Unjudged++
				continue
			}
			out[i].judge(s, f, held[f], show)
		}
	}
	return out, nil
}

// judge adds the findings of the folder f, which holds the names has.
func (r *SetResult) judge(s model.FolderSet, f string, has map[string]bool, show func(string) string) {
	add := func(file, missing string) {
		if len(r.Findings) == maxSetFindings {
			r.LeftOut++
			return
		}
		r.Findings = append(r.Findings, Finding{Rule: s.Rule, Tool: Program, Key: KeyLayout, File: file, Missing: missing})
	}
	at := f
	if at == "" {
		at = "."
	}
	for _, n := range s.Holds {
		if !has[n] {
			add(at, "the folder lacks "+show(n))
		}
	}
	if !s.Only {
		return
	}
	names := make([]string, 0, len(has))
	for n := range has {
		if !slices.Contains(s.Holds, n) {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		add(path.Join(f, n), show(n)+" is not in the folder's set")
	}
}

// folders are the folders files stand in, the root as "", each with the names
// directly in it.
func folders(files []string) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, p := range files {
		for p != "" {
			dir, name := path.Split(p)
			dir = strings.TrimSuffix(dir, "/")
			seen := out[dir] != nil
			if !seen {
				out[dir] = map[string]bool{}
			}
			out[dir][name] = true
			if seen {
				break
			}
			p = dir
		}
	}
	return out
}

// inSubmodule is whether the folder f is a submodule or lies in one.
func inSubmodule(t Standing, f string) bool {
	return slices.ContainsFunc(t.Submodules, func(s string) bool { return under(f, s) })
}

// under is whether p is the folder dir or lies below it.
func under(p, dir string) bool {
	return dir == "" || p == dir || strings.HasPrefix(p, dir+"/")
}
