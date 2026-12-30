package coreapi_test

import (
	"testing"

	"github.com/birdtable/gragas/internal/model"
)

// A pin whose text init would lose is refused, with the yes too, and stays byte
// for byte.
func TestInitNeverWritesOverAPinThatDoesNotRead(t *testing.T) {
	t.Parallel()
	const head = "{\"format\":1,\n\"skip\":[\n{\"rule\":\"go.a.1\",\"reason\":\"r\"}\n"
	for name, pin := range map[string]string{
		"a merge conflict among the skips": head + "<<<<<<< HEAD\n,{\"rule\":\"go.a.2\",\"reason\":\"r\"}\n=======\n>>>>>>> side\n]}\n",
		"a comma at the end":               head + ",]}\n",
		"skip twice":                       head + "],\n\"skip\":[]}\n",
		"a list":                           "[]\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := projectInitWorld(t, followed(t))
			w.Seed(string(root), map[string]string{".gragas/pin.json": pin})
			out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if out.Word == model.Done {
				t.Errorf("outcome = %+v", out)
			}
			if got, _ := w.File(root, ".gragas/pin.json"); got != pin {
				t.Errorf("the pin was written over:\n%s", got)
			}
		})
	}
}
