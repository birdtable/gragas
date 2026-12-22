package coreapi_test

import (
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

const (
	ownSettings = ".gragas/presets/golangci-lint/project.json"
	ownSet      = `{"run":{"timeout":"5m"}}` + "\n"
)

// shippedPreset is the preset's two files, as place names them.
func shippedPreset() []plugin.File {
	return []plugin.File{{Path: "golangci.json", Data: textBytes("{}\n")}, {Path: "more.json", Data: textBytes("[]\n")}}
}

// textBytes is s as the wire holds a file's text.
func textBytes(s string) plugin.Bytes { return plugin.Bytes{Text: &s} }

// merging has a plugin that merges project.json into golangci.json merge
// ownSet, answering what answer does.
func merging(t *testing.T, answer func(plugin.MergeRequest) (plugin.MergeResponse, error)) (string, []string, *plugin.MergeRequest, error) {
	t.Helper()
	w := porttest.NewWorld(t)
	root := w.Seed("proj", map[string]string{})
	p := servedBy(w, root, "golangci-plugin", "1.0.0", "golangci-lint")
	p.Facts.Merge = &plugin.Merge{Project: "project.json", File: "golangci.json"}
	var sent *plugin.MergeRequest
	p.OnMerge = func(in plugin.MergeRequest) (plugin.MergeResponse, error) {
		sent = &in
		return answer(in)
	}
	pl, err := w.Ports().Plugins.Open(t.Context(), string(root), model.PluginRef{Name: "golangci-plugin", Version: "1.0.0"})
	if err != nil {
		t.Fatal(err)
	}
	text, notes, err := coreapi.MergeProjectFile(t.Context(), pl, ownSettings, []byte(ownSet), shippedPreset())
	return text, notes, sent, err
}

// answering answers a merge with the files given, a path and its text each.
func answering(files ...string) func(plugin.MergeRequest) (plugin.MergeResponse, error) {
	return func(plugin.MergeRequest) (plugin.MergeResponse, error) {
		out := plugin.MergeResponse{Merged: true, Notes: []string{"said"}}
		for f := range slices.Chunk(files, 2) {
			out.Files = append(out.Files, plugin.MergedFile{Path: f[0], Text: f[1]})
		}
		return out, nil
	}
}

// TestAProjectFileReachesThePluginAtTheMergedFilesPath: project.json is sent
// at golangci.json's path beside the preset, and the merged text and the notes
// come back, also where the plugin answers the preset's other file as it was.
// Risk: the plugin pairs the files by path, so one sent at its own name is
// merged into nothing and its settings are lost.
func TestAProjectFileReachesThePluginAtTheMergedFilesPath(t *testing.T) {
	t.Parallel()
	for name, answer := range map[string][]string{
		"the merged file alone": {"golangci.json", "merged\n"},
		"the other file too":    {"more.json", "[]\n", "golangci.json", "merged\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			text, notes, sent, err := merging(t, answering(answer...))
			if err != nil || text != "merged\n" || !slices.Equal(notes, []string{"said"}) {
				t.Fatalf("merge = %q, %q, %v", text, notes, err)
			}
			want := []plugin.File{{Path: "golangci.json", Data: textBytes(ownSet)}}
			if !reflect.DeepEqual(sent.Project, want) || !reflect.DeepEqual(sent.Preset, shippedPreset()) || sent.ToolVersion != "1.0.0" {
				t.Errorf("sent %+v, want the project file %+v beside the preset at 1.0.0", sent, want)
			}
		})
	}
}

// TestASettingTheMergeCannotTakeIsRefusedByName: the plugin's refusal comes
// back naming the project's file and what the plugin said, and an answer of
// not merged names the file too. Risk: a setting is dropped in silence, or the
// person cannot tell which file.
func TestASettingTheMergeCannotTakeIsRefusedByName(t *testing.T) {
	t.Parallel()
	_, _, _, err := merging(t, func(plugin.MergeRequest) (plugin.MergeResponse, error) {
		return plugin.MergeResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Path: "/project/0", Message: "run.go is not one of the settings it takes"}
	})
	var ce *plugin.CallError
	if !errors.As(err, &ce) || !strings.Contains(err.Error(), ownSettings) || !strings.Contains(err.Error(), "run.go") {
		t.Errorf("merge = %v, want the refusal naming %s", err, ownSettings)
	}
	_, _, _, err = merging(t, func(plugin.MergeRequest) (plugin.MergeResponse, error) { return plugin.MergeResponse{}, nil })
	if err == nil || !strings.Contains(err.Error(), ownSettings+" was not merged") {
		t.Errorf("merge = %v, want it to name %s as not merged", err, ownSettings)
	}
}

// TestAMergeAnswersTheMergedFileAlone: an answer with a file the preset does
// not hold, without the merged file, with it twice, or with another file of
// the preset changed is no answer, at the place in it that is wrong. Risk: a
// plugin that writes a file of its choosing, or changes one no merge is for.
func TestAMergeAnswersTheMergedFileAlone(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		files []string
		at    string
	}{
		"a file of its own":       {[]string{"golangci.json", "x\n", "other.json", "x\n"}, "/files/1/path"},
		"no merged file":          {[]string{"more.json", "[]\n"}, "/files"},
		"the merged file twice":   {[]string{"golangci.json", "x\n", "golangci.json", "y\n"}, "/files/1/path"},
		"another file, not as is": {[]string{"golangci.json", "x\n", "more.json", "x\n"}, "/files/1/text"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, _, err := merging(t, answering(c.files...))
			var ae *plugin.AnswerError
			if !errors.As(err, &ae) || ae.Path != c.at {
				t.Fatalf("merge = %v, want an AnswerError at %s", err, c.at)
			}
		})
	}
}
