package coreapi_test

import (
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// otherContract are the plugins of contract 3 a release is made to ship, a
// tool's and a harness's, each put into its files.
func otherContract() map[string]func(t *testing.T, files map[string]string) {
	return map[string]func(*testing.T, map[string]string){
		"standin": func(t *testing.T, files map[string]string) {
			t.Helper()
			shipsPlugin(t, files, "standin", places, append(mergesOwn(), `"contract": 4`, `"contract": 3`)...)
		},
		"fixture": func(t *testing.T, files map[string]string) {
			t.Helper()
			shipsPlugin(t, files, "standin", places, mergesOwn()...)
			man := string(harnessManifest("fixture", "1.0.0"))
			files["plugins/fixture/1.0.0/plugin.json"] = strings.Replace(man, `"contract": 4`, `"contract": 3`, 1)
			files["plugins/fixture/1.0.0/plugin.wasm"] = string(listWasm())
		},
	}
}

// namesBoth is that said names the plugin, the contract it speaks and the one
// gragas wants.
func namesBoth(t *testing.T, name, said string) {
	t.Helper()
	want := "plugin.json of " + name + " 1.0.0 is of contract 3, and this gragas reads contract 4"
	if !strings.Contains(said, want) {
		t.Errorf("said %q, want %q", said, want)
	}
}

// Risk: a release ships a plugin gragas does not take and init or upgrade ends
// green, or does not say which plugin it is.
func TestAReleasesPluginOfAnotherContractIsNamed(t *testing.T) {
	t.Parallel()
	for name, ships := range otherContract() {
		t.Run("init "+name, func(t *testing.T) {
			t.Parallel()
			tree := placingRelease(t)
			ships(t, tree)
			w, _, f := projectInitWorldOf(t, tree, "")
			f.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			root := w.Seed("own", map[string]string{"go.mod": "module x\n"})
			joins(w, root)
			l := coreapi.Lines{Command: "gragas init --kind project", Applies: initApplies, Who: "gragas init"}
			ch, err := coreapi.InitProject(w.Ports(), root, f, l, "run-1", "v0.0.0-test")
			if err != nil {
				namesBoth(t, name, err.Error())
				return
			}
			shown, ok := ch.Preview(t.Context())
			if ok || shown.Word != model.Refused {
				t.Fatalf("init ended %q, want it refused", shown.Word)
			}
			namesBoth(t, name, fmt.Sprintf("%+v %v", shown.Refusal, shown.Cause))
		})
		t.Run("upgrade "+name, func(t *testing.T) {
			t.Parallel()
			_, ch, refusal, err := codeMove{spoil: func(files map[string]string) {
				ships(t, files)
				files["presets/standin/standin.conf"] = placedText
			}}.upgrade(t)
			switch {
			case err != nil:
				namesBoth(t, name, err.Error())
			case refusal != nil:
				namesBoth(t, name, fmt.Sprintf("%+v", refusal))
			default:
				shown, ok := ch.Preview(t.Context())
				if ok || shown.Word != model.Refused {
					t.Fatalf("upgrade ended %q, want it refused", shown.Word)
				}
				namesBoth(t, name, fmt.Sprintf("%+v %v", shown.Refusal, shown.Cause))
			}
		})
	}
}
