package root

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/exit"
	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// opensAs is a tree that opens each folder of typed as the root at, as a system
// does whose folders may have any name.
type opensAs struct {
	port.Tree
	typed []string
	at    model.Root
}

func (o opensAs) Open(dir string) (model.Root, error) {
	if slices.Contains(o.typed, dir) {
		return o.at, nil
	}
	return o.Tree.Open(dir)
}

// typedRoot is the root the world holds for the folder a test types: its own
// path has the part no answer may hold, as a system's has.
const typedRoot = "/typed/made-up"

// typedFolders are the folders the tests type, each with whether an answer
// names it and whether a record keeps it.
func typedFolders() map[string]struct{ shown, kept bool } {
	return map[string]struct{ shown, kept bool }{
		"/out/made-up":                      {true, true},
		"made-up/@team/p":                   {false, true},
		"someone:made-up@host.example/r":    {},
		"made-up@host.example/r":            {},
		"https://made-up@host.example/r":    {},
		"https://some:made-up@host.example": {},
	}
}

// modes are the ways each command is run.
func modes() [][]string { return [][]string{nil, {"--json"}, {"--apply"}, {"--apply", "--json"}} }

// below is every file of the folder dir on disk, by slash path.
func below(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	base := os.DirFS(dir)
	err := fs.WalkDir(base, ".", func(p string, d fs.DirEntry, err error) error {
		if d != nil && d.Name() == "node_modules" {
			return fs.SkipDir
		}
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(base, p)
		out[p] = string(b)
		return err
	})
	if err != nil || len(out) == 0 {
		t.Fatalf("%s: %d files, %v", dir, len(out), err)
	}
	return out
}

// releasing is a run in a rulebook that a release can be made of, where typed
// opens as a folder.
func releasing(t *testing.T, typed string, args ...string) *typedRun {
	t.Helper()
	return releasingOver(t, typed, nil, args...)
}

// releasingOver is releasing with more among the rulebook's files.
func releasingOver(t *testing.T, typed string, more map[string]string, args ...string) *typedRun {
	t.Helper()
	return releasingBook(t, typed, func(files map[string]string) {
		maps.Copy(files, more)
		noParent(t, files)
	}, args...)
}

// noParent makes the base fixture in files a rulebook of its own: a release of
// an overlay reads its parent's, and most runs are not of that.
func noParent(t *testing.T, files map[string]string) {
	t.Helper()
	const rules, tightens = "language/go/rules/errors.jsonl", `,"tightens":"std.errors.1"`
	id := files[rulebookFile]
	from, to := strings.Index(id, `  "extends": [`), strings.Index(id, `  "imports": [`)
	if from < 0 || to < from || !strings.Contains(id, `"kind": "overlay"`) || !strings.Contains(files[rules], tightens) {
		t.Fatal("the base fixture is no longer the overlay whose parent this takes away")
	}
	files[rulebookFile] = strings.Replace(id[:from]+id[to:], `"kind": "overlay"`, `"kind": "base"`, 1)
	files[rules] = strings.Replace(files[rules], tightens, "", 1)
}

// releasingBook is releasing with the rulebook's files changed by edit.
func releasingBook(t *testing.T, typed string, edit func(files map[string]string), args ...string) *typedRun {
	t.Helper()
	files := below(t, "../../host/assets/fixture/base")
	const layout = "language/go/rules/layout.jsonl"
	files[layout] = strings.Replace(files[layout], `"entry":"wrapcheck","value":false`, `"entry":"unused","value":false`, 1)
	delete(files, "rulemap/fixture-other.json")
	// a release holds the built code of each checker the book holds
	files["checkers.jsonl"] = checkerRow(t, "wrapcheck-plugin")
	if len(args) > 0 && args[0] == "release" {
		// as the checkout holds what seedBuilt gives, and no binding names the
		// checker: the fixture holds no proof a release would take for one
		files["checkers/wrapcheck-plugin/built.js"] = "built\n"
		const bound, named = "language/go/rules/errors.jsonl", `,"checker":"wrapcheck-plugin"`
		if strings.Count(files[bound], named) != 1 {
			t.Fatalf("%s no longer holds the binding that names a checker", bound)
		}
		files[bound] = strings.Replace(files[bound], named, "", 1)
	}
	edit(files)
	// the rows below need no review, which this gragas records none of, and a
	// release from a book kept as tables asks a gragas that reads them
	files[rulebookFile] = strings.NewReplacer(`"checker_second_reviewer": true`, `"checker_second_reviewer": false`,
		`"min_engine": "0.9.0"`, `"min_engine": "0.13.0"`).Replace(files[rulebookFile])
	given := slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "--checkers") })
	built := !given && len(args) > 0 && args[0] == "release"
	if built {
		args = append(slices.Clone(args), "--checkers", "/built")
	}
	j := newJournal(t, files, args...)
	w := j.sc.out
	if built {
		seedBuilt(w, "/built", "wrapcheck-plugin")
	}
	w.ReadTables(coreapi.LoadQueries())
	seedContract(t, w)
	// the tests the rows of checkerRow name, as HEAD holds them
	tests := map[string]string{}
	for _, checker := range []string{"wrapcheck-plugin", "a"} {
		tests["checkers/"+checker+"/a.test.mjs"] = "test()\n"
	}
	w.SeedRepo(j.root, porttest.Repo{Who: &model.Identity{Name: "A Person", Email: "a.person@host.example"},
		Heads: map[string]porttest.Rev{"HEAD": {Files: tests}}})
	return typedAs(j, typed, j.sc.out.Seed(typedRoot, nil))
}

// rulebookFile is the name of a rulebook's identity file.
const rulebookFile = "rulebook.json"

// seedContract has w hold the schemas and the release's assets a load reads.
func seedContract(t *testing.T, w *porttest.World) {
	t.Helper()
	assets := map[string]string{"release/actions.json": readFile(t, "../../host/assets/release/actions.json")}
	for name, body := range below(t, "../../host/assets/contract/schema/v3") {
		assets[path.Join("contract/schema/v3", name)] = body
	}
	w.SeedAssets(assets)
	w.SeedSchemas("v3/identity.schema.json", "v3/structure.schema.json", "v3/terms.schema.json",
		"v3/sources.schema.json", "v3/decisions.schema.json", "v3/exclusions.schema.json", "v3/history.schema.json",
		"v3/rulemap.schema.json", "v3/document-grid.schema.json",
		"v3/document-changelog.schema.json")
}

// checkerRow is the line of checkers.jsonl that names the checker name.
func checkerRow(t *testing.T, name string) string {
	t.Helper()
	return `{"name":"` + name + `","tool":"` + boundTool(t) + `","publisher":"alex","licence":"MIT","tests":"a.test.mjs"}` + "\n"
}

// seedBuilt has w hold dir as the folder --checkers names, with the built files
// of checker: the fake opens a folder it was seeded with and no other.
func seedBuilt(w *porttest.World, dir, checker string) {
	w.Seed(dir, map[string]string{checker + "/built.js": "built\n"})
	w.Seed(dir+"/"+checker, map[string]string{"built.js": "built\n"})
}

// typedRun is a run whose typed folder opens, with its run log and what it
// wrote to standard output.
type typedRun struct {
	*journalProcess
	log porttest.Fake
	out strings.Builder
}

// typedAs has the run of j open typed as the root at.
func typedAs(j *journalProcess, typed string, at model.Root) *typedRun {
	j.t.Helper()
	r := &typedRun{journalProcess: j}
	r.p.World.Tree = opensAs{Tree: r.p.World.Tree, typed: []string{typed}, at: at}
	r.p.Runs, r.p.Contract, r.p.Stdout = r.log.RunLog(), r.p.World.Schema, &r.out
	r.p.History = func(string) (port.History, error) { return r.p.World.History, nil }
	return r
}

// check holds the run to typed: it ends as ends says, and says and keeps the folder only where it may.
func (r *typedRun) check(typed string, ends int) {
	r.t.Helper()
	want := typedFolders()[typed]
	code := r.run()
	said := r.told() + sayOf(r.journalProcess) + r.out.String()
	var kept strings.Builder
	for _, run := range r.log.Runs {
		fmt.Fprintf(&kept, "%+v\n", *run)
	}
	for _, run := range r.runs() {
		fmt.Fprintf(&kept, "%+v\n", run)
	}
	kept.WriteString(r.file("history.jsonl"))
	if code != ends {
		r.t.Fatalf("exit %d, want %d\n%s", code, ends, said)
	}
	if strings.Contains(said, "made-up") != want.shown {
		r.t.Errorf("the run says the folder: %t, want %t\n%s", !want.shown, want.shown, said)
	}
	if applied := slices.Contains(r.p.Args, "--apply"); strings.Contains(kept.String(), "made-up") != (applied && want.kept) {
		r.t.Errorf("the run keeps the folder: %t, want %t\n%s", !want.kept, want.kept, &kept)
	}
}

// ended is the exit of a run that has something to do, given --apply or not.
func ended(mode []string) int {
	if slices.Contains(mode, "--apply") {
		return exit.Done
	}
	return exit.Declined
}

// TestAReleaseSaysAndKeepsNoLoginTypedAsAFolder: a folder of a release typed as
// an address that may hold a login is named by no answer, no record and no
// history, and a folder typed as one is named as typed. Planted failure: the
// words of the command judged as addresses alone.
func TestAReleaseSaysAndKeepsNoLoginTypedAsAFolder(t *testing.T) {
	t.Parallel()
	for typed := range typedFolders() {
		for _, mode := range modes() {
			t.Run(typed+strings.Join(mode, ""), func(t *testing.T) {
				t.Parallel()
				ends := ended(mode)
				// an address, or a word that reads as a login, is refused
				if strings.Contains(typed, "://") || coreapi.BareLogin(typed) {
					ends = exit.Usage
				}
				releasing(t, typed, slices.Concat([]string{"release", "--releases", typed}, mode)...).check(typed, ends)
			})
		}
	}
}

// TestAReleaseTagSaysAndKeepsNoLoginTypedAsAFolder: the same of the folder that
// release tag is given. Planted failure: the folder in the line to type.
func TestAReleaseTagSaysAndKeepsNoLoginTypedAsAFolder(t *testing.T) {
	t.Parallel()
	for typed := range typedFolders() {
		for _, mode := range modes() {
			t.Run(typed+strings.Join(mode, ""), func(t *testing.T) {
				t.Parallel()
				made := releasing(t, "/first", "release", "--releases", "/first", "--apply")
				if code := made.run(); code != exit.Done {
					t.Fatalf("release ends %d\n%s", code, made.told())
				}
				at, err := made.p.World.Tree.OpenIn(typedRoot, "1.2.0")
				if err != nil {
					t.Fatal(err)
				}
				made.p.Args = slices.Concat([]string{"release", "tag", typed}, mode)
				typedAs(made.journalProcess, typed, at).check(typed, ended(mode))
			})
		}
	}
}

// TestAFixtureSaysAndKeepsNoLoginTypedAsAFolder: the same of the folder that
// contract fixture writes. Planted failure: the folder in the line to type.
func TestAFixtureSaysAndKeepsNoLoginTypedAsAFolder(t *testing.T) {
	t.Parallel()
	for typed := range typedFolders() {
		for _, mode := range modes() {
			t.Run(typed+strings.Join(mode, ""), func(t *testing.T) {
				t.Parallel()
				j := newJournal(t, nil, slices.Concat([]string{"contract", "fixture", "--out", typed}, mode)...)
				j.sc.out.SeedAssets(map[string]string{"contract/fixture/a.json": "{}", "fixture/a": "", "format/schema/a": "", "project/schema/a": ""})
				typedAs(j, typed, j.sc.out.Seed(typedRoot, nil)).check(typed, ended(mode))
			})
		}
	}
}

// TestAPluginIsTakenFromNoLoginTypedAsAFolder: a folder or a file typed as an
// address that may hold a login ends plugin add, upgrade and record as a usage
// error before a plan is made, and any other goes on. Planted failure: the word
// judged as an address alone.
func TestAPluginIsTakenFromNoLoginTypedAsAFolder(t *testing.T) {
	t.Parallel()
	for name, args := range map[string][]string{
		"add": {"FOLDER"}, "upgrade": {"FOLDER", "alpha@1.0.0"}, "record": {"FOLDER", "--op", "entries"},
		"record --config":  {"/plain", "--op", "entries", "--config", ".alpharc", "--config", "FOLDER"},
		"record --fixture": {"/plain", "--op", "findings", "--fixture=FOLDER"},
	} {
		command, flag, _ := strings.Cut(name, " ")
		for typed, want := range typedFolders() {
			for _, mode := range modes() {
				t.Run(name+" "+typed+strings.Join(mode, ""), func(t *testing.T) {
					t.Parallel()
					argv := slices.Concat([]string{"plugin", command}, args, mode)
					for i := range argv {
						argv[i] = strings.Replace(argv[i], "FOLDER", typed, 1)
					}
					j := newJournal(t, nil, argv...)
					r := typedAs(j, typed, j.sc.out.Seed(typedRoot, nil))
					planned := false
					r.p.History = func(string) (port.History, error) { planned = true; return nil, ErrNoGit }
					code := r.run()
					all := r.told() + sayOf(j) + r.out.String()
					for _, run := range r.log.Runs {
						all += fmt.Sprintf("%+v", *run)
					}
					if planned != want.kept || (code == exit.Usage) == want.kept {
						t.Errorf("exit %d, went on: %t, want %t\n%s", code, planned, want.kept, all)
					}
					if !want.kept && (strings.Contains(all, "made-up") || !strings.Contains(all, "gragas help plugin "+command) || !strings.Contains(all, flag)) {
						t.Errorf("want a usage error that names no address:\n%s", all)
					}
				})
			}
		}
	}
}

// TestAFolderWithAMarkInItsNameIsTakenByItsFullPath: a relative folder that
// reads as an address is refused with the way out, and that way is open.
// Planted failure: the refusal says no way out.
func TestAFolderWithAMarkInItsNameIsTakenByItsFullPath(t *testing.T) {
	t.Parallel()
	for typed, refused := range map[string]bool{
		"../c#/alpha/1.0.0": true, "/work/c#/alpha/1.0.0": false,
		"../100%/alpha/1.0.0": true, "/work/100%/alpha/1.0.0": false,
		`vendor\@team\alpha\1.0.0`: true, word(t, "drive-marked-dir"): false,
	} {
		for what, args := range map[string][]string{
			"folder": {"add", typed}, "file": {"record", "/plain", "--op", "entries", "--config", typed},
		} {
			t.Run(what+" "+typed, func(t *testing.T) {
				t.Parallel()
				j := newJournal(t, nil, slices.Concat([]string{"plugin"}, args)...)
				r := typedAs(j, typed, j.sc.out.Seed(typedRoot, nil))
				planned := false
				r.p.History = func(string) (port.History, error) { planned = true; return nil, ErrNoGit }
				code := r.run()
				all := r.told() + r.out.String()
				said := strings.Contains(all, "for a "+what+" with such a name, give its full path")
				if (code == exit.Usage) != refused || planned == refused || said != refused {
					t.Errorf("exit %d, went on: %t, says the way out: %t, want refused with it: %t\n%s", code, planned, said, refused, all)
				}
			})
		}
	}
}

// TestAReleaseHidesEachFolderItIsGiven: an address that may hold a login, given
// to any flag of release that names a folder, twice to one too, is in no line
// to type and no record. Planted failure: only the last folder judged.
func TestAReleaseHidesEachFolderItIsGiven(t *testing.T) {
	t.Parallel()
	const login = "someone:made-up@host.example/r"
	for _, flags := range [][]string{
		{"--releases", login, "--releases", "/out"}, {"--checkers", login, "--checkers", "/b"},
		{"--checkers=" + login}, {"--go-analyzers", login}, {"--previous", login}, {"--package=" + login},
	} {
		for _, mode := range modes() {
			t.Run(strings.Join(slices.Concat(flags, mode), " "), func(t *testing.T) {
				t.Parallel()
				// the pair's folder gives a file inside the checker's folder, which
				// the checkout has to hold for the release to go on
				pair := flags[0] == "--checkers"
				more := map[string]string{}
				if pair {
					more["checkers/wrapcheck-plugin/wrapcheck-plugin/built.js"] = "x"
				}
				r := releasingOver(t, "/out", more, slices.Concat([]string{"release", "--releases", "/out"}, flags, mode)...)
				// opened as the flag names it, and for a file its folder
				given := map[string]string{"r": "x"}
				if strings.HasPrefix(flags[0], "--checkers") {
					// --checkers takes folders alone, one for each checker
					given = map[string]string{"wrapcheck-plugin/built.js": "x"}
				}
				typed := []string{login, path.Dir(login), "/b", login + "/wrapcheck-plugin", "/b/wrapcheck-plugin"}
				r.p.World.Tree = opensAs{Tree: r.p.World.Tree, typed: typed, at: r.sc.out.Seed("/made-up/given", given)}
				code := r.run()
				all := r.told() + sayOf(r.journalProcess) + r.out.String() + r.file("history.jsonl")
				for _, run := range r.log.Runs {
					all += fmt.Sprintf("%+v", *run)
				}
				want := exit.Declined
				if slices.Contains(mode, "--apply") {
					want = exit.Done
				}
				if pair && code != want {
					t.Errorf("exit %d, want %d\n%s", code, want, all)
				}
				if strings.Contains(all, "made-up") {
					t.Errorf("the run says or keeps the folder:\n%s", all)
				}
				if len(mode) == 0 && !slices.Contains([]string{"--previous", "--releases", "--checkers"}, flags[0]) && !strings.Contains(all, "gragas help release") {
					t.Errorf("the dry run ends on no help:\n%s", all)
				}
			})
		}
	}
}
