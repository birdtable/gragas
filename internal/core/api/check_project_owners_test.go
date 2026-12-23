package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestCheckHoldsAnExceptionForTheOwnerTheProjectNames: an exception at the
// path the owners file names is listed as given to it, in the text and the
// document, with a listed name masked; a line that holds nothing is said.
//
// Risk: the owners file read and never handed to the audit, or an owner
// applied that nobody can see. Planted: Input.Owners left out.
func TestCheckHoldsAnExceptionForTheOwnerTheProjectNames(t *testing.T) {
	t.Parallel()
	const name = "zorbquux" // the list tracked seeds
	off := false
	for claim, c := range map[string]struct {
		at                           string
		weaker, given, open, refused int
	}{
		"the owner":       {at: "own/" + name + ".go", given: 1},
		"another path":    {at: "a.go", weaker: 1},
		"no file there":   {at: "none.go", weaker: 1, open: 1},
		"a folder for it": {at: "own", weaker: 1, refused: 1},
	} {
		t.Run(claim, func(t *testing.T) {
			t.Parallel()
			w, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", map[string]string{
				"a.json": "{}\n", "a.go": "package p\n", "own/" + name + ".go": "package p\n",
			})
			l.Records.Owners = &model.ProjectOwners{Format: 1, Owners: []model.PlacedOwner{{Rule: "go.errors.1", Key: "k", At: c.at}}}
			book := releaseBook(testedAt("0.1.0"), "k")
			book["language/go/rules/errors.yaml"] = strings.Replace(book["language/go/rules/errors.yaml"], "severity: error,",
				"severity: error, owner: {what: the client, place: file, per: repository},", 1)
			w.Seed("/book", book)
			p := servedBy(w.World, l.Root, "a-lint", "1.0.0", "lint-a")
			p.Facts.ToolVersions = ">=2.0.0 <3.0.0"
			p.Facts.Programs = []plugin.Program{{Found: &plugin.ProgramFound{ID: "lint-a", Versions: ">=1.0.0", VersionArgv: []string{"--version"}}}}
			p.OnPlan = func(plugin.PlanRequest) (plugin.PlanResponse, error) { return plugin.PlanResponse{Final: true}, nil }
			p.Facts.Needs = []string{plugin.FeatureEntryExcept}
			severity := plugin.Severity("error")
			p.OnEntries = func(plugin.EntriesRequest) (plugin.EntriesResponse, error) {
				return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Severity: &severity,
					Except: []plugin.Except{{Files: []string{"own/" + name + ".go"}, On: &off}}}}}, nil
			}
			a.OpenHistory = tracked(t, w, l, map[string]string{"a.go": "package p\n", "own/" + name + ".go": "package p\n"}).OpenHistory
			got, err := checkIn(t, w, l, a)
			if err != nil {
				t.Fatal(err)
			}
			var weaker, refused int
			for _, f := range got.Findings {
				if strings.Contains(f.Msg, "is weaker than the rulebook's rule") {
					weaker++
				}
				if strings.Contains(f.Msg, "holds nothing") {
					refused++
				}
			}
			var open int
			for _, row := range got.NotChecked {
				if strings.Contains(row.Msg, "holds nothing") {
					open++
				}
			}
			if weaker != c.weaker || len(got.Given) != c.given || open != c.open || refused != c.refused {
				t.Fatalf("findings %+v, not checked %+v, given %q", got.Findings, got.NotChecked, got.Given)
			}
			doc := coreapi.ProjectDocOf(got, got.Word())
			if said := strings.Join(doc.Given, "\n"); len(doc.Given) != c.given || strings.Contains(said, name) {
				t.Errorf("the document gives %q", said)
			}
		})
	}
}
