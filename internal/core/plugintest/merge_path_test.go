package plugintest_test

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// merging is a bundle of a plugin that merges a project's file into p.yml, with
// one merge case that sends such a file, and a stand-in that answers it. With
// held, the stand-in refuses a project file at any other path.
func merging(t *testing.T, held, withCase bool) plugintest.Bundle {
	t.Helper()
	b := full()
	b.Manifest = fullManifest("rank, preset]", "rank, preset, merge]\nmerge: {project: project.json, file: p.yml}")
	if withCase {
		b.Cases = append(b.Cases, kase("10-merge", "merge",
			`{"preset":[{"data":{"text":"a: 1\n"},"path":"p.yml"}],"project":[{"data":{"text":"b: 2\n"},"path":"p.yml"}],`+v10+`}`,
			ok(`{"files":[{"path":"p.yml","text":"a: 1\nb: 2\n"}],"merged":true,"notes":[]}`)))
	}
	p := standin()
	p.OnMerge = func(in plugin.MergeRequest) (plugin.MergeResponse, error) {
		if !inRange(in.ToolVersion) {
			return plugin.MergeResponse{}, unsupported()
		}
		for _, f := range in.Project {
			if held && f.Path != "p.yml" {
				return plugin.MergeResponse{}, &plugin.CallError{Code: plugin.CodeRefused, Message: "the project's file is sent at p.yml"}
			}
		}
		return plugin.MergeResponse{}, nil
	}
	b.Plugin = answer(b.Cases, opened(t, p))
	return b
}

// TestAMergeThatTakesAProjectFileAtAnotherPathFailsC9: the engine sends the
// project's file at the merge's path, so a merge that answers one at another
// path would drop its settings without a word. Risk: a plugin released that
// takes it, or one released with no case that could show either.
func TestAMergeThatTakesAProjectFileAtAnotherPathFailsC9(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		b    plugintest.Bundle
		said string
	}{
		"refuses it":            {b: merging(t, true, true)},
		"takes it":              {b: merging(t, false, true), said: "case 10-merge: a project file sent at project.json"},
		"has no case to ask by": {b: merging(t, true, false), said: "no merge case sends a project file"},
	} {
		got := run(t, c.b)[9]
		if c.said == "" {
			if got.Status != model.CheckPassed {
				t.Errorf("%s: C9 is %s %v, want passed", name, got.Status, got.What)
			}
			continue
		}
		if got.Status != model.CheckFailed || !strings.Contains(strings.Join(got.What, "\n"), c.said) {
			t.Errorf("%s: C9 is %s %v, want failed saying %q", name, got.Status, got.What, c.said)
		}
	}
}
