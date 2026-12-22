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
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			u, sum := parted(t)
			u.files["x/.gragas/pin.json"] = nestedPin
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

// Planted failure: a listed name in the path or the reason is printed back in
// the line that records the waiver, or in the hint.
func TestAWaiverOfANestedProjectHidesAListedName(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ path, reason string }{{"x/zorbquux.go", "Old code."}, {"x/a.go", "Asked by zorbquux."}} {
		t.Run(tc.path, func(t *testing.T) {
			t.Parallel()
			u, sum := parted(t)
			u.files["x/.gragas/pin.json"] = nestedPin
			w := upWorld(t, u)
			fetchedInto(t, w, sum)
			w.SeedOutside("/names", "zorbquux\n")
			var words []string
			_, r, err := coreapi.Waive(t.Context(), w.Ports(),
				model.ChangeAsk{Command: "gragas waive", Applies: "gragas waive --apply", Who: testWho, Run: "run-1", NamesFile: "/names",
					Line: func(argv []string) (string, error) { words = argv; return strings.Join(argv, " "), nil }},
				coreapi.LedgerAsk{Start: upRepo, PinFile: pinFile, Project: u.asked(w)},
				model.WaiveRule{Rule: "std.errors.2", Path: tc.path, Reason: tc.reason, Kind: model.WaiverKinds()[0], Owner: "team-a", Expiry: "2027-01-01"})
			if err != nil || r == nil {
				t.Fatalf("refused %v, err %v; want a refusal", r, err)
			}
			if said := fmt.Sprintf("%+v %q", *r, words); strings.Contains(said, "zorbquux") || !slices.Equal(words, []string{"gragas", "waive", "--help"}) {
				t.Fatalf("said %s; want the name hidden and the command's help", said)
			}
		})
	}
}
