package gate

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

var fuzzFunc = regexp.MustCompile(`(?m)^func (Fuzz\w+)\(`)

// FuzzTargets is tests.generated.1 over a tree: every fuzz target of a test
// file has a folder of checked-in seeds at testdata/fuzz/<name> beside it
// with at least one seed in it. It returns the targets it found and what is
// wrong with them.
func FuzzTargets(fsys fs.FS) (found, problems []string) {
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && p != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || d.Name() == "node_modules") {
			return fs.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, "_test.go") {
			return nil
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		for _, m := range fuzzFunc.FindAllStringSubmatch(string(data), -1) {
			found = append(found, path.Dir(p)+"."+m[1])
			wrong, err := seedless(fsys, path.Dir(p), m[1])
			if err != nil {
				return err
			}
			problems = append(problems, wrong...)
		}
		return nil
	})
	if err != nil {
		problems = append(problems, err.Error())
	}
	return found, problems
}

// seedless is what is wrong with the seeds of the target name of the folder
// dir: nothing when there is one.
func seedless(fsys fs.FS, dir, name string) ([]string, error) {
	seeds, err := fs.ReadDir(fsys, path.Join(dir, "testdata", "fuzz", name))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: the seeds of %s: %w", dir, name, err)
	}
	if len(seeds) == 0 {
		return []string{dir + ": " + name + " has no checked-in seeds in testdata/fuzz/" + name}, nil
	}
	return nil, nil
}
