package root

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// answering is a plugin's operation, in the form of on, that always answers
// document.
func answering[Q, A any](t *testing.T, _ func(Q) (A, error), document string) func(Q) (A, error) {
	t.Helper()
	var out A
	if err := json.Unmarshal([]byte(document), &out); err != nil {
		t.Fatal(err)
	}
	return func(Q) (A, error) { return out, nil }
}

// holdsAll is whether each of want is in all.
func holdsAll(all, want []string) bool {
	return !slices.ContainsFunc(want, func(s string) bool { return !slices.Contains(all, s) })
}

// releasingNamed is a release of a rulebook under the names list list, whose
// folder, whose one checker and whose plugin's note each hold presetNamed, the
// note behind a character that is escaped.
func releasingNamed(t *testing.T, list string, args ...string) *typedRun {
	t.Helper()
	const typed, checker = "/out/" + presetNamed, "/owner/" + presetNamed
	r := releasing(t, typed, slices.Concat([]string{"release", "--releases", typed, "--checker", presetNamed + "=" + checker}, args)...)
	w := r.sc.out
	w.Seed(checker, map[string]string{"index.js": "export default {}\n"})
	p := porttest.NewStandinPlugin()
	p.Facts.Tool, p.Facts.Extends = "golangci-lint", true
	if err := json.Unmarshal([]byte(`{"path":"standin.conf","mark":true}`), &p.Facts.Preset); err != nil {
		t.Fatal(err)
	}
	p.OnPreset = answering(t, p.OnPreset, `{"files":[{"path":"standin.conf","text":"a\n"}],"notes":["see \u202e`+presetNamed+`"]}`)
	ref, sum := model.PluginRef{Name: "standin", Version: "1.0.0"}, "sha256:"+model.Digest(strings.Repeat("c2", 32))
	w.PluginsOf().Install(string(r.root), ref, p)
	w.SeedBundles(string(r.root), map[model.PluginRef]model.PluginBundle{ref: {Locked: sum, Read: sum}})
	names := filepath.Join(t.TempDir(), "names")
	w.SeedOutside(names, list)
	r.p.Config.NamesFile = names
	return r
}

// TestAReleasesAnswerHidesAListedName: what release says of its folder, of the
// owner's inputs, of each file and of a plugin's note, on the screen and in the
// document, hides a listed name, and the folder is written at the name typed. A
// line to type that holds one is not given, with the reason. The private record
// of the run holds each path as it is. A list that cannot be read ends
// the run not ready, with nothing of the answer said and no folder written.
//
// Risk: a private name read from a release's screen or from the document a job
// keeps, a line to paste that names no real folder, and a folder that stands
// with no records. Planted: the plan drawn and answered as it was made, the line
// given masked, a record of the run that names no real file, and an unread list
// first seen when the records are written.
func TestAReleasesAnswerHidesAListedName(t *testing.T) {
	t.Parallel()
	for list, unread := range map[string]bool{endingsList + "history\n": false, "(\n": true} {
		for _, mode := range modes() {
			t.Run(strings.Join(mode, " ")+map[bool]string{true: ", unread"}[unread], func(t *testing.T) {
				t.Parallel()
				r := releasingNamed(t, list, mode...)
				code := r.run()
				all := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(r.told() + sayOf(r.journalProcess) + r.out.String())
				want, says := ended(mode), []string{}
				folder := filepath.FromSlash("/out/<name>/1.2.0")
				document := slices.Contains(mode, "--json")
				switch {
				case unread:
					want, says = exit.NotReady, []string{"the names file"}
				case document:
					says = append(says, "checkers/<name>/index.js", "/owner/<name>")
				default:
					says = append(says, folder, "checkers/<name>/ from /owner/<name> at ", "golangci-lint says: ")
				}
				if want == exit.Declined {
					says = append(says, "the command that applies it holds a name on the names list and is not given")
				}
				shown, kept := []string{"make " + folder, "write <name>.jsonl"}, []string{"make " + filepath.FromSlash("/out/"+presetNamed+"/1.2.0"), "write history.jsonl"}
				if want == exit.Done {
					if !document {
						says = append(says, "wrote "+folder+" at t2:")
					}
					if len(r.log.Runs) != 1 || !holdsAll(r.log.Runs[0].Changes, kept) {
						t.Errorf("the run's record is %+v, want %q in it", r.log.Runs, kept)
					}
				}
				if code != want || strings.Contains(all, presetNamed) || strings.Contains(all, "--releases") {
					t.Errorf("exit %d, want %d; %q or a line to type is said:\n%s", code, want, presetNamed, all)
				}
				for _, s := range says {
					if !strings.Contains(all, s) {
						t.Errorf("%q is not said:\n%s", s, all)
					}
				}
				made, err := r.p.World.Tree.List(typedRoot, "", model.Every)
				if err != nil || (len(made) > 0) != (want == exit.Done) {
					t.Errorf("the folder of releases holds %d entries, %v, after exit %d", len(made), err, code)
				}
				if !document {
					return
				}
				var data coreapi.ReleaseReport
				got := coreapi.Result{Data: &data}
				if err := json.Unmarshal([]byte(r.out.String()), &got); err != nil {
					t.Fatalf("%v in:\n%s", err, all)
				}
				if want == exit.Done && (!holdsAll(got.Changes, shown) || strings.Contains(strings.Join(got.Changes, "\n"), "history")) {
					t.Errorf("the document's changes are %q, want %q in them", got.Changes, shown)
				}
				if unread {
					folder = ""
				}
				if data.Folder != folder || want == exit.Done && !strings.HasPrefix(got.Msg, "wrote "+folder+" at t2:") {
					t.Errorf("the document's folder is %q, want %q, and it says %q", data.Folder, folder, got.Msg)
				}
			})
		}
	}
}

// TestAReleasesLineToTypeIsNotGivenWithAListedName: a dry run whose words hold
// a listed name gives no line to type, on the screen and in the document, and
// says why: a line of the list that is one part of a folder and no more, a name
// that quoting splits, and a checker's name or its folder's. Words with none
// are given.
//
// Risk: the answer hides a part of the folder and the line under it says which.
// Planted: the line alone asked for, each word asked for whole, and the
// checker's two sides asked for as one.
func TestAReleasesLineToTypeIsNotGivenWithAListedName(t *testing.T) {
	t.Parallel()
	const anchored = "^zorblax$\n"
	for _, c := range []struct {
		name, list, typed, checker, dir string
		given                           bool
	}{
		{"one part of a folder", anchored, "/out/zorblax", "a", "/owner/a", false},
		{"a name that quoting splits", "zor'blax\n", "/out/zor'blax", "a", "/owner/a", false},
		{"a checker's name", anchored, "/out", "zorblax", "/owner/a", false},
		{"a part of a checker's folder", anchored, "/out", "a", "/owner/zorblax", false},
		{"no listed name", anchored, "/out/zorblaxes", "a", "/owner/a", true},
	} {
		for _, mode := range [][]string{nil, {"--json"}} {
			t.Run(strings.Join(append([]string{c.name}, mode...), " "), func(t *testing.T) {
				t.Parallel()
				r := releasing(t, c.typed, slices.Concat([]string{"release", "--releases", c.typed, "--checker", c.checker + "=" + c.dir}, mode)...)
				r.sc.out.Seed(c.dir, map[string]string{"index.js": "export default {}\n"})
				names := filepath.Join(t.TempDir(), "names")
				r.sc.out.SeedOutside(names, c.list)
				r.p.Config.NamesFile = names
				code := r.run()
				all := r.told() + sayOf(r.journalProcess) + r.out.String()
				if code != exit.Declined || strings.Contains(all, "--releases") != c.given ||
					strings.Contains(all, "holds a name on the names list and is not given") == c.given {
					t.Errorf("exit %d, want %d, and a line to type: %t, or the reason:\n%s", code, exit.Declined, c.given, all)
				}
				if !c.given && strings.Contains(all, "blax") {
					t.Errorf("the name is said:\n%s", all)
				}
			})
		}
	}
}

// TestAReleaseThatChangesNothingHidesTheVersionBefore: a run with nothing to
// release says the version it was held against as the names list lets it be
// said, on the screen and in the document.
//
// Risk: a line of the list that is a version and no more finds nothing in the
// finished sentence. Planted: the version given as the plan holds it.
func TestAReleaseThatChangesNothingHidesTheVersionBefore(t *testing.T) {
	t.Parallel()
	const before = "/before"
	first := releasing(t, "/out", "release", "--releases", "/out", "--apply")
	if code := first.run(); code != exit.Done {
		t.Fatalf("control: the first release ends %d:\n%s", code, first.told())
	}
	made, err := first.p.World.Tree.List(typedRoot, "1.2.0", model.Every)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, e := range made {
		if body, ok := first.sc.out.File(typedRoot, e.Path); ok {
			files[strings.TrimPrefix(e.Path, "1.2.0/")] = body
		}
	}
	for _, mode := range [][]string{nil, {"--json"}} {
		r := releasing(t, "/out", append([]string{"release", "--releases", "/out", "--previous", before}, mode...)...)
		r.sc.out.Seed(before, files)
		r.sc.out.SeedSchemas("v2/document-trials.schema.json")
		names := filepath.Join(t.TempDir(), "names")
		r.sc.out.SeedOutside(names, "^1\\.2\\.0$\n")
		r.p.Config.NamesFile = names
		code := r.run()
		all := strings.NewReplacer(`\u003c`, "<", `\u003e`, ">").Replace(r.told() + sayOf(r.journalProcess) + r.out.String())
		if code != exit.Done || !strings.Contains(all, "nothing changed since <name>") {
			t.Errorf("%q: exit %d, want %d and the version hidden:\n%s", mode, code, exit.Done, all)
		}
	}
}
