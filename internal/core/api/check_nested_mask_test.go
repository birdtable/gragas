package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
)

// TestCheckHidesAListedNameOfANestedPin: check's row for a folder below the
// pin's with a pin of its own names the folder, and why its pin makes no
// project, without the listed name either holds.
//
// Risk: a name behind a character that is escaped for the line joins the
// escape's last letter, and is no whole word there. Planted: the reason masked
// as it was said, or the row masked whole alone.
func TestCheckHidesAListedNameOfANestedPin(t *testing.T) {
	t.Parallel()
	const after = "n/\u202e" + madeUpName // the name after a character no screen shows
	for name, c := range map[string]struct {
		file, holds, want string
	}{
		"a pin that is refused": {after + "/.gragas/pin.json", "nope\n", "it is no project of its own, so it is checked here"},
		"a pin written as YAML": {after + "/.gragas/pin.yaml", "a: b\n", "is a YAML pin, which gragas does not read"},
		"a member the pin holds": {"n/.gragas/pin.json", `{"\n` + madeUpName + `":1,"format":1}` + "\n",
			"n: n/.gragas/pin.json"},
		"a project of its own": {after + "/.gragas/pin.json", nestedPin, format.MaskedName + ": a project of its own, not checked here"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, l := nestedProject(t, "format: 1\nparts: [go]\n", map[string]string{c.file: c.holds})
			w.SeedOutside("/names", madeUpHash())
			got, err := checkIn(t, w, l, packages())
			if err != nil {
				t.Fatal(err)
			}
			said := messages(got)
			if strings.Contains(strings.Join(said, "\n"), madeUpName) {
				t.Errorf("the listed name is said: %q", said)
			}
			if !slices.ContainsFunc(said, func(m string) bool { return strings.Contains(m, c.want) && strings.Contains(m, format.MaskedName) }) {
				t.Errorf("not checked = %q, want a row saying %q and the mask", said, c.want)
			}
		})
	}
}
