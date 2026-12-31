package coreapi_test

import (
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
)

// Planted failure: a folder read in place of a release, by the pin or by
// --try-rulebook, gives a private rulebook's text to a project not marked.
func TestAFolderOfAPrivateRulebookGivesNoText(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct{ pin, try string }{
		"a folder pin":   {onePin(`"name":"example","source":"book"`, `"part:go"`), ""},
		"--try-rulebook": {onePin(`"name":"example","source":"`+bookFrom+`","version":"1.1.0"`, `"part:go"`), "/tried"},
	} {
		for marked, m := range map[string]struct {
			mark  string
			shown bool
		}{
			"not marked": {"", false},
			"marked":     {`"private":true,`, true},
		} {
			w := tableWorld(t)
			w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/sources.schema.json")
			book := projBook(goRules(changed(rule("go.errors.1", "active", "task", "gate"), func(r *model.Rule) {
				r.Statement = marker + " says this"
			})), func(b *model.Book) { b.Identity.Private = true })
			w.Seed("/tried", book)
			files := map[string]string{".git": "gitdir: elsewhere\n", ".gragas/pin.json": strings.Replace(c.pin, "{", "{"+m.mark, 1)}
			if c.try != "" {
				files[".gragas/lock.json"] = lockOfRelease("1.1.0", "sha256:"+strings.Repeat("0", 64), "sha256:"+strings.Repeat("1", 64))
			}
			for at, data := range book {
				files["book/"+at] = data
			}
			root := w.Seed("/proj", files)
			ask := coreapi.ProjectAsk{Today: today, Engine: "v1.0.0", Unreleased: c.try,
				Files:    coreapi.ProjectNames{Lock: lockPath, Holds: holdsName, State: ".gragas/state.json"},
				Releases: coreapi.Releases{Cache: releasesCache, Contracts: w.Ports().Schema},
				Readers:  coreapi.Readers{Words: coreapi.ShippedWords()}}
			got, err := coreapi.ExplainProject(t.Context(), w.Ports(), string(root), pinFile, []string{"go.errors.1"}, ask)
			if err != nil {
				t.Fatalf("%s, %s: %v", name, marked, err)
			}
			if said := printed(t, got); strings.Contains(said, marker) != m.shown {
				t.Errorf("%s, %s: explain says %.400s", name, marked, said)
			}
		}
	}
}
