package audit_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/birdtable/gragas/internal/core/audit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/model/plugin"
)

// TestAnExceptionIsHeldOnlyInsideTheNamedOwner: a ban switched off for the
// named owner alone is listed as given to it; every other reach stays a
// finding. Risk: an owner that opens more than its one place.
func TestAnExceptionIsHeldOnlyInsideTheNamedOwner(t *testing.T) {
	t.Parallel()
	off := false
	files := func(g ...string) plugin.Except { return plugin.Except{Files: g, On: &off} }
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"app/auth.ts", "app/b.ts", "app/retry/a.ts", "pkg/app/auth.ts"}}
	file := audit.Owned{Rule: "go.a.1", Key: "k", At: "app/auth.ts", Named: "app/auth.ts"}
	folder := audit.Owned{Rule: "go.a.1", Key: "k", At: "app/retry", Named: "app/retry", Folder: true}
	for claim, c := range map[string]struct {
		dir, owner string
		owned      audit.Owned
		except     plugin.Except
		given      bool
	}{
		"the file itself":                 {owner: "file", owned: file, except: files("app/auth.ts"), given: true},
		"the file through a star":         {owner: "file", owned: file, except: files("app/auth.t*")},
		"the file through all below":      {owner: "file", owned: file, except: files("**/auth.ts")},
		"another file":                    {owner: "file", owned: file, except: files("app/b.ts")},
		"one of two globs outside":        {owner: "file", owned: file, except: files("app/auth.ts", "app/b.ts")},
		"all but what is named":           {owner: "file", owned: file, except: plugin.Except{Outside: []string{"app/auth.ts"}, On: &off}},
		"a path that climbs":              {owner: "folder", owned: folder, except: files("app/retry/../b.ts")},
		"inside the folder":               {owner: "folder", owned: folder, except: files("app/retry/**"), given: true},
		"a folder for a one-file binding": {owner: "file", owned: folder, except: files("app/retry/**")},
		"a name the folder's name starts": {owner: "folder", owned: folder, except: files("app/retry*/**")},
		"the folder above":                {owner: "folder", owned: folder, except: files("app/**")},
		"from a config in a folder":       {dir: "pkg", owner: "file", owned: file, except: files("app/auth.ts")},
		"a config that reaches its owner": {dir: "app", owner: "file", owned: file, except: files("auth.ts"), given: true},
		"a binding with no owner":         {owned: file, except: files("app/auth.ts")},
		"an owner of another key":         {owner: "file", owned: audit.Owned{Rule: "go.a.1", Key: "other", At: "app/auth.ts"}, except: files("app/auth.ts")},
		"an owner of another rule":        {owner: "file", owned: audit.Owned{Rule: "go.a.2", Key: "k", At: "app/auth.ts"}, except: files("app/auth.ts")},
	} {
		t.Run(claim, func(t *testing.T) {
			t.Parallel()
			res := audit.Check(t.Context(), audit.Input{
				Repo: fstest.MapFS{"t.yml": {Data: []byte("x")}}, Dir: c.dir,
				Sources:  []audit.Source{{Tool: "t", Kind: audit.KindEntries, Files: []string{"t.yml"}}},
				Bindings: []audit.Binding{{Rule: "go.a.1", Tool: "t", Key: "k", Owner: c.owner}},
				Entries: func(string) (audit.EntriesCall, string, string) {
					return func(context.Context, plugin.PlanRequest) (plugin.EntriesResponse, error) {
						return plugin.EntriesResponse{Entries: []plugin.Entry{{Key: "k", On: true, Except: []plugin.Except{c.except}}}}, nil
					}, "1.0.0", ""
				},
				Against: func(_ audit.Binding, e plugin.Entry) (string, string) {
					if !e.On {
						return "is weaker: off", ""
					}
					return "", ""
				},
				Tracked: tracked, Owners: []audit.Owned{c.owned},
			})
			said := len(res.Findings) + len(res.Unmatched)
			if c.given && (said != 0 || len(res.Given) != 1 || !strings.Contains(res.Given[0].Missing, "given to "+c.owned.Named)) {
				t.Errorf("findings %v, unmatched %v, given %v", res.Findings, res.Unmatched, res.Given)
			}
			if !c.given && (said != 1 || len(res.Given) != 0) {
				t.Errorf("findings %v, unmatched %v, given %v", res.Findings, res.Unmatched, res.Given)
			}
		})
	}
}

// TestAnOwnersLineHoldsOnlyWhatTheBindingGives: a line holds where its rule
// is in force, its binding names an owner and a tracked place stands there.
func TestAnOwnersLineHoldsOnlyWhatTheBindingGives(t *testing.T) {
	t.Parallel()
	tracked := audit.TrackedFiles{Known: true, Paths: []string{"svc/app/auth.ts", "svc/app/retry/a.ts", "svc/link"}}
	bindings := []audit.Binding{
		{Rule: "go.a.1", Tool: "t", Key: "file", Owner: model.PlaceFile},
		{Rule: "go.a.1", Tool: "t", Key: "folder", Owner: model.PlaceFolder},
		{Rule: "go.a.1", Tool: "t", Key: "none"},
	}
	for claim, c := range map[string]struct {
		key, at, why    string
		finding, folder bool
	}{
		"a file":                      {key: "file", at: "app/auth.ts"},
		"a folder where one is given": {key: "folder", at: "app/retry", folder: true},
		"a file where a folder may":   {key: "folder", at: "app/auth.ts"},
		"a folder where a file is":    {key: "file", at: "app/retry", why: "it is a folder", finding: true},
		"no tracked file":             {key: "file", at: "app/none.ts", why: "no tracked file"},
		"a link":                      {key: "file", at: "link", why: "symbolic link"},
		"a binding with no owner":     {key: "none", at: "app/auth.ts", why: "no one place"},
		"a key nothing binds":         {key: "other", at: "app/auth.ts", why: "no rule in force"},
	} {
		held, refused := audit.PlaceOwners([]model.PlacedOwner{{Rule: "go.a.1", Key: c.key, At: c.at}}, bindings, "svc", tracked,
			func(p string) bool { return p == "svc/link" })
		if c.why == "" {
			want := []audit.Owned{{Rule: "go.a.1", Key: c.key, At: "svc/" + c.at, Named: c.at, Folder: c.folder}}
			if !slices.Equal(held, want) || len(refused) != 0 {
				t.Errorf("%s: held %+v, refused %+v", claim, held, refused)
			}
			continue
		}
		if len(held) != 0 || len(refused) != 1 || !strings.Contains(refused[0].Why, c.why) || refused[0].Finding != c.finding {
			t.Errorf("%s: held %+v, refused %+v", claim, held, refused)
		}
	}
}
