package trust

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	gotrust "github.com/birdtable/go-files/trust"
)

// Apart is a folder a caller keeps its temp folder apart from, by the name a
// refusal gives it.
type Apart struct {
	// Name is what the folder is, as "the releases cache".
	Name string
	// Dir is where it is. One that is "" is left out.
	Dir string
	// why is said of the folder in a refusal, and missing is the step for one
	// that is not there, "" for the step of any folder.
	why, missing string
}

// WorkTree is the work tree at dir, the one folder where a head can commit a
// file the tools read.
func WorkTree(dir string) Apart {
	return Apart{Name: "the work tree", Dir: dir, why: ", where a head can commit a file the tools read", missing: "run in a folder that exists"}
}

// String is the folder as a refusal names it.
func (a Apart) String() string { return a.Name + " " + Quote(a.Dir) }

// theirs is apart as a refusal and the trust walk take it: none with no Dir,
// each Dir absolute and clean, and each checked to be there before anything is
// made. A folder named twice is held once.
func theirs(apart []Apart) ([]Apart, error) {
	var out []Apart
	for _, a := range apart {
		if a.Dir == "" {
			continue
		}
		abs, err := filepath.Abs(a.Dir)
		if err != nil {
			return nil, fmt.Errorf("abs: %w", err)
		}
		a.Dir = abs
		if _, err := os.Stat(abs); err != nil {
			fix := a.missing
			if fix == "" {
				fix = "make sure that " + a.String() + " is there and that this account can read it"
			}
			return nil, &Unsafe{Observed: a.String() + " cannot be checked: " + err.Error(), Fix: []string{fix}}
		}
		if !slices.Contains(out, a) {
			out = append(out, a)
		}
	}
	return out, nil
}

// dirs is the Dir of each of apart, for Who.Apart.
func dirs(apart []Apart) []string {
	var out []string
	for _, a := range apart {
		out = append(out, a.Dir)
	}
	return out
}

// refusal is err of appdirs.Temp, asked with the folders of apart, in the words
// of the temp folder: one that is, lies inside or holds a folder of apart as an
// *Unsafe that names that folder (met), with the one step that ends it, a temp
// folder outside them all, whether go-files's walk refused it by Who.Apart (an
// *Unsafe matching ErrInside, which carries no fix of its own) or its last check
// did; go-files's other refusals of the walk as an *Unsafe with its fix line;
// and any other error as it is. holds is met's.
func refusal(err error, apart []Apart, holds func(Apart) bool) error {
	if errors.Is(err, gotrust.ErrInside) {
		seen, why := met(err, apart, holds), ""
		if len(seen) == 1 {
			why = seen[0].why
		}
		return &Unsafe{Observed: "the temp folder is, or is inside, or holds, " + listed(seen, "or") + why + ": " + err.Error(),
			Fix: []string{"set the temp folder (TMPDIR, or TMP on Windows) to a folder outside " + listed(apart, "and")}}
	}
	if u, ok := errors.AsType[*gotrust.Unsafe](err); ok {
		return temp().unsafe("", u, err)
	}
	return err
}

// met is the folder of apart that err, which matches ErrInside, is about: the
// one that is the same file as the name the walk stopped at, or, where no name
// is in err, as the walk passed and the temp folder holds one, the first that
// holds answers true for. Where neither tells, it is all of apart. holds is
// never asked after the walk refused: it makes the temp folder, and that would
// be inside a folder it is to stay out of.
func met(err error, apart []Apart, holds func(Apart) bool) []Apart {
	if u, ok := errors.AsType[*gotrust.Unsafe](err); ok {
		at, serr := os.Stat(u.Path)
		holds = func(a Apart) bool {
			is, err := os.Stat(a.Dir)
			return serr == nil && err == nil && os.SameFile(at, is)
		}
	}
	if i := slices.IndexFunc(apart, holds); i >= 0 {
		return apart[i : i+1]
	}
	return apart
}

// listed is each of apart by its name, the last after word.
func listed(apart []Apart, word string) string {
	names := make([]string, len(apart))
	for i, a := range apart {
		names[i] = a.String()
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	last := len(names) - 1
	return strings.Join(names[:last], ", ") + " " + word + " " + names[last]
}
