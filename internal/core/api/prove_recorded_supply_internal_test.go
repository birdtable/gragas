package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestTheRowOfAnExampleReadsItsManifestsFromItsSide reads the row of one side of an example pair, whose files are the
// project: its manifests and its list.
//
// Risk: an example shows a rule by files it does not hold, or one that can't be read passes as one that holds nothing.
//
// boundary: maxManifestBytes
func TestTheRowOfAnExampleReadsItsManifestsFromItsSide(t *testing.T) {
	t.Parallel()
	const line = `{"checks":[{"command":"shelf ages","recorded":{"private":"private.txt"},"rule":"go.errors.1","wired":{"file":".husky/pre-push"}}],"format":1}` + "\n"
	atBound := strings.Repeat("a", maxManifestBytes)
	for name, c := range map[string]struct {
		file, data, refused string
	}{
		"as it is":                      {},
		"no list":                       {"private.txt", "", `"private.txt", which the example's row names, is no file of the example`},
		"a list with an empty line":     {"private.txt", "a\n\nb\n", "a list the row names"},
		"a manifest that can't be read": {"package.json", "[]", "package.json"},
		"a manifest at the bound":       {"package.json", atBound, ""},
		"a manifest that is too large":  {"package.json", strings.Repeat("a", maxManifestBytes+1), `"package.json" is too large to read`},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			w.SeedRequires("package.json", []byte("{}"), model.DependencyManifest{Name: "own", Ecosystem: model.EcosystemNode,
				Requires: []model.Requirement{{Name: "left", From: model.FromRegistry}}})
			w.SeedRequires("package.json", []byte(atBound), model.DependencyManifest{Name: "own", Ecosystem: model.EcosystemNode})
			held := map[string]string{exampleChecks: line, "package.json": "{}", "private.txt": "a.test/a\n",
				"testdata/package.json": "x"}
			if c.file != "" {
				held[c.file] = c.data
			}
			var side []model.File
			for p, data := range held {
				if data != "" {
					side = append(side, model.File{Path: p, Data: []byte(data)})
				}
			}
			rows, err := exampleRows(w.Ports().Dependencies)("go.errors.1", "dependency-health", side)
			if c.refused != "" {
				if err == nil || !strings.Contains(err.Error(), c.refused) {
					t.Errorf("got %+v and %v, want a refusal that says %q", rows, err, c.refused)
				}
				return
			}
			if err != nil || len(rows) != 1 || len(rows[0].Facts.Manifests) != 1 {
				t.Fatalf("got %+v and %v, want one row with one manifest", rows, err)
			}
			facts := rows[0].Facts
			if got := facts.Manifests[0]; got.File.Path != "package.json" || facts.Private.Len() != 1 {
				t.Errorf("the manifest %+v and %d private, want it and one", got, facts.Private.Len())
			}
		})
	}
}

// TestManifestsAreSummedBeforeAnyIsRead sums the sizes a tree lists, the project's and the rest of the tree's together.
//
// Risk: a repository of many large manifests is held in memory whole before anything bounds it.
//
// boundary: maxManifestsTotal
func TestManifestsAreSummedBeforeAnyIsRead(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		judge       string
		own, beside int64
		refused     bool
	}{
		"at the bound":                         {"dependency-health", maxManifestsTotal - 1, 1, false},
		"over it by the project's":             {"dependency-health", maxManifestsTotal + 1, 0, true},
		"over it by the two together":          {"dependency-health", maxManifestsTotal, 1, true},
		"a judge that does not read the rest":  {"module-lag", maxManifestsTotal, 1, false},
		"over it, for a judge of modules' lag": {"module-lag", maxManifestsTotal + 1, 0, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			reads, errRead := 0, errors.New("read")
			files := rowFiles{
				folder: "sub",
				entries: map[string]model.Entry{
					"sub/go.mod": {Size: c.own}, "go.mod": {Size: c.beside}, "list.txt": {Size: 1},
				},
				blobs: func([]string) ([][]byte, error) { reads++; return nil, errRead },
			}
			_, err := files.facts(c.judge, &model.HeldRecorded{Private: "list.txt"})
			no, refused := errors.AsType[*notReadFile](err)
			if refused != c.refused || refused && (reads > 0 || !strings.Contains(no.why, "over 64 MiB together")) || !refused && !errors.Is(err, errRead) {
				t.Errorf("got %v after %d reads, want refused %v before any", err, reads, c.refused)
			}
		})
	}
}
