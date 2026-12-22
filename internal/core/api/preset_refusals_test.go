package coreapi_test

import (
	"context"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// refusing is a preset call that refuses at each of paths, the i-th saying
// "why i", and the first also the error's own message.
func refusing(paths ...string) func(plugin.PresetRequest) (plugin.PresetResponse, error) {
	return func(plugin.PresetRequest) (plugin.PresetResponse, error) {
		e := &plugin.CallError{Code: plugin.CodeRefused, Path: paths[0], Message: "why 0\x1b"}
		for i, p := range paths {
			e.Refusals = append(e.Refusals, plugin.Refusal{Path: p, Message: "why " + string(rune('0'+i)) + "\x1b"})
		}
		return plugin.PresetResponse{}, e
	}
}

// TestCheckAndReleaseNameEveryRefusalOfAList: a finding for each, with the
// rule of its entry, one unchecked row; the preset command and the release,
// which have no findings, name each in their error, with the plugin's bytes
// shown.
func TestCheckAndReleaseNameEveryRefusalOfAList(t *testing.T) {
	t.Parallel()
	w, root := linkCheckWorld(t, strings.Replace(presetRulesActive(), "target: config", "target: source", 1), false)
	p := servedBy(w, root, "standin", "1.0.0", "lint-a")
	p.Facts.Preset = &plugin.ManifestPreset{Path: "standin.conf", Mark: true}
	p.OnPreset = refusing("/entries/0/value", "/entries/0/severity", "/mark")
	ports := w.Ports()
	ctx := context.Background()
	ask := coreapi.CheckAsk{Root: root, BaseRef: "origin/main", OpenHistory: func() (port.History, error) { return ports.History, nil }}
	out, ref, err := coreapi.CheckRulebook(ctx, ports, ask)
	if ref != nil || err != nil || out.Word() != model.Findings {
		t.Fatalf("check = %+v, %v, %v", out.Gate, ref, err)
	}
	var refused []model.GateFinding
	for _, f := range out.Gate {
		if f.Kind == model.GateRefused {
			refused = append(refused, f)
		}
	}
	if len(refused) != 3 {
		t.Fatalf("%d findings of refusals, want 3: %+v", len(refused), refused)
	}
	rows := 0
	for _, u := range out.Unavailable {
		if u.Name == "the preset of lint-a" {
			rows++
		}
	}
	if rows != 1 {
		t.Errorf("lint-a's preset is listed %d times as unchecked", rows)
	}
	says := func(err error) {
		t.Helper()
		if err == nil {
			t.Fatal("no error")
		}
		for _, want := range []string{`/entries/0/value (go.errors.1): why 0\x1b`, `/entries/0/severity (go.errors.1): why 1\x1b`, `/mark: why 2\x1b`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q does not say %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "\x1b") {
			t.Errorf("%q holds the plugin's raw byte", err)
		}
	}
	_, _, err = coreapi.Preset(ctx, ports, changeAsk(root, "gragas preset"))
	says(err)
	_, err = coreapi.AssembleBundle(ctx, ports, coreapi.BundleAsk{
		Root: root, Engine: "0.1.0", Release: model.BundleRelease{Version: "1.0.0", Date: "2026-12-06"}, Released: true,
	})
	says(err)

	// a list whose first is at no entry ends the run, as that one refusal alone
	// does, and still names them all
	p.OnPreset = refusing("/mark", "/entries/0/value")
	_, _, err = coreapi.CheckRulebook(ctx, ports, ask)
	if err == nil || !strings.Contains(err.Error(), `/mark: why 0\x1b`) || !strings.Contains(err.Error(), `/entries/0/value (go.errors.1): why 1\x1b`) {
		t.Errorf("check = %v, want both named", err)
	}
}
