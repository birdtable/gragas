package project

import (
	"io/fs"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// OwnersFormat is the owners file's own version.
const OwnersFormat = 1

const (
	// maxOwnerFile is the longest owners file read, in bytes.
	maxOwnerFile = 1 << 20
	// maxOwnerLines is how many owners a file names at most.
	maxOwnerLines = 200
)

// ParseOwners reads a project's owners file: the one place each line gives a
// binding's ban to. A refusal names a line by its number alone.
func ParseOwners(file string, data []byte) (model.ProjectOwners, error) {
	var out model.ProjectOwners
	members, err := readFile(file, "the owners file", OwnersFormat, data, &out)
	if err != nil {
		return model.ProjectOwners{}, err
	}
	c := &faults{file: file}
	switch {
	case members["owners"] == nil:
		c.fail("", "has no owners: write it")
	case len(out.Owners) > maxOwnerLines:
		c.fail("", "names %d owners, and at most %d are read", len(out.Owners), maxOwnerLines)
	default:
		c.owners(out.Owners)
	}
	if c.err != nil {
		return model.ProjectOwners{}, c.err
	}
	out.Owners = some(out.Owners)
	return out, nil
}

func (c *faults) owners(lines []model.PlacedOwner) {
	seen := map[[2]string]int{}
	for i, o := range lines {
		what := named("owner", "", i)
		c.str(what, "rule", o.Rule)
		c.str(what, "key", o.Key)
		c.str(what, "at", o.At)
		if !onePath(o.At) {
			c.fail(what, "at names no one path: write a file or a folder of the project, relative to the folder of .gragas, with none of * ? [ ] { } and not the project itself")
		}
		if first, has := seen[[2]string{o.Rule, o.Key}]; has {
			c.fail(what, "names the rule and key of owner %d: one line each", first)
		}
		seen[[2]string{o.Rule, o.Key}] = i + 1
	}
}

// onePath says at is one literal path inside the project, and not the project
// itself.
func onePath(at string) bool {
	return fs.ValidPath(at) && at != "." && !strings.ContainsAny(at, `*?[]{}\:`)
}
