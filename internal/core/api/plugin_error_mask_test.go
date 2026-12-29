package coreapi_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/gragas/internal/port"
)

// TestCheckMasksAHashedNameInAPluginsError: a name listed by its hash is found
// by whole words, so it must be masked before the error is escaped: an escaped
// line end or override reads as one word with what follows it. It holds for a
// plugin's own error and for the refusal of its answer.
//
// Risk: the error is escaped where it is made and masked where it is shown.
// Planted: no maskingPlugins.
func TestCheckMasksAHashedNameInAPluginsError(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	const hash = "686869264faf15f92223468b7ace456406cc169c0c12362bc20410dd8c7bbd87"
	const path, words = "/x/\u202e" + name, "cannot read:\n" + name
	masked := format.MaskedName + ": " + format.MaskedName
	// a name found by its hash has no place in the text, so each word is the mask
	for _, c := range []struct {
		of  string
		err error
		row string
	}{
		{"its error", &plugin.CallError{Code: plugin.CodeUnreadable, Path: path, Message: words}, "the plugin answered unreadable at " + masked},
		{"its answer, with a key after a line end", &plugin.AnswerError{Path: "/x/\n" + name, Why: words}, "the plugin's answer is not one at " + masked},
	} {
		t.Run(c.of, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedIdentity("0.1.0"), "2.5.0", "v1.0.0", map[string]string{"a.json": "{}\n"})
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) { return plugin.EntriesResponse{}, c.err }
			a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "a.json": "{}\n"}).OpenHistory
			w.SeedOutside("/names", hash+"\n")
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			said := fmt.Sprintf("%+v", got.NotChecked)
			if strings.Contains(said, name) {
				t.Errorf("the hashed name is said: %s", said)
			}
			if !strings.Contains(said, c.row) {
				t.Errorf("no row says %q, so the case says nothing: %s", c.row, said)
			}
		})
	}
}

// TestAMaskedGrantRefusalStillMatchesErrGrant: the refusal of a step's grant is
// an AnswerError that is also port.ErrGrant, and stays both once masked.
//
// Risk: the mask returns the AnswerError alone. Planted: no maskedGrant.
func TestAMaskedGrantRefusalStillMatchesErrGrant(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	got := coreapi.MaskCall(names, errors.Join(&plugin.AnswerError{Path: "/steps/0/program", Why: `names "zorbquux"`}, port.ErrGrant))
	answer, ok := errors.AsType[*plugin.AnswerError](got)
	if !ok || !errors.Is(got, port.ErrGrant) {
		t.Fatalf("MaskCall = %v: an AnswerError %v, ErrGrant %v, want both", got, ok, errors.Is(got, port.ErrGrant))
	}
	if want := `names "` + format.MaskedName + `"`; answer.Why != want {
		t.Errorf("Why = %q, want %q", answer.Why, want)
	}
}
