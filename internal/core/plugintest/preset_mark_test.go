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
	b.Manifest = fullManifest("warning: false\n", "warning: false\nbuild:\n  names: [c.json]\n  inputs: []\n  mark: false\n  readback:\n    defaults: []\n")
	for i, c := range b.Cases {
		if c.Name == "7-build" {
			b.Cases[i].Response = []byte(builtIn("c.json", `{\"k\": 1}\n`))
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
	b.Manifest = fullManifest("warning: false\n", "warning: false\nbuild:\n  names: [c.yml]\n  inputs: []\n  mark: true\n  readback:\n    defaults: []\n")
	for i, c := range b.Cases {
		if c.Name == "7-build" {
			b.Cases[i].Response = []byte(builtIn("c.yml", `k: 1\n`))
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
