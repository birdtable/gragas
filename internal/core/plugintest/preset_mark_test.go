package plugintest_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/plugintest"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// unmarked is a bundle whose manifest says its preset carries no mark (a JSON
// file has no comment to hold it), with the golden and the refusal a preset is
// held to, and a golden whose first line is not a mark.
func unmarked(t *testing.T) plugintest.Bundle {
	t.Helper()
	b := withPlugin(t)
	b.Manifest = fullManifest("warning: false\n", "warning: false\npreset:\n  path: c.json\n  inputs: []\n  mark: false\n  readback:\n    defaults: []\n")
	for i, c := range b.Cases {
		if c.Name == "7-preset" {
			b.Cases[i].Response = []byte(ok(`{"files":[{"path":"c.json","text":"{\"k\": 1}\n"}],"notes":[]}`))
		}
	}
	return b
}

// TestAPresetWithMarkFalseIsHeldToItsGoldenAndItsRefusalAndNotToAMark: C21
// reads the first-line mark only where the manifest's preset says mark is
// true; with mark false the golden and the refused option still count.
func TestAPresetWithMarkFalseIsHeldToItsGoldenAndItsRefusalAndNotToAMark(t *testing.T) {
	t.Parallel()
	c21 := func(b plugintest.Bundle) (model.PluginCheck, string) {
		got := run(t, resave(b))
		return got[21], strings.Join(got[21].What, "\n")
	}
	if c, said := c21(unmarked(t)); c.Status != model.CheckPassed {
		t.Errorf("C21 of a mark false preset with no mark: %s %s, want passed", c.Status, said)
	}
	b := unmarked(t)
	b.Cases = withoutCase(b.Cases, "7-")
	if c, said := c21(b); c.Status != model.CheckFailed || !strings.Contains(said, "golden") {
		t.Errorf("C21 of a mark false preset with no golden: %s %s, want failed on the golden", c.Status, said)
	}
	b = unmarked(t)
	b.Cases = withoutCase(b.Cases, "8-")
	if c, said := c21(b); c.Status != model.CheckFailed || !strings.Contains(said, "refuses an option") {
		t.Errorf("C21 of a mark false preset with no refused option: %s %s, want failed on the refusal", c.Status, said)
	}
	b = withPlugin(t)
	b.Manifest = fullManifest("warning: false\n", "warning: false\npreset:\n  path: c.yml\n  inputs: []\n  mark: MARK\n  readback:\n    defaults: []\n")
	for i, c := range b.Cases {
		if c.Name == "7-preset" {
			b.Cases[i].Response = []byte(ok(`{"files":[{"path":"c.yml","text":"k: 1\n"}],"notes":[]}`))
		}
	}
	if c, said := c21(b); c.Status != model.CheckFailed || !strings.Contains(said, "the mark") {
		t.Errorf("C21 of a mark true preset with no mark: %s %s, want failed on the mark", c.Status, said)
	}
}

func withoutCase(cs []plugintest.Case, prefix string) []plugintest.Case {
	var out []plugintest.Case
	for _, c := range cs {
		if !strings.HasPrefix(c.Name, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// TestAMergeCaseIsReadAgainstTheMergeRequest: C6 knows the merge operation, so
// a merge case with a request body of its schema passes, and one whose body is
// not a merge request fails naming the member.
func TestAMergeCaseIsReadAgainstTheMergeRequest(t *testing.T) {
	t.Parallel()
	good := kase("10-merge", "merge", `{"preset":[{"data":{"text":"{}"},"path":"c.json"}],"project":[{"data":{"text":"{}"},"path":"c.json"}],`+v10+`}`,
		ok(`{"files":[{"path":"c.json","text":"{}\n"}],"merged":true,"notes":[]}`))
	b := withPlugin(t)
	b.Cases = append(b.Cases, good)
	got := run(t, resave(b))
	if got[6].Status != model.CheckPassed {
		t.Errorf("C6 with a merge case: %s %v, want passed", got[6].Status, got[6].What)
	}
	bad := kase("10-merge", "merge", `{"project":[],`+v10+`}`, ok(`{"files":[],"merged":false,"notes":[]}`))
	b = withPlugin(t)
	b.Cases = append(b.Cases, bad)
	got = run(t, resave(b))
	if got[6].Status != model.CheckFailed || !strings.Contains(strings.Join(got[6].What, "\n"), "preset") {
		t.Errorf("C6 with a merge request that lacks its preset: %s %v, want failed naming preset", got[6].Status, got[6].What)
	}
}

// TestC16NamesWhatItRead: a probe that crashes and one answered unsupported
// each say which it was.
func TestC16NamesWhatItRead(t *testing.T) {
	t.Parallel()
	c16 := func(name, said string, b plugintest.Bundle) {
		got := run(t, b)
		if got[16].Status != model.CheckFailed || !strings.Contains(strings.Join(got[16].What, "\n"), said) {
			t.Errorf("C16 for %s: %s %v, want failed saying %q", name, got[16].Status, got[16].What, said)
		}
	}
	b := withPlugin(t)
	p := standin()
	on := p.OnEntries
	p.OnEntries = func(in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
		if in.ToolVersion == "10.13.0" && len(in.Config) == 0 {
			return plugin.EntriesResponse{}, unsupported()
		}
		return on(in)
	}
	b.Plugin = answer(b.Cases, opened(t, p))
	c16("unsupported", "does not serve it: the plugin answered unsupported: no", resave(b))

	b = withPlugin(t)
	a := answer(b.Cases, opened(t, standin()))
	b.Plugin = crashing{a}
	c16("a crash", "the call ended in a crash, not an answer: the module trapped", b)
}

// crashing answers every call as the plugin it wraps does, except the probe of
// one tool version, which ends in something that is no answer.
type crashing struct{ *answering }

func (c crashing) Entries(ctx context.Context, in plugin.EntriesRequest) (plugin.EntriesResponse, error) {
	if in.ToolVersion == "10.13.0" && len(in.Config) == 0 {
		return plugin.EntriesResponse{}, errors.New("the module trapped")
	}
	return c.answering.Entries(ctx, in)
}
