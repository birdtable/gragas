package root

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/port"
)

// TestReleaseTagWithoutAGitInTheSettingsIsNotReady: the settings name no
// git, so no tag can be made; the ending names programs.git and GRAGAS_GIT,
// and not PATH, and the run asks the repository nothing. Planted failure:
// tagWorld going on with no History.
func TestReleaseTagWithoutAGitInTheSettingsIsNotReady(t *testing.T) {
	t.Parallel()
	j := newJournal(t, map[string]string{"rulebook.yaml": "format: 3\nname: example\nversion: 1.0.0\n"}, "release", "tag", "../out/1.0.0", "--apply")
	j.p.History = func(string) (port.History, error) { return nil, ErrNoGit }
	if code := j.run(); code != exit.NotReady {
		t.Fatalf("exit %d; want not ready\n%s", code, j.told())
	}
	if got := sayOf(j); !strings.Contains(got, "programs.git") || !strings.Contains(got, "GRAGAS_GIT") || strings.Contains(got, "PATH") {
		t.Errorf("the ending does not name programs.git and GRAGAS_GIT alone: %q", got)
	}
}

// TestAReleaseTagsDocumentSaysWhatTheNamesListWasAskedOf: under --json, in the
// dry run and in the apply, release tag says what the names list was asked of,
// or that the names check did not run, and hides what the screen hides. A
// folder that holds a listed name is still refused.
//
// Risk: a job that keeps the document takes a tag for one the list was asked
// of. Planted: no document data, and the values given as the plan holds them.
func TestAReleaseTagsDocumentSaysWhatTheNamesListWasAskedOf(t *testing.T) {
	t.Parallel()
	const typed = "/out/a/1.2.0"
	for name, c := range map[string]struct {
		list, names, tag string
		refused          bool
	}{
		"no list":                   {list: "", names: "the names check did not run: no names list was given", tag: "v1.2.0"},
		"a list that names nothing": {list: "elsewhere\n", names: "not judged", tag: "v1.2.0"},
		"a list that hides the tag": {list: "^v1\\.2\\.0$\n", names: "not judged", tag: "<name>"},
		"a name in the folder":      {list: "go\\.errors\\.1\n", refused: true},
	} {
		for _, mode := range [][]string{{"--json"}, {"--apply", "--json"}} {
			t.Run(name+" "+strings.Join(mode, " "), func(t *testing.T) {
				t.Parallel()
				made := releasing(t, "/out/a", "release", "--releases", "/out/a", "--apply")
				if code := made.run(); code != exit.Done {
					t.Fatalf("control: release ends %d\n%s", code, made.told())
				}
				at, err := made.p.World.Tree.OpenIn(typedRoot, "1.2.0")
				if err != nil {
					t.Fatal(err)
				}
				made.p.Args = slices.Concat([]string{"release", "tag", typed}, mode)
				r := typedAs(made.journalProcess, typed, at)
				var code int
				var said string
				if c.list == "" {
					code = r.run()
					said = r.out.String()
				} else {
					code, said = saidIn(t, r, c.list)
				}
				want := ended(mode)
				if c.refused {
					want = exit.Refused
				}
				if code != want {
					t.Fatalf("exit %d, want %d:\n%s", code, want, said)
				}
				// the tag made is the plan's, never as the document says it
				tags, err := made.p.World.History.Tags(t.Context(), made.root)
				if err != nil {
					t.Fatal(err)
				}
				if tagged := !c.refused && slices.Contains(mode, "--apply"); tagged != (len(tags) == 1 && tags[0].Name == "v1.2.0") || !tagged && len(tags) != 0 {
					t.Errorf("the repository holds the tags %+v, want v1.2.0 alone: %t", tags, tagged)
				}
				var data coreapi.TagReport
				got := coreapi.Result{Data: &data}
				if err := json.Unmarshal([]byte(r.out.String()), &got); err != nil {
					t.Fatalf("%v in:\n%s", err, said)
				}
				if c.refused {
					if data != (coreapi.TagReport{}) || !strings.Contains(said, "a name on the names list stands in the release folder") || strings.Contains(said, "go.errors.1") {
						t.Errorf("want a refusal with no report, no name and no path:\n%s", said)
					}
					return
				}
				if !strings.Contains(data.Names, c.names) || data.Tag != c.tag || data.Folder == "" || data.Fingerprint == "" {
					t.Errorf("the document holds %+v, want names %q and tag %q", data, c.names, c.tag)
				}
			})
		}
	}
}
