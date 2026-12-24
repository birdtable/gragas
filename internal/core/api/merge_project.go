package coreapi

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// notMergedError is a project's own settings file that its tool's plugin did
// not merge: it refused a setting, or answered that there is nothing to merge.
type notMergedError struct {
	why string
	err error // the plugin's own refusal, nil for none
}

func (e *notMergedError) Error() string { return e.why }

// Unwrap is the plugin's refusal.
func (e *notMergedError) Unwrap() error { return e.err }

// MergeProjectFile asks pl to merge data, the project's own settings file at
// name, into preset, the files the manifest's place names, and answers the
// text of the merged file and what the plugin said of it. The project's file is
// sent at the path of the file it merges into. A setting the plugin cannot
// take, and an answer of not merged, is an error naming the project's file. An
// answer must hold the merged file once, and any other file of the preset as it
// was handed over: a plugin that answers more than the merge is not followed.
func MergeProjectFile(ctx context.Context, pl port.Plugin, name string, data []byte, preset []plugin.File) (string, []string, error) {
	m := pl.Manifest()
	if m.Merge == nil {
		return "", nil, &notMergedError{why: name + " cannot be merged: the plugin of " + m.Tool + " merges no file of a project's"}
	}
	if len(preset) == 0 && !m.Extends {
		return "", nil, &notMergedError{why: name + " was not merged: there is no preset of " + m.Tool + " to merge it into, and without one the book's rules are lost"}
	}
	vr, err := model.ParseRange(m.ToolVersions)
	if err != nil {
		return "", nil, fmt.Errorf("%s: the manifest's tool_versions is not a range: %w", m.Tool, err)
	}
	if vr.Lower.Version == "" {
		return "", nil, fmt.Errorf("%s: the manifest's tool_versions %q has no lower bound, so no version is named to merge for", m.Tool, m.ToolVersions)
	}
	out, err := pl.Merge(ctx, plugin.MergeRequest{ToolVersion: vr.Lower.Version, Preset: preset,
		Project: []plugin.File{{Path: m.Merge.File, Data: bytesOfFile(data)}}})
	var refused *plugin.CallError
	switch {
	case errors.As(err, &refused) && refused.Code == plugin.CodeRefused:
		return "", nil, &notMergedError{why: name + " holds a setting that cannot be merged into " + m.Merge.File + ": " + refused.Error(), err: err}
	case err != nil:
		return "", nil, fmt.Errorf("%s could not merge %s: %w", m.Tool, name, err)
	case !out.Merged:
		return "", nil, &notMergedError{why: name + " was not merged into " + m.Merge.File + ": the plugin of " + m.Tool + " answered that it has nothing to merge"}
	}
	text, err := mergedText(out.Files, preset, m.Merge.File)
	if err != nil {
		return "", nil, fmt.Errorf("%s could not merge %s: %w", m.Tool, name, err)
	}
	return text, out.Notes, nil
}

// mergedText is the text of the file at name in a plugin's answer, held to the
// preset it was handed.
func mergedText(files []plugin.MergedFile, preset []plugin.File, name string) (string, error) {
	text, found := "", false
	for i, f := range files {
		bad := func(field, why string) error {
			return &plugin.AnswerError{Path: "/files/" + strconv.Itoa(i) + "/" + field, Why: why}
		}
		at := slices.IndexFunc(preset, func(p plugin.File) bool { return p.Path == f.Path })
		switch {
		case at < 0:
			return "", bad("path", "is no file of the preset it was handed")
		case f.Path == name && found:
			return "", bad("path", "is the merged file a second time")
		case f.Path == name:
			text, found = f.Text, true
		case preset[at].Data.Text == nil || *preset[at].Data.Text != f.Text:
			return "", bad("text", "is another file of the preset, changed, and the project's settings merge into "+name+" alone")
		}
	}
	if !found {
		return "", &plugin.AnswerError{Path: "/files", Why: "holds no " + name + ", the file the project's settings merge into"}
	}
	return text, nil
}
