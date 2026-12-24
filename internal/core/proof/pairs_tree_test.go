package proof_test

import (
	"errors"
	"fmt"
	"maps"
	"runtime"
	"strconv"
	"strings"
	"testing"

	configtest "github.com/birdtable/gragas/internal/config/testing"
	"github.com/birdtable/gragas/internal/core/proof"
	"github.com/birdtable/gragas/internal/model"
)

func wholeTree() map[string]string {
	return map[string]string{
		"pairs/a.b.1/1/good/main.go":     "package a\n",
		"pairs/a.b.1/1/good/pkg/util.go": "package pkg\n",
		"pairs/a.b.1/1/bad/main.go":      "package b\n",
	}
}

func treeRules() []model.Rule { return []model.Rule{rule("a.b.1", 1, bind("k", 1, "src"))} }

func TestAPairOfTreesLoadsItsFilesByPathAndDigestsThem(t *testing.T) {
	t.Parallel()
	got, err := proof.LoadPairs(nil, treeOf(wholeTree()), fileNames(), "r", treeRules())
	if err != nil || len(got.Findings) != 0 || len(got.Pairs) != 1 {
		t.Fatalf("LoadPairs = %+v, %v; want one pair and no finding", got, err)
	}
	p := got.Pairs[0]
	var paths []string
	for _, f := range p.Good.Files {
		paths = append(paths, f.Path)
	}
	if !p.Tree() || strings.Join(paths, " ") != "main.go pkg/util.go" || len(p.Bad.Files) != 1 || p.Good.Name != "good" {
		t.Errorf("pair = %+v", p)
	}
	moved := wholeTree()
	delete(moved, "pairs/a.b.1/1/good/pkg/util.go")
	moved["pairs/a.b.1/1/good/pkg/other.go"] = "package pkg\n"
	again, _ := proof.LoadPairs(nil, treeOf(moved), fileNames(), "r", treeRules())
	if len(again.Pairs) != 1 || again.Pairs[0].Digest == p.Digest {
		t.Error("renaming a file of a tree left the pair's digest as it was")
	}
}

// Each plant is one thing a tree of a pair may not be; the pair does not load.
func TestEachTreeAPairMayNotHoldIsRefusedByName(t *testing.T) {
	t.Parallel()
	many := map[string]string{}
	for i := range proof.MostTreeFiles {
		many[fmt.Sprintf("pairs/a.b.1/1/bad/f%d.go", i)] = "x"
	}
	half := strings.Repeat("x", proof.MostExample/2+1)
	plants := []struct {
		name    string
		extra   map[string]string
		special string
		want    string
	}{
		{"a link in the tree", map[string]string{"pairs/a.b.1/1/good/link.go": ""}, "pairs/a.b.1/1/good/link.go", "good/link.go is a link or a special file, and a pair holds files"},
		{"a link as the tree", map[string]string{"pairs/a.b.1/1/good": ""}, "pairs/a.b.1/1/good", "good is a link or a special file, and a pair holds files"},
		{"a path that climbs", map[string]string{"pairs/a.b.1/1/good/../../2/x.go": "x"}, "", "is not a plain path inside the pair"},
		{"a path with a backslash", map[string]string{`pairs/a.b.1/1/good/a\b.go`: "x"}, "", "is not a plain path inside the pair"},
		{"too many files", many, "", "the bad side holds more than 64 files"},
		{"too many bytes", map[string]string{"pairs/a.b.1/1/good/one.txt": half, "pairs/a.b.1/1/good/two.txt": half}, "", "the good side is over 1048576 bytes"},
		{"a tree beside a file", map[string]string{"pairs/a.b.1/1/good.go": "g"}, "", "a pair holds good.* or good/, not both"},
	}
	for _, p := range plants {
		files := wholeTree()
		maps.Copy(files, p.extra)
		s := treeOf(files)
		for i := range s.entries {
			s.entries[i].Special = s.entries[i].Path == p.special
		}
		got, err := proof.LoadPairs(nil, s, fileNames(), "r", treeRules())
		if err != nil {
			t.Errorf("%s: %v", p.name, err)
			continue
		}
		if !strings.Contains(strings.Join(msgs(got), "\n"), p.want) {
			t.Errorf("%s: findings %q lack %q", p.name, msgs(got), p.want)
		}
		if len(got.Pairs) != 0 {
			t.Errorf("%s: the pair loaded", p.name)
		}
	}
}

func TestATreeOnOneSideAndAFileOnTheOtherIsRefused(t *testing.T) {
	t.Parallel()
	got, err := proof.LoadPairs(nil, treeOf(map[string]string{"pairs/a.b.1/1/good/a.go": "g", "pairs/a.b.1/1/bad.go": "b"}), fileNames(), "r", treeRules())
	want := "one side is a folder and the other a file, and both sides are of one kind"
	if err != nil || len(got.Pairs) != 0 || !strings.Contains(strings.Join(msgs(got), "\n"), want) {
		t.Errorf("LoadPairs = %q, %v; want %q", msgs(got), err, want)
	}
}

// TestATreesBytesAreHeldWhateverTheListingSays: a listed size past the cap is
// refused before a byte is read, so two of them cannot wrap the sum; and a
// file that grew after it was listed is not read past the bytes its side has
// left.
func TestATreesBytesAreHeldWhateverTheListingSays(t *testing.T) {
	t.Parallel()
	t.Run("sizes that would wrap the sum", func(t *testing.T) {
		t.Parallel()
		s := treeOf(wholeTree())
		for i := range s.entries {
			if strings.HasPrefix(s.entries[i].Path, "pairs/a.b.1/1/good/") {
				s.entries[i].Size = 1 << 62
			}
		}
		got, err := proof.LoadPairs(nil, s, fileNames(), "r", treeRules())
		if err != nil || len(got.Pairs) != 0 || !strings.Contains(strings.Join(msgs(got), "\n"), "is over") {
			t.Fatalf("LoadPairs = %+v, %v; want a finding that a file is over", got, err)
		}
		if len(s.reads) != 0 {
			t.Errorf("an over-large pair was read: %v", s.reads)
		}
	})
	half := strings.Repeat("x", proof.MostExample/2+1)
	for name, files := range map[string]map[string]string{
		"two files that grew": {"pairs/a.b.1/1/good/a.go": half, "pairs/a.b.1/1/good/b.go": half, "pairs/a.b.1/1/bad/a.go": "b"},
		"one file that grew":  {"pairs/a.b.1/1/good.go": half + half, "pairs/a.b.1/1/bad.go": "b"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := treeOf(files)
			for i := range s.entries {
				s.entries[i].Size = 1
			}
			got, err := proof.LoadPairs(nil, s, fileNames(), "r", treeRules())
			if !errors.Is(err, errOverBound) || len(got.Pairs) != 0 {
				t.Fatalf("LoadPairs = %+v, %v; want the read's refusal", got, err)
			}
		})
	}
}

// TestATreesNameThatOneSystemReadsDifferentlyIsRefused: a step Windows reads
// as another name, or as no file, is refused at load on every system.
func TestATreesNameThatOneSystemReadsDifferentlyIsRefused(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"NUL", "a.txt ", "a.", "nul/x.go"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			files := wholeTree()
			files["pairs/a.b.1/1/good/"+name] = "x"
			got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
			if err != nil || len(got.Pairs) != 0 || !strings.Contains(strings.Join(msgs(got), "\n"), "a name every system reads as one file") {
				t.Fatalf("LoadPairs = %+v, %v; want the name refused", got, err)
			}
		})
	}
}

// TestTwoFilesOfOneSideThatADiskReadsAsOneAreRefused: two paths of one side
// with one Portable key are refused at load, a letter outside ASCII included;
// the same name on the other side is another file.
func TestTwoFilesOfOneSideThatADiskReadsAsOneAreRefused(t *testing.T) {
	t.Parallel()
	files := wholeTree()
	files["pairs/a.b.1/1/good/x/\u00c9.go"] = "x"
	files["pairs/a.b.1/1/good/x/\u00e9.go"] = "x"
	got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
	if err != nil || len(got.Pairs) != 0 || !strings.Contains(strings.Join(msgs(got), "\n"), "are one name on a disk that folds them") {
		t.Fatalf("LoadPairs = %+v, %v; want the second name refused", got, err)
	}
	delete(files, "pairs/a.b.1/1/good/x/\u00e9.go")
	files["pairs/a.b.1/1/bad/x/\u00e9.go"] = "x"
	got, err = proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
	if err != nil || strings.Contains(strings.Join(msgs(got), "\n"), "folds them") {
		t.Fatalf("LoadPairs = %+v, %v; want one name on each side taken", got, err)
	}
}

// TestFoldersOfOneSideThatADiskReadsAsOneAreRefused: two folders spelled two
// ways, or a file beside a folder, are one place on a disk that folds names;
// two files in one folder spelled the same way are not.
func TestFoldersOfOneSideThatADiskReadsAsOneAreRefused(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		claim, one, two string
		refused         bool
	}{
		{"two spellings of a folder are refused", "Pkg/a.go", "pkg/b.go", true},
		{"a file beside a folder of its name is refused", "x", "X/b.go", true},
		{"a folder beside a file of its name is refused", "X", "x/b.go", true},
		{"two files of one folder are taken", "pkg/a.go", "pkg/b.go", false},
	} {
		files := wholeTree()
		files["pairs/a.b.1/1/good/"+c.one] = "x"
		files["pairs/a.b.1/1/good/"+c.two] = "x"
		got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
		refused := strings.Contains(strings.Join(msgs(got), "\n"), "are one name on a disk that folds them")
		if err != nil || refused != c.refused || (len(got.Pairs) == 0) != c.refused {
			t.Errorf("%s: LoadPairs = %+v, %v", c.claim, got, err)
		}
	}
}

// TestADeepPathInATreeCostsWhatItIsLong: four times the depth costs about four
// times the bytes allocated, not sixteen. Bytes are a count of work and no
// clock is read. TotalAlloc is the whole process's, so the measure is made in
// a rerun of this test binary that runs TestTheHelperRunsOnlyWhenRerun alone.
func TestADeepPathInATreeCostsWhatItIsLong(t *testing.T) {
	t.Parallel()
	code, out, err := configtest.Rerun(t.Context(), deepPath)
	if err != nil || code != 0 {
		t.Fatalf("the child that measures the allocation ended %d, %v:\n%s", code, err, out)
	}
}

// deepPath is the word the depth row's child is given.
const deepPath = "deep-path"

// TestTheHelperRunsOnlyWhenRerun is that row's child: in a run go test started
// it is given nothing and does nothing.
func TestTheHelperRunsOnlyWhenRerun(t *testing.T) {
	t.Parallel() // in a rerun child this is the only test that runs
	args, ok := configtest.Helper()
	if !ok || len(args) != 1 || args[0] != deepPath {
		return
	}
	load := func(depth int) uint64 {
		files := wholeTree()
		for i := range 50 {
			files["pairs/a.b.1/1/good/"+strings.Repeat("d/", depth)+strconv.Itoa(i)] = "x"
		}
		tree, names, rules := treeOf(files), fileNames(), treeRules()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		if _, err := proof.LoadPairs(nil, tree, names, "r", rules); err != nil {
			t.Fatal(err)
		}
		runtime.ReadMemStats(&after)
		return after.TotalAlloc - before.TotalAlloc
	}
	if short, deep := load(250), load(1000); deep > 8*short {
		t.Errorf("a path 4 times as deep allocated %d bytes against %d", deep, short)
	}
}

// A tree is a project's root, so it holds the files whose names begin with a
// dot, but never a repository's own folder, in any case and at any depth.
func TestATreeTakesDotNamesAndRefusesDotGit(t *testing.T) {
	t.Parallel()
	for name, taken := range map[string]bool{
		".gragas/project.yml": true, ".gitignore": true, "a/.github/x.yml": true,
		".git/config": false, ".GIT/config": false, "a/b/.Git/config": false, "a/.git": false,
	} {
		files := wholeTree()
		files["pairs/a.b.1/1/good/"+name] = "x"
		got, err := proof.LoadPairs(nil, treeOf(files), fileNames(), "r", treeRules())
		if err != nil || (len(got.Pairs) == 1) != taken {
			t.Errorf("%s: %d pairs, findings %q, %v; want taken %t", name, len(got.Pairs), msgs(got), err, taken)
		}
	}
}
