package coreapi_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestAPinsSkipHoldsThroughInitUpgradeAndPreset: each command that places
// files hands the build the pin's skip, leaves the skip in the pin and writes
// nothing into the project's own file.
func TestAPinsSkipHoldsThroughInitUpgradeAndPreset(t *testing.T) {
	t.Parallel()
	const pinAt, line = ".gragas/pin.json", `"skip":[{"rule":"std.errors.1","reason":"r"}]`
	for command, run := range placers() {
		t.Run(command, func(t *testing.T) {
			t.Parallel()
			var left [][]plugin.RuleLeftOut
			files := map[string]string{ownAt: ownText}
			if command == "init" {
				// init meets the pin of a clone, so it is given the one it writes itself
				first := run(t, files, joins)
				pin, _ := first.w.File(first.root, pinAt)
				files[pinAt] = strings.Replace(pin, `"tags":`, line+`,"tags":`, 1)
			}
			r := run(t, files, func(w *porttest.World, root model.Root) *porttest.StandinPlugin {
				if pin, there := w.File(root, pinAt); there && !strings.Contains(pin, line) {
					if err := w.Ports().Writer.Replace(root, pinAt, []byte(strings.Replace(pin, `"tags":`, line+`,"tags":`, 1))); err != nil {
						t.Fatal(err)
					}
				}
				p := joins(w, root)
				build := p.OnBuild
				p.OnBuild = func(in plugin.BuildRequest) (plugin.BuildResponse, error) {
					left = append(left, in.LeftOut)
					return build(in)
				}
				return p
			})
			pin, _ := r.w.File(r.root, pinAt)
			if r.word != model.Done {
				t.Fatalf("ends %q: %s", r.word, r.why)
			}
			want := []plugin.RuleLeftOut{{Rule: "std.errors.1", Folders: []string{}}}
			if len(left) == 0 || !reflect.DeepEqual(left[len(left)-1], want) {
				t.Errorf("the builds are handed left_out %+v, want %+v last", left, want)
			}
			if !strings.Contains(pin, line) {
				t.Errorf("the pin lost its skip: %s", pin)
			}
			if got, _ := r.w.File(r.root, ownAt); got != ownText {
				t.Errorf("%s holds %q, want it as the project wrote it", ownAt, got)
			}
		})
	}
}
