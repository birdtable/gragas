package coreapi

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// MergeProjectFile asks pl to merge the project's own settings file of tool,
// below folder, into preset, the files of the manifest's place. The project's
// file is sent at the path of the file it merges into, and none is sent where
// the project keeps none. A plugin that merges nothing answers not merged. A
// setting the plugin cannot take is refused naming the project's file, and so
// is an answer of not merged when that file was sent.
func MergeProjectFile(ctx context.Context, tree port.Tree, root model.Root, folder string, pl port.Plugin, preset []plugin.File) (plugin.MergeResponse, error) {
	var none plugin.MergeResponse
	m := pl.Manifest()
	if m.Merge == nil {
		return none, nil
	}
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil {
		return none, fmt.Errorf("%s: the manifest's tool_versions is not a range: %w", m.Tool, err)
	}
	if vr.Lower.Version == "" {
		return none, fmt.Errorf("%s: the manifest's tool_versions %q has no lower bound, so no version is named to merge for", m.Tool, m.ToolVersions)
	}
	req := plugin.MergeRequest{ToolVersion: vr.Lower.Version, Preset: preset}
	name := path.Join(folder, ".gragas", presetsDir, m.Tool, m.Merge.Project)
	data, err := tree.ReadWithin(root, name, project.MaxToolFile, port.SoleName)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return none, fmt.Errorf("read %s: %w", name, err)
	default:
		req.Project = []plugin.File{{Path: m.Merge.File, Data: bytesOfFile(data)}}
	}
	out, err := pl.Merge(ctx, req)
	var refused *plugin.CallError
	switch {
	case errors.As(err, &refused) && refused.Code == plugin.CodeRefused:
		return none, fmt.Errorf("%w: %s holds a setting that cannot be merged into %s: %w", ErrNotReady, name, m.Merge.File, err)
	case err != nil:
		return none, fmt.Errorf("%s could not merge %s: %w", m.Tool, name, err)
	case req.Project != nil && !out.Merged:
		return none, fmt.Errorf("%w: %s was not merged into %s: %s answered that it has nothing to merge", ErrNotReady, name, m.Merge.File, m.Tool)
	}
	for i, f := range out.Files {
		if !slices.ContainsFunc(preset, func(p plugin.File) bool { return p.Path == f.Path }) {
			return none, &plugin.AnswerError{Path: "/files/" + strconv.Itoa(i) + "/path", Why: "is no file of the preset it was handed"}
		}
	}
	return out, nil
}
