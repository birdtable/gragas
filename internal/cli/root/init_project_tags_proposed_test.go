package root

import (
	"encoding/json"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// signedInit is a run of init --kind project with args and nobody to ask, at
// the root of a repository that tracks a go.mod, over a release that says a
// go.mod shows its part std.
func signedInit(t *testing.T, args ...string) (*journalProcess, model.Root) {
	t.Helper()
	given := []string{"--rulebook", "demo", "--from", lineFrom, "--version", "1.0.0"}
	j, _ := releasedInit(t, nil, append(given, args...)...)
	j.sc.out.ReadBooks(coreapi.LoadQueries(), func(data []byte) (model.Book, bool) {
		var file struct{ Book *model.Book }
		if json.Unmarshal(data, &file) != nil || file.Book == nil {
			return model.Book{}, false
		}
		file.Book.Signs = []model.Sign{{Dimension: model.PartDimension, Tag: "std", Pattern: "**/go.mod"}}
		return *file.Book, true
	})
	root := j.sc.out.Seed("/w/repo", map[string]string{".git": gitFile, "go.mod": "module demo\n"})
	j.sc.out.SeedRepo(root, porttest.Repo{
		Index: map[string]string{"go.mod": "module demo\n"},
		Who:   &model.Identity{Name: "A Person", Email: "a@example.test"},
		Bases: noBaseRef(),
	})
	j.p.World.Tree = inFolder{j.p.World.Tree, "/w/repo"}
	return j, root
}

// TestInitApplyWithNoTagsNamedStopsAndGivesTheLine: with nobody to ask and no
// --tags, --apply writes nothing: it names the tags the files propose and ends
// on the line that names them, and that line makes the project.
// Risk: a project set up with parts nobody said yes to.
func TestInitApplyWithNoTagsNamedStopsAndGivesTheLine(t *testing.T) {
	t.Parallel()
	j, root := signedInit(t, "--apply")
	code := j.run()
	said := j.told() + sayOf(j)
	if _, pinned := j.sc.out.File(root, pinPath); code != exit.Usage || pinned {
		t.Fatalf("exit %d, pin written %v, want usage and no pin\n%s", code, pinned, said)
	}
	const why = "no --tags was named and nobody can be asked: the tracked files propose part:base,part:std; apply with --tags part:base,part:std"
	for _, want := range []string{why, "std: seen in go.mod"} {
		if !strings.Contains(said, want) {
			t.Errorf("init does not say %q\n%s", want, said)
		}
	}
	const flag = "--tags part:base --tags part:std"
	var line string
	for _, s := range j.sc.out.Shown {
		for _, b := range s.Blocks() {
			if c, ok := b.(model.Closing); ok && len(c.Next()) == 1 {
				line = c.Next()[0]
			}
		}
	}
	if !strings.HasPrefix(line, initProject+" ") || !strings.Contains(line, flag) {
		t.Fatalf("init ends on %q, want an init line with %q\n%s", line, flag, said)
	}
	words, err := splitLine(strings.TrimPrefix(line, initProject))
	if err != nil {
		t.Fatal(err)
	}
	again, _ := releasedInit(t, nil, words...)
	if code := again.run(); code != exit.Done || !strings.Contains(again.file(pinPath), "part:std") {
		t.Errorf("the line %q ends %d, want the project made with part:std\n%s", line, code, again.told())
	}
}

// TestInitSaysWhatItProposedInItsJSON: under --json, a plan for a project that
// named no tag holds what the files proposed, and one that named its tags holds
// no proposal.
// Risk: a program that cannot tell a proposal from an answer.
func TestInitSaysWhatItProposedInItsJSON(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		args     []string
		proposed []string
	}{
		"no tags named": {proposed: []string{"std: seen in go.mod"}},
		"tags named":    {args: []string{"--tags", "part:base,part:std"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			j, _ := signedInit(t, append([]string{"--json"}, c.args...)...)
			var out strings.Builder
			j.p.Stdout = &out
			code := j.run()
			var got struct {
				Data struct{ Proposed []string }
			}
			if err := json.Unmarshal([]byte(out.String()), &got); err != nil {
				t.Fatalf("exit %d: %v\n%s\n%s", code, err, out.String(), j.told())
			}
			if strings.Join(got.Data.Proposed, "; ") != strings.Join(c.proposed, "; ") {
				t.Errorf("exit %d, data.proposed is %q, want %q\n%s", code, got.Data.Proposed, c.proposed, out.String())
			}
		})
	}
}
