package main

import (
	"strings"
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestARulebooksSettingsMoveTheSettingsInForce: what a rulebook's row sets
// counts, under the project's file; a value under 1 is refused by the store.
func TestARulebooksSettingsMoveTheSettingsInForce(t *testing.T) {
	t.Parallel()
	load := func(set string) (model.Settings, error) {
		rb, err := store.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), nil, nil,
			[]model.StoreFile{{Name: "rulebook.jsonl", Data: []byte(`{"only_row":1,"rule_file_dimensions":["part"],"contract":1,"language":"en","kind":"base","name":"b","version":"1.0.0","statement_words":0,"reasoning_words":0,"contribution":"closed","checker_second_reviewer":false,"decision_required":false,"trial_releases":1,"review_days":1,"licence_rules":"MIT"` + set + "}\n")}})
		if err != nil {
			return model.Settings{}, err
		}
		defer func() {
			if err := rb.Close(); err != nil {
				t.Error(err)
			}
		}()
		got, findings, err := coreapi.SettingsInForce(t.Context(), rb,
			fstest.MapFS{".gragas/settings.json": {Data: []byte(`{"size_guard_tokens":900}` + "\n")}}, nil)
		if len(findings) != 0 {
			t.Errorf("findings %v, want none", findings)
		}
		return got, err
	}
	got, err := load(`,"copy_threshold_rows":7,"size_guard_tokens":8000`)
	want := model.Settings{
		SizeGuard:     model.Setting{Value: 900, From: model.FromProject},
		CopyThreshold: model.Setting{Value: 7, From: model.FromRulebook},
	}
	if err != nil || got != want {
		t.Errorf("settings %+v, %v; want %+v", got, err, want)
	}
	if _, err := load(`,"size_guard_tokens":0`); err == nil {
		t.Error("a size guard of nothing was loaded")
	}
}

// TestAProjectSettingThatIsUnknownIsAFindingAndTheRestCounts: a name no
// setting has is reported with the file and the known names, and the call goes
// on.
func TestAProjectSettingThatIsUnknownIsAFindingAndTheRestCounts(t *testing.T) {
	t.Parallel()
	got, findings, err := settingsOfAProject(t, `{"size_gaurd_tokens":1,"size_guard_tokens":900}`, nil)
	if err != nil || got.SizeGuard != (model.Setting{Value: 900, From: model.FromProject}) {
		t.Fatalf("settings %+v, %v", got, err)
	}
	if len(findings) != 1 || findings[0].File != ".gragas/settings.json" ||
		!strings.Contains(findings[0].Msg, `"size_gaurd_tokens"`) || !strings.Contains(findings[0].Msg, "copy_threshold_rows, size_guard_tokens") {
		t.Errorf("findings %+v", findings)
	}
}

// TestASettingThatCannotBeHeldIsRefusedNotDefaulted: a value of another kind,
// or a guard of 0 or less, ends the call.
func TestASettingThatCannotBeHeldIsRefusedNotDefaulted(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name  string
		file  string
		flags map[string]int
	}{
		{"text for a number", `{"size_guard_tokens":"900"}`, nil},
		{"a guard of nothing", `{"size_guard_tokens":0}`, nil},
		{"a guard under nothing", `{"size_guard_tokens":-5}`, nil},
		{"a flag of nothing", "", map[string]int{model.SettingSizeGuard: 0}},
	} {
		if got, _, err := settingsOfAProject(t, c.file, c.flags); err == nil {
			t.Errorf("%s: answered %+v, want an error", c.name, got)
		}
	}
}

// settingsOfAProject is the settings in force over an empty rulebook for a
// project whose settings file holds file.
func settingsOfAProject(t *testing.T, file string, flags map[string]int) (model.Settings, []model.Finding, error) {
	t.Helper()
	rb, err := store.New(contract.TableFiles(), nil).Load(t.Context(), contract.Tables(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rb.Close(); err != nil {
			t.Error(err)
		}
	})
	return coreapi.SettingsInForce(t.Context(), rb,
		fstest.MapFS{".gragas/settings.json": {Data: []byte(file)}}, flags)
}
