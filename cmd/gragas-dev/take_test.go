package main

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"

	testenv "github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas/internal/dev/take"
)

const takenList = `gen made.txt
gen src/*.gen.go
block README.md
preset presets/base.yml
golden **/*.golden
`

func readme(rows string) string {
	return "# The tool\n\nby hand\n\n<!-- commands:begin from the registry -->\n" + rows + "<!-- commands:end -->\n"
}

// tree is what a commit of a made-up repository writes; an empty body removes.
type tree map[string]string

func commitTree(t *testing.T, dir string, files tree, message string) {
	t.Helper()
	for name, body := range files {
		if body == "" {
			gitIn(t, dir, "rm", "-q", "--", name)
			continue
		}
		put(t, dir, name, body)
		gitIn(t, dir, "add", "--", name)
	}
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", message)
}

// landed is a repository whose main holds start and then each of theirs, and
// whose branch work, checked out, holds start and then ours.
func landed(t *testing.T, start, ours tree, theirs ...tree) string {
	t.Helper()
	dir := testenv.TempDir(t)
	gitIn(t, dir, "init", "-q", "-b", "main")
	gittest.SetConfig(t, dir, "gc.auto", "0")
	gittest.SetConfig(t, dir, "maintenance.auto", "false")
	first := tree{take.File: takenList}
	maps.Copy(first, start)
	commitTree(t, dir, first, "start")
	gitIn(t, dir, "switch", "-q", "--create", "work")
	commitTree(t, dir, ours, "ours")
	gitIn(t, dir, "switch", "-q", "main")
	for _, files := range theirs {
		commitTree(t, dir, files, "theirs")
	}
	gitIn(t, dir, "switch", "-q", "work")
	return dir
}

// taken runs take of main in dir, its task gen being gen.
func taken(t *testing.T, dir string, gen func(dir string)) (code int, out string, gens int) {
	t.Helper()
	var said strings.Builder
	code = runTake(t.Context(), []string{"-C", dir, "main"}, gittest.Git(dir), func(_ context.Context, root string) error {
		gens++
		if gen != nil {
			gen(root)
		}
		return nil
	}, &said, &said)
	return code, said.String(), gens
}

func holds(t *testing.T, dir, name, want string) {
	t.Helper()
	got, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	if errors.Is(err, fs.ErrNotExist) {
		got, err = nil, nil
	}
	if err != nil || string(got) != want {
		t.Errorf("%s holds %q (%v), want %q", name, got, err, want)
	}
}

func says(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Errorf("the output does not say %q:\n%s", p, out)
		}
	}
}

// TestTheGeneratedListNamesEveryGeneratedFile holds gate/generated.txt to the
// tracked tree: a file that calls itself generated stands on a line, and each
// line holds a file. Risk: a generated file is joined by hand, or not at all.
func TestTheGeneratedListNamesEveryGeneratedFile(t *testing.T) {
	t.Parallel()
	root := filepath.Join("..", "..")
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(take.File)))
	if err != nil {
		t.Fatal(err)
	}
	list, err := take.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	files := strings.Split(strings.TrimSuffix(gitIn(t, root, "ls-files", "-z"), "\x00"), "\x00")
	used := make([]bool, len(list))
	for _, file := range files {
		listed := false
		for i, row := range list {
			if row.Holds(file) {
				used[i], listed = true, true
			}
		}
		if listed || slices.Contains(strings.Split(file, "/"), "testdata") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if take.SaysGenerated(file, body) {
			t.Errorf("%s says it is generated and no line of %s holds it", file, take.File)
		}
	}
	for i, row := range list {
		if !used[i] {
			t.Errorf("%s lists %s, and no tracked file is one", take.File, row.Pattern)
		}
	}
}

// TestTakeRefusesAnUncleanTreeAndARefWithoutTheList: the list is the ref's
// alone, so a branch cannot say for itself which of its files are written over.
func TestTakeRefusesAnUncleanTreeAndARefWithoutTheList(t *testing.T) {
	t.Parallel()
	dir := landed(t, tree{"a.txt": "a\n"}, tree{"b.txt": "b\n"}, tree{take.File: ""})
	code, out, gens := taken(t, dir, nil)
	if code != exitFailed || gens != 0 {
		t.Errorf("a ref without the list: exit %d, %d task gen", code, gens)
	}
	says(t, out, "main holds no gate/generated.txt")

	dir = landed(t, tree{"a.txt": "a\n"}, tree{"b.txt": "b\n"}, tree{"c.txt": "c\n"})
	put(t, dir, "new.txt", "not committed\n")
	code, out, _ = taken(t, dir, nil)
	if status := gitIn(t, dir, "status", "--porcelain"); code != exitFailed || status != "?? new.txt" {
		t.Errorf("an unclean tree: exit %d, status %q", code, status)
	}
	says(t, out, "the tree is not clean")
}

// TestTakeWritesWhatTaskGenWritesFromTheRef: the ref's generated file is taken
// whole and written again, and a generator that changes a file of the ref which
// the list lacks stops the take.
func TestTakeWritesWhatTaskGenWritesFromTheRef(t *testing.T) {
	t.Parallel()
	landedReadme := strings.Replace(readme("a\nz\n"), "by hand", "by another hand", 1)
	joinedReadme := strings.Replace(readme("a\nb\nz\n"), "by hand", "by another hand", 1)
	start := tree{"made.txt": "one\n", "src/own.gen.go": "made\n", "README.md": readme("a\n"), "hand.txt": "kept\n"}
	ours := tree{"made.txt": "one\nours\n", "src/own.gen.go": "made\nby a hand\n", "README.md": readme("a\nb\n"), "mine.txt": "mine\n"}
	theirs := tree{"made.txt": "theirs\none\n", "README.md": landedReadme}
	dir := landed(t, start, ours, theirs)
	code, out, gens := taken(t, dir, func(root string) {
		// Also a generated file that the branch alone changed is the ref's here.
		holds(t, root, "made.txt", "theirs\none\n")
		holds(t, root, "src/own.gen.go", "made\n")
		put(t, root, "made.txt", "theirs\none\nours\n")
		put(t, root, "README.md", joinedReadme)
		put(t, root, "mine.txt", "written over\n")
	})
	if code != exitDone || gens != 1 {
		t.Fatalf("exit %d, %d task gen:\n%s", code, gens, out)
	}
	says(t, out, "task gen changed mine.txt, which main has not")
	holds(t, dir, "README.md", joinedReadme)
	if left := gitIn(t, dir, "diff", "--name-only"); left != "" {
		t.Errorf("not staged: %s", left)
	}
	if head := gitIn(t, dir, "log", "-1", "--format=%s"); head != "ours" {
		t.Errorf("the take committed: HEAD is %q", head)
	}
	gitIn(t, dir, "rev-parse", "--verify", "MERGE_HEAD")

	for name, body := range map[string]string{
		"hand.txt":  "undone\n",
		"README.md": strings.Replace(landedReadme, "by another hand", "undone", 1),
	} {
		dir := landed(t, start, tree{"mine.txt": "mine\n"}, theirs)
		code, out, _ := taken(t, dir, func(root string) { put(t, root, name, body) })
		if code != exitFailed {
			t.Errorf("task gen changed the lines by hand of %s: exit %d", name, code)
		}
		says(t, out, "task gen changed "+name+", which main has")
	}
}

// TestTakeNamesAPresetAndAGoldenBothChanged: two changes on different lines
// give a file no program wrote, so the ref's is taken and named.
func TestTakeNamesAPresetAndAGoldenBothChanged(t *testing.T) {
	t.Parallel()
	lines := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	ours := tree{"presets/base.yml": "ours\n" + lines, "pkg/testdata/a.golden": "ours\n" + lines, "pkg/testdata/b.golden": "clash ours\n"}
	theirs := tree{"presets/base.yml": lines + "theirs\n", "pkg/testdata/a.golden": lines + "theirs\n", "pkg/testdata/b.golden": "clash theirs\n"}
	dir := landed(t, tree{"presets/base.yml": lines, "pkg/testdata/a.golden": lines, "pkg/testdata/b.golden": "start\n"}, ours, theirs)
	code, out, _ := taken(t, dir, nil)
	if code != exitDone {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	for name, body := range theirs {
		holds(t, dir, name, body)
	}
	says(t, out, "both changed it: presets/base.yml\n  no workflow writes a preset",
		"both changed it: pkg/testdata/a.golden\n  written on GitHub: gh workflow run golden-update.yml -f branch=<branch> -f package=./pkg ",
		"both changed it: pkg/testdata/b.golden")
}

func judging(n, digest string) string {
	return "package proof_test\n\n// judgedAs.\nconst judgedAs = \"judging-" + n + " " + digest + "\"\n"
}

// TestTakeStopsAtAConflictAndAtJudgedAs: what a person answers is written by no
// command. The number that holds is printed, also where git joined both lines.
func TestTakeStopsAtAConflictAndAtJudgedAs(t *testing.T) {
	t.Parallel()
	dir := landed(t, tree{"hand.txt": "start\n", take.JudgedFile: judging("3", "aa")},
		tree{"hand.txt": "ours\n", take.JudgedFile: judging("4", "bb")},
		tree{"hand.txt": "theirs\n", take.JudgedFile: judging("4", "cc")})
	code, out, gens := taken(t, dir, nil)
	if code != exitFailed || gens != 0 {
		t.Fatalf("exit %d, %d task gen:\n%s", code, gens, out)
	}
	says(t, out, "conflict to solve by hand: hand.txt", "conflict to solve by hand: "+take.JudgedFile, "the number that holds is judging-5")
	if data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(take.JudgedFile))); err != nil || !strings.Contains(string(data), "<<<<<<<") {
		t.Errorf("the take wrote %s: %q %v", take.JudgedFile, data, err)
	}
	// Solved, the same command goes on; a wrong number stops it again.
	solve := func(name, body string) {
		put(t, dir, name, body)
		gitIn(t, dir, "add", "--", name)
	}
	solve("hand.txt", "both\n")
	solve(take.JudgedFile, judging("4", "dd"))
	code, out, _ = taken(t, dir, nil)
	if code != exitFailed {
		t.Errorf("judging-4 where 5 holds: exit %d", code)
	}
	says(t, out, "the number that holds is judging-5")
	solve(take.JudgedFile, judging("5", "dd"))
	if code, out, gens = taken(t, dir, nil); code != exitDone || gens != 1 {
		t.Errorf("solved: exit %d, %d task gen:\n%s", code, gens, out)
	}

	// Both raised to one number with one digest: git joins it, and it is wrong.
	dir = landed(t, tree{take.JudgedFile: judging("3", "aa")}, tree{take.JudgedFile: judging("4", "bb")},
		tree{take.JudgedFile: judging("4", "bb"), "c.txt": "c\n"})
	code, out, _ = taken(t, dir, nil)
	if code != exitFailed {
		t.Errorf("one number raised twice: exit %d", code)
	}
	says(t, out, "the number that holds is judging-5")

	// One side raised it: that one, and nothing stops.
	dir = landed(t, tree{take.JudgedFile: judging("3", "aa")}, tree{"b.txt": "b\n"}, tree{take.JudgedFile: judging("4", "bb")})
	if code, out, _ = taken(t, dir, nil); code != exitDone {
		t.Errorf("one side raised it: exit %d:\n%s", code, out)
	}
}

// TestTheTaskfileTakeKeepsItsProgramInAnOpenMerge: the tree of an open merge
// may not compile, so task take does not build the program again there.
func TestTheTaskfileTakeKeepsItsProgramInAnOpenMerge(t *testing.T) {
	t.Parallel()
	task, err := os.ReadFile(filepath.Join("..", "..", "Taskfile.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"- task: take-build\n", `git rev-parse -q --verify MERGE_HEAD && test -x "{{.GATE}}"`} {
		if !strings.Contains(string(task), want) {
			t.Errorf("Taskfile.yml does not hold %q", want)
		}
	}
}

// TestTakeRecordsASquashTheBranchHolds: a squash of the branch's own commits is
// recorded with no file changed. An older tree is a revert and is merged.
func TestTakeRecordsASquashTheBranchHolds(t *testing.T) {
	t.Parallel()
	// squash commits on main the tree the branch or main held at rev.
	squash := func(dir, rev string) string {
		c := gitIn(t, dir, "commit-tree", rev+"^{tree}", "-p", "main", "-m", "squash")
		gitIn(t, dir, "update-ref", "refs/heads/main", c)
		return c
	}
	dir := landed(t, tree{"a.txt": "a\n"}, tree{"a.txt": "a\nfirst\n"})
	commitTree(t, dir, tree{"a.txt": "a\nfirst\nsecond\n"}, "goes on")
	squash(dir, "work~1")
	before := gitIn(t, dir, "rev-parse", "HEAD^{tree}")
	code, out, gens := taken(t, dir, nil)
	if code != exitDone || gens != 0 {
		t.Fatalf("exit %d, %d task gen:\n%s", code, gens, out)
	}
	says(t, out, "recorded as merged, no file changed", "they agree")
	if after := gitIn(t, dir, "write-tree"); after != before {
		t.Errorf("a file changed: %s", gitIn(t, dir, "diff", "--cached", "--name-only"))
	}
	gitIn(t, dir, "rev-parse", "--verify", "MERGE_HEAD")

	// A merge of a squash opened by hand, with conflicts, is not done.
	dir = landed(t, tree{"a.txt": "a\n"}, tree{"a.txt": "a\nfirst\n"})
	commitTree(t, dir, tree{"a.txt": "a\nfirst\nsecond\n"}, "goes on")
	squash(dir, "work~1")
	byGit, err := progRun{name: "git", args: []string{"-C", dir, "merge", "--no-commit", "--no-ff", "main"}, env: gittest.Git(dir), timeout: takeTimeout}.do(t.Context())
	if err != nil || byGit.Code != 1 {
		t.Fatalf("the merge by hand did not clash: %d, %v", byGit.Code, err)
	}
	if code, out, _ = taken(t, dir, nil); code != exitFailed {
		t.Errorf("a squash merged by hand: exit %d:\n%s", code, out)
	}
	says(t, out, "git merge --abort")

	// A revert, and the branch had the reverted tree before it took the base.
	dir = landed(t, tree{"a.txt": "a\n"}, tree{"b.txt": "b\n"}, tree{"a.txt": "a\nwrong\n"})
	gitIn(t, dir, "reset", "-q", "--hard", "main~1")
	gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "early")
	gitIn(t, dir, "merge", "-q", "--no-ff", "-m", "takes it", "main")
	gitIn(t, dir, "switch", "-q", "main")
	gitIn(t, dir, "revert", "--no-edit", "HEAD")
	gitIn(t, dir, "switch", "-q", "work")
	if code, out, _ = taken(t, dir, nil); code != exitDone {
		t.Errorf("a revert after an early commit: exit %d:\n%s", code, out)
	}
	holds(t, dir, "a.txt", "a\n")

	// The ref reverts: its tree is one from before the merge base.
	dir = landed(t, tree{"a.txt": "a\n"}, tree{"b.txt": "b\n"})
	gitIn(t, dir, "switch", "-q", "main")
	commitTree(t, dir, tree{"a.txt": "a\nwrong\n"}, "wrong")
	gitIn(t, dir, "switch", "-q", "work")
	gitIn(t, dir, "merge", "-q", "--no-edit", "main")
	squash(dir, "main~1")
	if code, out, _ = taken(t, dir, nil); code != exitDone {
		t.Fatalf("a revert: exit %d:\n%s", code, out)
	}
	holds(t, dir, "a.txt", "a\n")

	// The squash lies further back on the ref: it is asked for first.
	dir = landed(t, tree{"a.txt": "a\n"}, tree{"a.txt": "a\nfirst\n"})
	held := squash(dir, "work")
	gitIn(t, dir, "switch", "-q", "main")
	commitTree(t, dir, tree{"c.txt": "c\n"}, "next")
	gitIn(t, dir, "switch", "-q", "work")
	code, out, _ = taken(t, dir, nil)
	if code != exitFailed || gitIn(t, dir, "status", "--porcelain") != "" {
		t.Errorf("a squash further back: exit %d", code)
	}
	says(t, out, "take "+held+" first")
}

// TestTakeSaysWhetherTheChangeIsTheOneRead: the two sums agree when the change
// is the same against the new base, the listed files left out, and differ by a
// space.
func TestTakeSaysWhetherTheChangeIsTheOneRead(t *testing.T) {
	t.Parallel()
	lines := "1\n2\n3\n4\n5\n6\n7\n8\n9\n"
	start := tree{"a.txt": lines, "made.txt": "m\n"}
	ours := tree{"a.txt": lines + "ours\n", "made.txt": "m\nours\n"}
	dir := landed(t, start, ours, tree{"a.txt": "theirs\n" + lines, "made.txt": "theirs\nm\n"})
	code, out, _ := taken(t, dir, func(root string) { put(t, root, "made.txt", "theirs\nm\nours\n") })
	if code != exitDone {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	says(t, out, "they agree")

	// A merge opened by hand: the ref's generated file is still taken.
	dir = landed(t, start, ours, tree{"c.txt": "c\n", "made.txt": "theirs\nm\n"})
	gitIn(t, dir, "merge", "-q", "--no-commit", "--no-ff", "main")
	put(t, dir, "a.txt", lines+"ours \n")
	gitIn(t, dir, "add", "--", "a.txt")
	if code, out, _ = taken(t, dir, nil); code != exitDone {
		t.Fatalf("exit %d:\n%s", code, out)
	}
	says(t, out, "they differ")
	holds(t, dir, "made.txt", "theirs\nm\n")
}

// madeGenerator is a generator that compiles only with the types it wrote: it
// imports a package that uses them, and writes one for each file of schema,
// refusing one it holds no name for.
const madeGenerator = `package main

import (
	"os"
	"path/filepath"
	"made.test/internal/dev/generate"
	"made.test/use"
)

func main() {
	root := os.Args[2]
	all, err := os.ReadDir(filepath.Join(root, "schema"))
	if err != nil {
		panic(err)
	}
	// spelled apart, so this file holds no generated-file header
	made := "// Code " + "generated by made. DO NOT " + "EDIT.\n\npackage gen\n\n"
	for _, f := range all {
		name, ok := generate.Names[f.Name()]
		if !ok {
			panic("no name for " + f.Name())
		}
		made += "const " + name + " = " + use.A + "\n"
	}
	if err := os.WriteFile(filepath.Join(root, "gen", "types.gen.go"), []byte(made), 0o644); err != nil {
		panic(err)
	}
}
`

// madeName is a file of the made-up generator that names one schema.
func madeName(schema, name string) string {
	return "package generate\n\nfunc init() { Names[\"" + schema + "\"] = \"" + name + "\" }\n"
}

// TestTakeRunsTheGeneratorOfHead: a type only the branch has is written again,
// though the ref's generated file lacks it and no program of the merged tree
// compiles with it, on the first call and on the one after a stop. The ref's
// change to the generator is in it; where that does not build in HEAD's tree,
// HEAD's own is run.
func TestTakeRunsTheGeneratorOfHead(t *testing.T) {
	t.Parallel()
	gen := func(names ...string) string {
		// spelled apart, so this file holds no generated-file header
		out := "// Code " + "generated by made. DO NOT " + "EDIT.\n\npackage gen\n\n"
		for _, n := range names {
			out += "const " + n + " = \"x\"\n"
		}
		return out
	}
	start := tree{
		take.File: "gen gen/*.gen.go\n", "go.mod": "module made.test\n\ngo 1.24\n", "h.txt": "h\n",
		"cmd/gragas-generate/main.go": madeGenerator, "schema/a": "a\n",
		"internal/dev/generate/names.go": "package generate\n\nvar Names = map[string]string{}\n",
		"internal/dev/generate/a.go":     madeName("a", "A"),
		"use/a.go":                       "package use\n\nimport \"made.test/gen\"\n\nvar A = `\"x\"` + gen.A[:0]\n", "gen/types.gen.go": gen("A"),
	}
	ours := tree{"internal/dev/generate/b.go": madeName("b", "B"), "schema/b": "b\n", "gen/types.gen.go": gen("A", "B"), "use/b.go": "package use\n\nimport \"made.test/gen\"\n\nconst B = gen.B\n", "h.txt": "ours\n"}
	theirs := tree{"internal/dev/generate/c.go": madeName("c", "C"), "schema/c": "c\n", "gen/types.gen.go": gen("A", "C"), "h.txt": "theirs\n"}
	dir := landed(t, start, ours, theirs)
	run := func(root string) {
		res, err := progRun{name: "go", dir: root, args: []string{"run", "./cmd/gragas-generate", "-C", root}, env: gittest.Git(root), timeout: takeTimeout}.do(t.Context())
		if err != nil || res.Code != 0 {
			t.Errorf("task gen did not build: %d, %v\n%s", res.Code, err, res.Stderr)
		}
	}
	code, out, gens := taken(t, dir, run)
	if code != exitFailed || gens != 0 {
		t.Fatalf("a conflict by hand: exit %d, %d task gen:\n%s", code, gens, out)
	}
	put(t, dir, "h.txt", "both\n")
	gitIn(t, dir, "add", "h.txt")
	if code, out, _ = taken(t, dir, run); code != exitDone {
		t.Fatalf("the second call: exit %d:\n%s", code, out)
	}
	holds(t, dir, "gen/types.gen.go", gen("A", "B", "C"))

	// The ref's generator imports what HEAD's tree lacks: HEAD's own is run.
	delete(theirs, "internal/dev/generate/c.go")
	delete(theirs, "schema/c")
	theirs["h.txt"] = "h\n"
	theirs["only/only.go"] = "package only\n"
	theirs["internal/dev/generate/only.go"] = "package generate\n\nimport _ \"made.test/only\"\n"
	theirs["gen/types.gen.go"] = gen("A")
	theirs["use/c.go"] = "package use\n"
	dir = landed(t, start, ours, theirs)
	if code, out, _ = taken(t, dir, run); code != exitDone {
		t.Fatalf("a generator of the ref that does not build: exit %d:\n%s", code, out)
	}
	holds(t, dir, "gen/types.gen.go", gen("A", "B"))
}
