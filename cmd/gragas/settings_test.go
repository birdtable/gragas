package main

import (
	"testing"
	"testing/fstest"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/contract"
	"github.com/birdtable/gragas/internal/host/store"
	"github.com/birdtable/gragas/internal/model"
)

// TestARulebooksSettingsRowsMoveTheSettingsInForce: the rows of a rulebook
// load into the settings table and count, under the project's file; a row of a
// setting there is not is refused by the store.
func TestARulebooksSettingsRowsMoveTheSettingsInForce(t *testing.T) {
	t.Parallel()
	load := func(data string) (model.Settings, error) {
		rb, err := store.New(contract.TableFiles()).Load(t.Context(), contract.Tables(), nil, nil,
			[]model.StoreFile{{Name: "settings.jsonl", Data: []byte(data)}})
		if err != nil {
			return model.Settings{}, err
		}
		defer func() {
			if err := rb.Close(); err != nil {
				t.Error(err)
			}
		}()
		got, findings, err := coreapi.SettingsInForce(t.Context(), rb,
			fstest.MapFS{".gragas/settings.json": {Data: []byte(`{"size_guard":900}` + "\n")}}, nil)
		if len(findings) != 0 {
			t.Errorf("findings %v, want none", findings)
		}
		return got, err
	}
	got, err := load(`{"name":"copy_threshold","value":7}` + "\n" + `{"name":"size_guard","value":8000}` + "\n")
	want := model.Settings{
		SizeGuard:     model.Setting{Value: 900, From: model.FromProject},
		CopyThreshold: model.Setting{Value: 7, From: model.FromRulebook},
	}
	if err != nil || got != want {
		t.Errorf("settings %+v, %v; want %+v", got, err, want)
	}
	if _, err := load(`{"name":"size_gaurd","value":7}` + "\n"); err == nil {
		t.Error("a row naming a setting there is not was loaded")
	}
}
