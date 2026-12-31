package coreapi_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// markedUpgrade is an upgrade that writes agent files and a built setting, of a
// release whose setting file, rows for agents and withdrawal reason hold
// marker.
func markedUpgrade(t *testing.T, private, marked bool) upProject {
	t.Helper()
	u := limits(t, `{"rule": "std.errors.1", "value": 20, "reason": "r"}, {"rule": "std.errors.4", "sentence": "Keep it short.", "reason": "r"}`, 12)
	ships := u.ships
	u.ships = func(files map[string]string) {
		ships(files)
		var head map[string]any
		if err := json.Unmarshal([]byte(files["rulebook.json"]), &head); err != nil {
			t.Fatal(err)
		}
		book := head["book"].(map[string]any)
		if private {
			book["identity"].(map[string]any)["private"] = true
		}
		for _, r := range book["rules"].([]any) {
			rule := r.(map[string]any)
			rule["statement"] = marker + " says this " + files["package.json"]
		}
		out, err := json.Marshal(head)
		if err != nil {
			t.Fatal(err)
		}
		files["rulebook.json"] = string(out)
		files["plugins/fixture/1.0.0/plugin.json"], files["plugins/fixture/1.0.0/plugin.wasm"] = string(harnessManifest("fixture", "1.0.0")), string(listWasm())
	}
	u.places = map[string]string{"1.0.0": "lines\n", "1.2.0": marker + "\n"}
	u.lists = append(u.lists, "1.3.0")
	u.logs = map[string]string{"1.2.0": strings.ReplaceAll(strings.ReplaceAll(logOf("3.0", "1.2.0", "1.0.0"), "It is held tighter.", marker+" is tighter"), "run check", marker+" to do")}
	// a review question that changed, one word long
	u.logs["1.2.0"] = strings.Replace(u.logs["1.2.0"], `"entries":[`, `"entries":[{"change":"changed","consumer_action":"run check","entity":"std.errors.1: review source `+marker+`?","release":"1.2.0","sentence":"s"},`, 1)
	u.withdrawn = "format: 1\nwithdrawn:\n  - {release: 1.3.0, reason: " + marker + " refuses good code, date: 2026-11-20}\n"
	u.files[pinFile] = strings.Replace(u.files[pinFile], "part:base", "part:std", 1)
	if marked {
		u.files[pinFile] = strings.Replace(u.files[pinFile], "{", `{"private": true,`, 1)
	}
	u = builtFor(u, "1.2.0")
	from := u.release(t, "1.0.0")
	u.files[upLock] = upLockOf("1.0.0", porttest.TreeSum(from), from)
	optedInto(t)(u.files)
	built := u.plant
	u.plant = func(t *testing.T, w *porttest.World, p *porttest.StandinPlugin) {
		t.Helper()
		built(t, w, p)
		w.SeedStore(porttest.StoreSeed{Others: func(q string) model.StoreRows {
			if !strings.Contains(q, "AS statement") || !strings.Contains(q, "g.excluded") {
				return model.StoreRows{}
			}
			return model.StoreRows{Columns: []string{"rulebook", "part", "tags", "excluded", "patterns", "rule_id", "statement", "page"},
				Rows: [][]any{{"fixture", "std", "", "", "**/*.go", "std.errors.1", marker + " says this", ""}}}
		}})
		w.SeedAssets(withTheQueries(t))
	}
	u.ask = func(a *coreapi.ProjectAsk) { a.Files.Manifest, a.OpenHistory = upManifest, nil }
	return u
}

// Planted failure: an upgrade writes or prints a text of a private rulebook in a
// project whose pin does not say private.
func TestAnUpgradeOfAPrivateRulebookWritesNoText(t *testing.T) {
	t.Parallel()
	// the places the public control finds the marker in, by name
	places := []string{"upgrade plan", "upgrade refusal", "file .harness/rules/fixture-std.md", "file .gragas/presets/standin/standin.conf", "file .gragas/lock.json", "file .gragas/pin.json"}
	for _, kind := range []struct{ private, marked bool }{{private: true}, {private: true, marked: true}, {}} {
		u := markedUpgrade(t, kind.private, kind.marked)
		w := upWorld(t, u)
		ch := planned(t, w, u)
		plan, _ := ch.Preview(t.Context())
		done := ch.Apply(t.Context(), "")
		if done.Word != model.Done {
			t.Fatalf("%+v: the upgrade ended %+v (%v)", kind, done, done.Refusal)
		}
		said := map[string]string{"upgrade plan": printed(t, plan), "upgrade outcome": printed(t, done)}
		for _, file := range filesOf(t, w, model.Root(upRepo)) {
			said["file "+file], _ = w.File(upRepo, file)
		}
		checked, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), upRepo, pinFile, u.asked(w))
		said["check"] = printed(t, checked) + fmt.Sprint(err)
		given := u
		given.given = "1.3.0"
		_, refusal, err := upgradeIn(t, upWorld(t, given), given)
		if refusal == nil {
			t.Fatalf("%+v: an upgrade to a withdrawn release is not refused: %v", kind, err)
		}
		said["upgrade refusal"] = printed(t, refusal) + refusal.Observed()
		var holding []string
		for name, text := range said {
			if strings.Contains(text, marker) {
				holding = append(holding, name)
			}
		}
		slices.Sort(holding)
		t.Logf("%+v: holding %v", kind, holding)
		if asked := strings.Contains(said["upgrade plan"], marker+"?"); asked != (!kind.private || kind.marked) {
			t.Errorf("%+v: the plan names the changed question: %t", kind, asked)
		}
		switch {
		case kind.private && !kind.marked:
			if len(holding) > 0 {
				t.Errorf("a project not marked private: the texts are in %v", holding)
			}
		default:
			for _, at := range places {
				if !slices.Contains(holding, at) {
					t.Errorf("%+v: no text in %s; it is in %v", kind, at, holding)
				}
			}
		}
	}
}
