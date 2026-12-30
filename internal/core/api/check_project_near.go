package coreapi

import (
	"context"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// mostNear is how many folders of one tool nearConfigs names before it counts
// the rest.
const mostNear = 20

// nearConfigs names, in one row a tool, the folders below the project that are
// no package's and hold a tracked config of a placed tool: check reads none
// there, and a tool that reads the nearest config can have a rule off in it.
// The row says the step, a manifest in the folder. It names no tool, so it
// moves neither the end word nor the exit, and each must rule of the tool is
// named and counted not judged.
func (c *placedCheck) nearConfigs(ctx context.Context) {
	read := map[string]bool{path.Join(".", c.l.Folder): true}
	for _, u := range c.units {
		read[path.Join(".", u.dir)] = true
	}
	own := path.Join(c.l.Folder, ".gragas") + "/"
	show := maskedShown(c.names)
	nested := project.Nested{Projects: c.out.Nested}
	found := map[string][]string{}
	for _, at := range trackedFiles(ctx, c.l.Root, c.ask.OpenHistory).Paths {
		below := c.l.Folder == "" || strings.HasPrefix(at, c.l.Folder+"/")
		if !below || strings.HasPrefix(at, own) || nested.Holds(strings.TrimPrefix(at, c.l.Folder+"/")) {
			continue
		}
		for _, tool := range c.from.tools() {
			if held, ok := c.nearFolder(at, c.from.spellings(tool, c.nearNames(tool))); ok && !read[held] && !slices.Contains(found[tool], held) {
				found[tool] = append(found[tool], held)
			}
		}
	}
	for _, tool := range c.from.tools() {
		folders := found[tool]
		if len(folders) == 0 {
			continue
		}
		named := make([]string, min(len(folders), mostNear))
		for i := range named {
			named[i] = show(folders[i])
		}
		in := strings.Join(named, ", ")
		if n := len(folders) - len(named); n > 0 {
			in += " and " + model.Plural(n, "more folder")
		}
		c.counted(tool, fmt.Sprintf("configs of %s were not read in %s: check reads them at the root and in the packages' folders. To have one read, add %s in its folder, with the parts of that folder, and git add it", tool, in, c.ask.Files.Manifest))
	}
}

// nearNames is the names tool's configs go by: the release's, and those its
// readers give their entries.
func (c *placedCheck) nearNames(tool string) []string {
	names := slices.Clone(c.from.configs[tool])
	for _, r := range c.ask.Readers.Rows {
		if r.Tool == tool && r.Kind == "entries" {
			names = append(names, r.Files...)
		}
	}
	return names
}
