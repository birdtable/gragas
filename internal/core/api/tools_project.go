package coreapi

// The tools of a project.

import (
	"context"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
)

// ToolsProject is the tools of the project around start against the release
// its lock names: each tool the release binds, the config files it reads, and
// each entry's observation, the entries no rule explains among them. Its words
// and those of its error are those the names list lets be shown.
func ToolsProject(ctx context.Context, p port.Ports, start, pinFile string, ask ProjectAsk) (model.ProjectTools, error) {
	names, err := projectNames(ctx, p.Owned, ask.NamesFile)
	if err != nil {
		return model.ProjectTools{}, err
	}
	r, err := readProject(ctx, p, start, pinFile, listedAsk{ask, names})
	if err != nil {
		return model.ProjectTools{}, maskedOut(err, names)
	}
	out := model.ProjectTools{Release: r.l.Pin.Version, Tools: []model.ProjectTool{}}
	for _, tool := range r.toolsOf() {
		out.Tools = append(out.Tools, r.toolRow(ctx, tool, ""))
	}
	return maskedTools(out, names), nil
}
