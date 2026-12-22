package coreapi_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// shippedPreset is the preset's one file, as place names it.
func shippedPreset() []plugin.File {
	text := "{}\n"
	return []plugin.File{{Path: "golangci.json", Data: plugin.Bytes{Text: &text}}}
}

// merging is a project holding files and a plugin that merges project.json into
// golangci.json and answers what answer does.
func merging(t *testing.T, files map[string]string, answer func(plugin.MergeRequest) (plugin.MergeResponse, error)) (plugin.MergeResponse, *plugin.MergeRequest, error) {
	t.Helper()
	w, l := projectOf(t, goRules(rule("go.errors.1", "active", "task", "lint")), files, "go")
	p := servedBy(w.World, l.Root, "golangci-plugin", "1.0.0", "golangci-lint")
	p.Facts.Merge = &plugin.Merge{Project: "project.json", File: "golangci.json"}
	var sent *plugin.MergeRequest
	p.OnMerge = func(in plugin.MergeRequest) (plugin.MergeResponse, error) {
		sent = &in
		return answer(in)
	}
	pl, err := w.Ports().Plugins.Open(context.Background(), string(l.Root), model.PluginRef{Name: "golangci-plugin", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := coreapi.MergeProjectFile(context.Background(), w.Ports().Tree, l.Root, l.Folder, pl, shippedPreset())
	return got, sent, err
}

// textBytes is s as the wire holds a file's text.
func textBytes(s string) plugin.Bytes { return plugin.Bytes{Text: &s} }

const ownSettings = ".gragas/presets/golangci-lint/project.json"

func merged(path string) func(plugin.MergeRequest) (plugin.MergeResponse, error) {
	return func(plugin.MergeRequest) (plugin.MergeResponse, error) {
		return plugin.MergeResponse{Merged: true, Files: []plugin.MergedFile{{Path: path, Text: "{}\n"}}}, nil
	}
}

// TestAProjectFileReachesThePluginAtTheMergedFilesPath: project.json is sent
// at golangci.json's path beside the preset, and a project without one sends
// no project file.
// Risk: the plugin pairs the files by path, so one sent at its own name is
// merged into nothing and its settings are lost.
func TestAProjectFileReachesThePluginAtTheMergedFilesPath(t *testing.T) {
	t.Parallel()
	const settings = `{"run":{"timeout":"5m"}}` + "\n"
	for name, row := range map[string]struct {
		files map[string]string
		want  []plugin.File
	}{
		"a project file":   {files: map[string]string{ownSettings: settings}, want: []plugin.File{{Path: "golangci.json", Data: textBytes(settings)}}},
		"none in the tree": {files: map[string]string{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got, sent, err := merging(t, row.files, merged("golangci.json"))
			if err != nil || !got.Merged || sent == nil {
				t.Fatalf("merge = %+v, %v", got, err)
			}
			if !reflect.DeepEqual(sent.Project, row.want) || !reflect.DeepEqual(sent.Preset, shippedPreset()) || sent.ToolVersion != "1.0.0" {
				t.Errorf("sent %+v, want the project files %+v beside the preset at 1.0.0", sent, row.want)
			}
		})
	}
}

// TestASettingTheMergeCannotTakeIsRefusedByName: the plugin's refusal comes
// back naming the project's file and the place in it, and matches ErrNotReady.
// Risk: a setting is dropped in silence, or the person cannot tell which file.
func TestASettingTheMergeCannotTakeIsRefusedByName(t *testing.T) {
	t.Parallel()
	_, _, err := merging(t, map[string]string{ownSettings: "{}\n"}, func(plugin.MergeRequest) (plugin.MergeResponse, error) {
		return plugin.MergeResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Path: "/project/0", Message: "run.go is not one of the settings it takes"}
	})
	var ce *plugin.CallError
	if !errors.Is(err, coreapi.ErrNotReady) || !errors.As(err, &ce) || !strings.Contains(err.Error(), ownSettings) || !strings.Contains(err.Error(), "run.go") {
		t.Fatalf("merge = %v, want the refusal naming %s", err, ownSettings)
	}
}

// TestAMergedFileThePresetDoesNotHoldIsNoAnswer: a plugin writes only over the
// files it was handed.
// Risk: a plugin that writes a file of its choosing.
func TestAMergedFileThePresetDoesNotHoldIsNoAnswer(t *testing.T) {
	t.Parallel()
	_, _, err := merging(t, map[string]string{}, merged("other.json"))
	var ae *plugin.AnswerError
	if !errors.As(err, &ae) || ae.Path != "/files/0/path" {
		t.Fatalf("merge = %v, want an AnswerError at /files/0/path", err)
	}
}

// TestAProjectFileThePluginDidNotMergeIsRefused: a plugin that answers not
// merged when a project file was sent is refused naming the file; with none
// sent it is an answer.
// Risk: the project's settings are lost without a word.
func TestAProjectFileThePluginDidNotMergeIsRefused(t *testing.T) {
	t.Parallel()
	notMerged := func(plugin.MergeRequest) (plugin.MergeResponse, error) { return plugin.MergeResponse{}, nil }
	if _, _, err := merging(t, map[string]string{ownSettings: "{}\n"}, notMerged); !errors.Is(err, coreapi.ErrNotReady) || !strings.Contains(err.Error(), ownSettings) {
		t.Errorf("merge = %v, want a refusal naming %s", err, ownSettings)
	}
	if _, _, err := merging(t, map[string]string{}, notMerged); err != nil {
		t.Errorf("with no project file: %v, want no error", err)
	}
}
