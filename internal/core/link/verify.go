package link

import (
	"errors"
	"fmt"
	"slices"

	"github.com/birdtable/gragas/internal/canon"
	"github.com/birdtable/gragas/internal/model"
)

// ErrVerifyConfigTwice is a project config set that gives one tool the same
// path twice: a pair would be placed beside two files that cannot both stand.
var ErrVerifyConfigTwice = errors.New("a config path is given twice for one tool")

// VerifyConfig is a file of the project's own config set, as the project read
// it: the tool it is for, and its path and bytes.
type VerifyConfig struct {
	Tool string
	File model.File
}

// VerifyPlan is what a verify run is given to place: for each tool the
// rulebook binds, the project's config files, kept as the project has them,
// and the bound tools the project has no config file for, which run on no
// config and are named so the report can say it.
type VerifyPlan struct {
	Config   map[string][]model.File
	NoConfig []string
}

// PlanVerify plans a verify of the bundle's rules over a project: each pair is
// run beside the project's own config set, never the preset the rulebook
// generates, so the verdict is whether the rulebook's examples hold under the
// config the project really has. Files are kept in path order and a tool no
// rule binds is dropped. It is pure: it reads only its arguments, and it
// writes and runs nothing. A tool given one path twice is ErrVerifyConfigTwice.
func PlanVerify(rules []model.Rule, configs []VerifyConfig) (VerifyPlan, error) {
	bound := map[string]bool{}
	for _, r := range rules {
		for _, b := range r.Bindings {
			bound[b.Tool] = true
		}
	}
	plan := VerifyPlan{Config: map[string][]model.File{}}
	seen := map[string]bool{}
	for _, c := range configs {
		if !bound[c.Tool] {
			continue
		}
		key := c.Tool + "\x00" + c.File.Path
		if seen[key] {
			return VerifyPlan{}, fmt.Errorf("%w: %s %s", ErrVerifyConfigTwice, c.Tool, c.File.Path)
		}
		seen[key] = true
		plan.Config[c.Tool] = append(plan.Config[c.Tool], model.File{Path: c.File.Path, Data: slices.Clone(c.File.Data)})
	}
	for _, name := range canon.SortedKeys(bound) {
		files := plan.Config[name]
		if len(files) == 0 {
			plan.NoConfig = append(plan.NoConfig, name)
			continue
		}
		slices.SortFunc(files, func(a, b model.File) int {
			if a.Path < b.Path {
				return -1
			}
			if a.Path > b.Path {
				return 1
			}
			return 0
		})
	}
	return plan, nil
}
