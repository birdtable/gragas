package coreapi_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: the outer project records a waiver of a path only a nested
// project holds, or refuses one that holds for its own files too.
func TestAWaiverOfANestedProjectsPathIsRefused(t *testing.T) {
	t.Parallel()
	for path, typed := range map[string]string{
		"x/a.go": "a.go", "x/a/b": "a/b", "x": "**", "x/**/*.go": "**/*.go",
		"internal/legacy": "", "*/a.go": "", "x*": "", "xy/a.go": "",
	} {
		for form, pin := range map[string]string{", a pin of its own": nestedPin, ", a pin of the old form": oldNestedPin} {
			t.Run(path+form, func(t *testing.T) {
				t.Parallel()
				u, sum := parted(t)
				u.files["x/.gragas/pin.json"] = pin
				u.files["x/a.go"] = "package x\n"
				w := upWorld(t, u)
				fetchedInto(t, w, sum)
				var words []string
				ch, r, err := coreapi.Waive(t.Context(), w.Ports(),
					model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1",
						Line: func(argv []string) (string, error) { words = argv; return strings.Join(argv, " "), nil }},
					coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
					model.WaiveRule{Rule: "std.errors.2", Path: path, Reason: "Old code.", Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01"})
				if err != nil {
					t.Fatalf("Waive: %v", err)
				}
				if typed == "" {
					if ch == nil || r != nil {
						t.Fatalf("refused %v, want the change", r)
					}
					return
				}
				want := []string{"gragas", "waive", "std.errors.2", "--path", typed, "--reason", "Old code.",
					"--waiver-kind", string(model.WaiverKinds()[0]), "--waiver-owner", "team-a", "--expiry", "2027-01-01"}
				if ch != nil || r == nil || !slices.Equal(words, want) {
					t.Fatalf("change %v, refusal %v, line %q; want a refusal with %q", ch != nil, r, words, want)
				}
			})
		}
	}
}

// Planted failure: a listed name in the path, in the nested project's folder or
// in the reason is printed back in the line that records the waiver, or in the
// hint, also where it is one part of a path or one word of a sentence and the
// list's line is anchored. The parts beside it stand.
func TestAWaiverOfANestedProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	const anchored = "^" + madeUpName + "$\n"
	help := []string{"gragas", "waive", "--help"}
	inFolder := []string{"gragas", "waive", "std.errors.2", "--path", "a.go", "--reason", "Old code.", "--waiver-kind", string(model.WaiverKinds()[0]), "--waiver-owner", "team-a", "--expiry", "2027-01-01"}
	for name, tc := range map[string]struct {
		list, folder, path, reason, says string
		line                             []string
	}{
		"a file":               {madeUpName + "\n", "x", "x/zorbquux.go", "Old code.", "", help},
		"a reason":             {madeUpName + "\n", "x", "x/a.go", "Asked by zorbquux.", "x/a.go", help},
		"a reason, anchored":   {anchored, "x", "x/a.go", "Asked by zorbquux.", "x/a.go", help},
		"a reason, a hash":     {hashOf(madeUpName), "x", "x/a.go", "Asked by zorbquux.", "x/a.go", help},
		"a part below":         {anchored, "x", "x/zorbquux/a.go", "Old code.", "x/<name>/a.go", help},
		"a part below, a hash": {hashOf(madeUpName), "x", "x/zorbquux/a.go", "Old code.", "x/<name>/a.go", help},
		"the folder":           {anchored, "x/zorbquux", "x/zorbquux/a.go", "Old code.", "x/<name>/a.go", inFolder},
		"the folder, a hash":   {hashOf(madeUpName), "x/zorbquux", "x/zorbquux/a.go", "Old code.", "x/<name>/a.go", inFolder},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			u, sum := parted(t)
			u.files[tc.folder+"/.gragas/pin.json"] = nestedPin
			w := upWorld(t, u)
			fetchedInto(t, w, sum)
			w.SeedOutside("/names", tc.list)
			var words []string
			_, r, err := coreapi.Waive(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1", NamesFile: "/names",
					Line: func(argv []string) (string, error) { words = argv; return strings.Join(argv, " "), nil }},
				coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
				model.WaiveRule{Rule: "std.errors.2", Path: tc.path, Reason: tc.reason, Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01"})
			if err != nil || r == nil {
				t.Fatalf("refused %v, err %v; want a refusal", r, err)
			}
			if said := fmt.Sprintf("%+v %q", *r, words); strings.Contains(said, madeUpName) || !strings.Contains(r.Observed(), tc.says) || !slices.Equal(words, tc.line) {
				t.Fatalf("said %s; want the name hidden, %q and the line %q", said, tc.says, tc.line)
			}
		})
	}
}
