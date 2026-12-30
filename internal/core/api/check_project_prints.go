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

// prints fills req with what tool prints of the project's own files and of the
// built files, where the manifest needs built-results. The first is sent empty
// where the plan printed nothing. A compare with no print of the built files
// would hold the project's lines to nothing, so that is an error.
func (c *placedCheck) prints(ctx context.Context, tool string, needs []string, req *plugin.CompareRequest) error {
	if !slices.Contains(needs, plugin.FeatureBuiltResults) {
		return nil
	}
	own, err := c.printed(ctx, tool, req.Own)
	if err != nil {
		return fmt.Errorf("%s did not print the project's own files: %w", tool, err)
	}
	built, err := c.printed(ctx, tool, req.Built)
	if err != nil {
		return fmt.Errorf("%s did not print the placed files: %w", tool, err)
	}
	if len(built) == 0 {
		return errors.New("the plan of " + tool + " printed nothing of the placed files")
	}
	req.Results, req.BuiltResults = own, built
	return nil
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
