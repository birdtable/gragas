package coreapi

import (
	"errors"
	"io/fs"
	"path"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// configFolder is the folder file is the config of: what is before the longest of
// names that ends it.
func configFolder(file string, names []string) string {
	held := ""
	longest := 0
	for _, n := range names {
		if len(n) > longest && (file == n || strings.HasSuffix(file, "/"+n)) {
			held, longest = strings.TrimSuffix(file, n), len(n)
		}
	}
	if held = strings.TrimSuffix(held, "/"); held == "" {
		return "."
	}
	return held
}

// otherCase is why which config tool reads is not known: a path below unit or
// a folder above it, as far as top, that is one of want in another letter case
// at any of its steps. A folder that cannot be listed is said too.
func otherCase(repo fs.FS, unit, top, tool string, want []string) string {
	for dir := path.Join(".", unit); ; dir = path.Dir(dir) {
		for _, w := range want {
			found, unlisted := inAnyCase(repo, dir, strings.Split(w, "/"))
			if unlisted != "" {
				return "the folder " + unlisted + " cannot be listed, so which config " + tool + " reads is not known"
			}
			for _, at := range found {
				if at != path.Join(dir, w) {
					return at + " differs from " + w + " by case alone, and a disk that folds case gives it to " + tool
				}
			}
		}
		if dir == top || dir == "." {
			return ""
		}
	}
}

// inAnyCase is each path below dir that a disk folding case gives for the path
// of steps, and the first folder on the way that cannot be listed.
func inAnyCase(repo fs.FS, dir string, steps []string) (found []string, unlisted string) {
	listed, err := fs.ReadDir(repo, dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, dir
	}
	for _, e := range listed {
		if !model.SameName(e.Name(), steps[0]) {
			continue
		}
		at := path.Join(dir, e.Name())
		if len(steps) == 1 {
			found = append(found, at)
			continue
		}
		// a file on the way holds nothing
		if info, err := fs.Stat(repo, at); err == nil && !info.IsDir() {
			continue
		}
		below, not := inAnyCase(repo, at, steps[1:])
		if not != "" {
			return nil, not
		}
		found = append(found, below...)
	}
	return found, ""
}
