package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheReleaseHoldsACheckerForEachRowAndNoOther: --checkers names a folder
// with one folder for each row of checkers.jsonl. A rulebook that holds
// checkers and is given none, a row with no folder, a folder with no row and a
// loose file are each refused. The row go-analyzers is the folder
// --go-analyzers names, and each of the two is refused without the other.
// Risk: a release that names a checker it does not hold, or holds code nobody
// named.
func TestTheReleaseHoldsACheckerForEachRowAndNoOther(t *testing.T) {
	t.Parallel()
	const row = `{"name":"house","publisher":"team"}` + "\n"
	const ga = `{"name":"go-analyzers","publisher":"team"}` + "\n"
	for how, c := range map[string]struct {
		book, built map[string]string
		given       bool
		analyzers   bool
		says        string // "" for one that holds
	}{
		"a folder for the row":        {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x"}, true, false, ""},
		"no checkers at all":          {map[string]string{"rulebook.json": "{}\n"}, nil, false, false, ""},
		"rows and no folder given":    {map[string]string{"checkers.jsonl": row}, nil, false, false, "no --checkers folder"},
		"code and no folder given":    {map[string]string{"checkers/house/main.go": "x"}, nil, false, false, "no --checkers folder"},
		"a row with no folder":        {map[string]string{"checkers.jsonl": row}, map[string]string{"other/run.wasm": "x"}, true, false, "holds no files of it"},
		"a folder with no row":        {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x", "other/run.wasm": "x"}, true, false, "which no row"},
		"a file beside the folders":   {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x", "run.wasm": "x"}, true, false, "holds the file run.wasm"},
		"a row that names no folder":  {map[string]string{"checkers.jsonl": `{"name":"../x"}` + "\n"}, map[string]string{"house/run.wasm": "x"}, true, false, "names no checker"},
		"the analyzers beside a row":  {map[string]string{"checkers.jsonl": row + ga}, map[string]string{"house/run.wasm": "x"}, true, true, ""},
		"the analyzers alone":         {map[string]string{"checkers.jsonl": ga, "checkers/go-analyzers/go.mod": "m"}, nil, false, true, ""},
		"their row and no folder":     {map[string]string{"checkers.jsonl": ga, "checkers/go-analyzers/go.mod": "m"}, nil, false, false, "no --go-analyzers folder"},
		"their folder and no row":     {map[string]string{"checkers.jsonl": row}, map[string]string{"house/run.wasm": "x"}, true, true, "no row of checkers.jsonl is named"},
		"their folder below checkers": {map[string]string{"checkers.jsonl": row + ga}, map[string]string{"house/run.wasm": "x", "go-analyzers/a.go": "x"}, true, true, "not here"},
	} {
		w := porttest.NewWorld(t)
		root := w.Seed("/book", c.book)
		dir := ""
		if c.given {
			dir = string(w.Seed("/built", c.built))
			// the fake opens a folder it was seeded with and no other
			for at, data := range c.built {
				if name, file, below := strings.Cut(at, "/"); below {
					w.Seed(dir+"/"+name, map[string]string{file: data})
				}
			}
		}
		analyzers := ""
		if c.analyzers {
			analyzers = string(w.Seed("/analyzers", map[string]string{"a.go": "package a\n"}))
		}
		folders, code, err := compiledCheckers(context.Background(), w.Ports(), root, "", dir, analyzers)
		if c.says != "" {
			refused, ok := errors.AsType[*release.Refusal](err)
			if !ok || !strings.Contains(refused.Msg, c.says) {
				t.Errorf("%s: %v, want it refused saying %q", how, err, c.says)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", how, err)
			continue
		}
		// each checker is listed once with a digest, and the analyzers are no
		// folder of the answer, which the owner's inputs write
		var listed []string
		for _, r := range code {
			if !release.IsDigest(r.Digest) {
				t.Errorf("%s: %s has the digest %q", how, r.Name, r.Digest)
			}
			listed = append(listed, r.Name)
		}
		var want, built []string
		if c.analyzers {
			want = []string{GoAnalyzers}
		}
		if c.given {
			want, built = append(want, "house"), []string{dir + "/house"}
		}
		var got []string
		for _, f := range folders {
			got = append(got, f.Dir)
		}
		if !slices.Equal(listed, want) || !slices.Equal(got, built) {
			t.Errorf("%s: lists %v and writes %v, want %v and %v", how, listed, got, want, built)
		}
	}
}
