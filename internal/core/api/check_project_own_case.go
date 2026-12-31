package coreapi

// A config's name in another letter case: which spellings a tool reads, and
// which file of a folder's listing the disk takes a spelling for.

import (
	"errors"
	"github.com/birdtable/gragas/internal/canon"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// spellings are names, config names of tool, and after each the spellings its
// manifest's code_configs gives that differ from it in letter case only, which
// the tool reads too. No other name of code_configs is a config of the tool.
func (p toPlace) spellings(tool string, names []string) []string {
	var out []string
	for _, name := range names {
		out = append(out, name)
		base := path.Base(name)
		for _, other := range p.manifests[tool].CodeConfigs {
			if other != base && model.SameName(other, base) {
				out = append(out, path.Join(path.Dir(name), other))
			}
		}
	}
	return out
}

// entryFor is the index in entries, the listing of dir, of what the disk takes
// name for: name itself or, on a disk that folds letter case, the entry that
// differs from it in case only. It is -1 for none.
func (c *placedCheck) entryFor(dir string, entries []fs.DirEntry, name string) int {
	if i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name }); i >= 0 {
		return i
	}
	i := slices.IndexFunc(entries, func(e fs.DirEntry) bool { return model.SameName(e.Name(), name) })
	if i < 0 || !c.opens(path.Join(dir, name)) {
		return -1
	}
	return i
}

// opens says whether the disk has something at the path at. A refusal that is
// not of a missing path is something there.
func (c *placedCheck) opens(at string) bool {
	_, err := c.tree.Stat(c.l.Root, at)
	return !errors.Is(err, fs.ErrNotExist)
}

// diskNames are names, paths below dir, as the disk has them, each once: two
// spellings the disk takes for one file are one. With no view of the tree they
// are as written.
func (c *placedCheck) diskNames(dir string, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	repo, err := c.tree.FS(c.l.Root)
	if err != nil {
		return names
	}
	var out []string
	for _, name := range names {
		if got := c.diskName(repo, dir, name); !slices.Contains(out, got) {
			out = append(out, got)
		}
	}
	return out
}

// diskName is name, a path below dir, as the disk has it, each step by its
// folder's own listing, and name's own step where the listing gives no other.
func (c *placedCheck) diskName(repo fs.FS, dir, name string) string {
	at, steps := path.Join(".", dir), strings.Split(name, "/")
	for i, step := range steps {
		entries, err := fs.ReadDir(repo, at)
		if err != nil {
			break
		}
		found := c.entryFor(at, entries, step)
		if found < 0 {
			break
		}
		steps[i] = entries[found].Name()
		at = path.Join(at, steps[i])
	}
	return strings.Join(steps, "/")
}

// nearFolder is the folder the tracked file at is the config of, by the longest
// of names that ends it, in the letter case the disk takes for it, and whether
// one does.
func (c *placedCheck) nearFolder(at string, names []string) (string, bool) {
	held, longest := "", 0
	for _, name := range names {
		cut := len(at) - len(name)
		if len(name) <= longest || cut < 0 || cut > 0 && at[cut-1] != '/' || !model.SameName(at[cut:], name) {
			continue
		}
		if at[cut:] != name && !c.opens(at[:cut]+name) {
			continue
		}
		held, longest = at[:cut], len(name)
	}
	return path.Join(".", held), longest > 0
}

// canonText is v as canonical JSON, so that equal values have one text, and ""
// for a null or no value.
func canonText(v canon.Value) string {
	switch v.(type) {
	case nil, canon.Null:
		return ""
	}
	b, err := canon.Encode(v, canon.Canonical)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// inFolders says where a rule is missing. The project's own folder has an empty
// name: alone it is not said.
func inFolders(folders []string, show func(string) string) string {
	if len(folders) == 0 || len(folders) == 1 && folders[0] == "" {
		return ""
	}
	named := make([]string, len(folders))
	for i, f := range folders {
		if named[i] = f; f == "" {
			named[i] = "the root"
		}
	}
	return " in " + show(strings.Join(named, ", "))
}
