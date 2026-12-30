package coreapi

// What a tool prints of the files a compare is handed, for a plugin that needs
// built-results: its own plan, for config, run over them as any read of a
// config is run.

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model/plugin"
)

// maxPrints is the most prints one side of a compare request is handed.
const maxPrints = 48

// builtPrints is what tool prints of the placed files. A compare with no print
// of them would hold the project's lines to nothing, so that is an error.
func (c *placedCheck) builtPrints(ctx context.Context, tool string, built []plugin.File) ([]plugin.Result, error) {
	out, err := c.printed(ctx, tool, built)
	if err != nil {
		return nil, fmt.Errorf("%s did not print the placed files: %w", tool, err)
	}
	if len(out) == 0 {
		return nil, errors.New("the plan of " + tool + " printed nothing of the placed files")
	}
	return out, nil
}

// ownPrints is what tool prints of the project's own files, empty where the
// plan printed nothing.
func (c *placedCheck) ownPrints(ctx context.Context, tool string, own []plugin.File) ([]plugin.Result, error) {
	out, err := c.printed(ctx, tool, own)
	if err != nil {
		return nil, fmt.Errorf("%s did not print the project's own files: %w", tool, err)
	}
	return out, nil
}

// printed is what the plan of tool's plugin printed for files. A read takes the
// files that lie in or below one folder, so files is read a folder at a time,
// the upper folders first.
func (c *placedCheck) printed(ctx context.Context, tool string, files []plugin.File) ([]plugin.Result, error) {
	out := []plugin.Result{}
	for _, configs := range byFolder(files) {
		a := c.ask.Plugins
		var ran []plugin.Result
		a.printed = &ran
		call, _, why := a.entries(c.from.tested, sourcesOf(c.ask.Readers.Rows))(tool)
		if why != "" {
			return nil, errors.New(why)
		}
		if _, err := call(ctx, plugin.PlanRequest{Config: configs, Have: []plugin.Result{}, For: plugin.ForConfig}); err != nil {
			return nil, err
		}
		if out = append(out, ran...); len(out) > maxPrints {
			return nil, fmt.Errorf("the plan of %s printed more than %d results", tool, maxPrints)
		}
	}
	return out, nil
}

// byFolder parts files into the configs of one read each: a file, then every
// other that lies in its folder or below, taken from the upper folders down.
func byFolder(files []plugin.File) [][]plugin.Config {
	depth := func(at string) int {
		if path.Dir(at) == "." {
			return 0
		}
		return strings.Count(at, "/")
	}
	files = slices.Clone(files)
	slices.SortStableFunc(files, func(a, b plugin.File) int { return depth(a.Path) - depth(b.Path) })
	var out [][]plugin.Config
next:
	for _, f := range files {
		c := plugin.Config{Path: f.Path, Data: &f.Data}
		for i, read := range out {
			if dir := path.Dir(read[0].Path); dir == "." || strings.HasPrefix(f.Path, dir+"/") {
				out[i] = append(read, c)
				continue next
			}
		}
		out = append(out, []plugin.Config{c})
	}
	return out
}
