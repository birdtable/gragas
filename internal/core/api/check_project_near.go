package coreapi

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/project"
)

// nearConfigs names each tracked config of a placed tool in a folder below the
// project that is no package's: check reads none there, and a tool that reads
// the nearest config can have a rule off in it. The row names no tool, so it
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
	for _, at := range trackedFiles(ctx, c.l.Root, c.ask.OpenHistory).Paths {
		below := c.l.Folder == "" || strings.HasPrefix(at, c.l.Folder+"/")
		if !below || strings.HasPrefix(at, own) || nested.Holds(strings.TrimPrefix(at, c.l.Folder+"/")) {
			continue
		}
		for _, tool := range c.from.tools() {
			names := slices.Clone(c.from.configs[tool])
			for _, r := range c.ask.Readers.Rows {
				if r.Tool == tool && r.Kind == "entries" {
					names = append(names, r.Files...)
				}
			}
			if held := configFolder(at, names); slices.ContainsFunc(names, func(n string) bool { return at == path.Join(held, n) }) && !read[held] {
				c.counted(tool, show(at)+" was not read: check reads a config of "+tool+" at the root and in the packages' folders")
			}
		}
	}
}
