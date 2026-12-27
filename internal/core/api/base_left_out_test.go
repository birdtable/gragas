package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// TestBasePartsLeftOutAreNamed: --parts is the whole list, so init's plan and
// check say which base parts the pin does not follow, and nothing where it
// follows them all. It is said, and no end word changes.
// Planted failure: the project loses the rules every project follows and is
// not told.
func TestBasePartsLeftOutAreNamed(t *testing.T) {
	t.Parallel()
	const said = "base parts the pin does not follow"
	for name, c := range map[string]struct {
		parts []string
		want  string
	}{
		"one left out": {[]string{"std"}, said + ", so none of their rules applies: base"},
		"all followed": {[]string{"base", "std"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w, root, f := placingWorld(t, placingRelease(t))
			root = w.Seed(string(root), map[string]string{".git": "gitdir: elsewhere\n"})
			hosted(w, root)
			f.Parts = c.parts
			done := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
			if done.Word != model.Done {
				t.Fatalf("set up ends %s: %+v, %v", done.Word, done.Refusal, done.Cause)
			}
			var planned []string
			for _, s := range done.Plan.Sections {
				for _, line := range s.Lines {
					if strings.HasPrefix(line, said) {
						planned = append(planned, line)
					}
				}
			}
			if got := strings.Join(planned, "; "); got != c.want {
				t.Errorf("the plan says %q, want %q", got, c.want)
			}
			ask := asked()
			ask.Files = coreapi.ProjectNames{Lock: ".gragas/lock.json"}
			ask.Releases = coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema, Fetch: true}
			got, err := coreapi.CheckProjectAt(t.Context(), w.Ports(), string(root), ".gragas/pin.json", ask)
			if err != nil {
				t.Fatal(err)
			}
			var rows []string
			for _, n := range got.NotChecked {
				if strings.HasPrefix(n.Msg, said) {
					rows = append(rows, n.Msg)
				}
			}
			if row := strings.Join(rows, "; "); (c.want == "") != (row == "") || !strings.HasPrefix(row, c.want) {
				t.Errorf("check says %q, want %q", row, c.want)
			}
		})
	}
}
