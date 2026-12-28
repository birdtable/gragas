package coreapi

import (
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// unitSigns are the parts the release's signs show among one unit's own tracked
// files, each with the first file that shows it. unread says what could not be
// listed or read, where something could not, which is not "no sign".
type unitSigns struct {
	unread string
	parts  map[string]string
}

// seenFor is got, its reason kept in first where it is the first one met.
func seenFor(got unitSigns, first *string) unitSigns {
	if *first == "" {
		*first = got.unread
	}
	return got
}

// manifestReader answers the dependencies of the manifest at p.
type manifestReader func(p string) ([]project.Dependency, error)

func readManifests(deps port.Dependencies, root model.Root) manifestReader {
	return func(p string) ([]project.Dependency, error) {
		if deps == nil {
			return nil, errors.New("no reader of manifests is held")
		}
		got, err := project.Gather(deps, root, []string{p}, nil)
		if err != nil {
			return nil, fmt.Errorf("look for a part's sign: %w", err)
		}
		return got.Dependencies, nil
	}
}

// look adds to u what the file at p shows.
func (u *unitSigns) look(signs []model.Sign, p string, read manifestReader) {
	deps, err := read(p)
	if err != nil && u.unread == "" {
		u.unread = "the manifest " + p + " could not be read: " + err.Error()
	}
	// the name alone too, so a sign counts in any folder of the unit
	for _, s := range project.Seen(signs, []string{p, path.Base(p)}, deps) {
		if u.parts[s.Tag] == "" {
			u.parts[s.Tag] = p
		}
	}
}

// signsOf looks in each unit once, when asked. A file is of the deepest unit
// above it, and of none under a nested project.
func signsOf(signs []model.Sign, tracked func() audit.TrackedFiles, units []unit, nested []string, read manifestReader) func(int) unitSigns {
	seen := map[int]unitSigns{}
	signs = project.SignsIn(signs, model.PartDimension)
	return func(i int) unitSigns {
		if got, ok := seen[i]; ok {
			return got
		}
		files := tracked()
		got := unitSigns{parts: map[string]string{}}
		if !files.Known {
			got.unread = "the project's files could not be listed"
		}
		for _, p := range files.Paths {
			if unitOf(units, p) != i || slices.ContainsFunc(nested, func(d string) bool { return inFolder(p, d) }) {
				continue
			}
			got.look(signs, p, read)
		}
		seen[i] = got
		return got
	}
}

func inFolder(p, dir string) bool {
	return dir == "" || dir == "." || strings.HasPrefix(p, dir+"/")
}

// unitOf is the unit of the file at p: the one with the longest folder above it.
func unitOf(units []unit, p string) int {
	at := -1
	for i, u := range units {
		if inFolder(p, u.dir) && (at < 0 || len(u.dir) > len(units[at].dir)) {
			at = i
		}
	}
	return at
}

// noSign says the unit shows none of parts: the look came to its end, the
// release has a sign for each of them, and none was seen. A part that was seen
// is added to said, of the unit's folder dir.
func noSign(signs []model.Sign, got unitSigns, dir string, parts []string, said map[string]bool) bool {
	if dir == "" || dir == "." {
		dir = "the project's root"
	}
	none := got.unread == ""
	for _, part := range parts {
		if !slices.ContainsFunc(signs, func(s model.Sign) bool { return s.Dimension == model.PartDimension && s.Tag == part }) {
			none = false
		}
		if file := got.parts[part]; file != "" {
			said[part+": seen in "+file+", and the parts of "+dir+" don't name it, so its tools are asked for as before"] = true
			none = false
		}
	}
	return none
}
