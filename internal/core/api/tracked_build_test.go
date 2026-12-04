package coreapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// filesFail is a History whose tracked files cannot be read.
type filesFail struct {
	port.History
	err error
}

func (f filesFail) Files(context.Context, model.Root, string) ([]model.Entry, error) {
	return nil, f.err
}

// TestACommittedRulesJSONCannotBeCalledABuildOutput: a committed_generated
// that leaves out rules.json while the repository tracks it is a finding at
// the key's line, so a tracked file is not called a build output while it lands
// as committed. A history that cannot be read, or none at all, is a notice and no
// finding. Risk: one line in rulebook.yaml lets a hand-edited rules.json
// through as if it were generated.
func TestACommittedRulesJSONCannotBeCalledABuildOutput(t *testing.T) {
	t.Parallel()
	identity := bookIdentity + "committed_generated: [ids.lock]\n"
	files := map[string]string{"book/rulebook.yaml": identity, "book/structure.yaml": bookStructure, "book/language/go/rules/errors.yaml": bookRules, "book/rules.json": "{}\n"}
	for _, tc := range []struct {
		name    string
		index   map[string]string // the files the repository tracks
		noGit   bool
		fails   bool // the history's files cannot be read
		finding bool
	}{
		{name: "rules.json tracked", index: map[string]string{"book/rules.json": "{}"}, finding: true},
		{name: "rules.json not tracked", index: map[string]string{"book/rulebook.yaml": ""}},
		{name: "no git", noGit: true},
		{name: "files cannot be read", fails: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/rules.schema.json")
			root := w.Seed("tracked", files)
			w.SeedRepo(root, porttest.Repo{Index: tc.index})
			p := w.Ports()
			switch {
			case tc.noGit: // the port is filled and answers that there is no git
				p.History = filesFail{p.History, port.ErrUnavailable}
			case tc.fails:
				p.History = filesFail{p.History, errors.New("the index could not be read")}
			}
			rep, err := coreapi.LoadBook(t.Context(), p, root)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, f := range rep.Findings {
				if strings.Contains(f.Msg, "committed_generated calls rules.json") {
					got = append(got, f.Fix)
					if f.Line == 0 {
						t.Errorf("finding with no line: %+v", f)
					}
				}
			}
			switch {
			case tc.finding && (len(got) != 1 || !strings.Contains(got[0], "stop tracking book/rules.json")):
				t.Errorf("findings %q, want one that says to list it or stop tracking it", got)
			case !tc.finding && len(got) != 0:
				t.Errorf("findings %q, want none", got)
			}
		})
	}
}
