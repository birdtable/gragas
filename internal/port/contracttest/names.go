package contracttest

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"testing"

	"github.com/birdtable/gragas/internal/model"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// NameFiles are what the folder holds when the Names suite starts: files
// that keep one name, and files the suite gives a second.
func NameFiles() map[string]string {
	return map[string]string{
		"rules/a.yaml": "a\n",
		"rules/b.yaml": "b\n",
		"deep/c.txt":   "c\n",
	}
}

// NamePlants are the second names the Names suite gives, each to the file
// it names, slash-separated and relative to the root, as a hard link
// gives one: a second name beside the first, and one in another folder.
func NamePlants() map[string]string {
	return map[string]string{
		"rules/twin.yaml": "rules/a.yaml",
		"elsewhere.yaml":  "deep/c.txt",
	}
}

// ample is a bound no file of the suite reaches.
const ample = 1 << 20

// NamesMaker makes the Tree under test over a folder holding files, as
// NameFiles gives them, with each second name of names made for the file it
// names: the Tree, which opened nothing yet, and the folder.
type NamesMaker func(t *testing.T, files, names map[string]string) (tree port.Tree, dir string)

// namesCase is one check of the Names suite, by its name.
type namesCase struct {
	name  string
	check func(*testing.T, port.Tree, model.Root)
}

// Names runs the suite of a file's names. ReadWithin of SoleName refuses a
// file with more than one name by every name it has, matching
// port.ErrManyNames and answering no bytes, while Read and ReadWithin of
// AnyName and of LinkedName read it by either; a file with one name reads by
// ReadWithin of each names as by Read. Of each names, ReadWithin holds its
// bound, and answers a missing file, a folder and a path that leaves the root
// as Read does; a names that is none of them is refused with no bytes. What
// LinkedName reads through a link is the Links suite's.
func Names(t *testing.T, build NamesMaker) {
	t.Helper()
	cases := []namesCase{
		{"a file with a second name is ErrManyNames by each of its names under SoleName, with no bytes", manyNamesRefused},
		{"Read reads a file with a second name by either name", manyNamesRead},
		{"ReadWithin of AnyName and of LinkedName reads a file with a second name by either name", anyNameWithin},
		{"a names that is not SoleName, AnyName or LinkedName is refused, with no bytes", unknownNames},
	}
	for _, n := range []port.Names{port.SoleName, port.AnyName, port.LinkedName} {
		cases = append(cases,
			namesCase{"the control: a file with one name reads by ReadWithin of " + namesWord(n) + " as by Read", func(t *testing.T, tr port.Tree, root model.Root) {
				t.Helper()
				soleNameRead(t, tr, root, n)
			}},
			namesCase{"ReadWithin of " + namesWord(n) + " reads a file of max bytes and refuses one of max+1 with ErrOverBound and no bytes", func(t *testing.T, tr port.Tree, root model.Root) {
				t.Helper()
				withinBound(t, tr, root, n)
			}},
			namesCase{"ReadWithin of " + namesWord(n) + " answers a missing file, a folder and a path that leaves the root as Read answers them", func(t *testing.T, tr port.Tree, root model.Root) {
				t.Helper()
				asRead(t, tr, root, n)
			}},
		)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr, dir := build(t, NameFiles(), NamePlants())
			root, err := tr.Open(dir)
			if err != nil {
				t.Fatalf("Open(%q) = %v", dir, err)
			}
			c.check(t, tr, root)
		})
	}
}

// manyNamesRefused: ReadWithin of SoleName refuses a file with a second name
// by each name.
func manyNamesRefused(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for _, p := range []string{"rules/a.yaml", "rules/twin.yaml", "deep/c.txt", "elsewhere.yaml"} {
		if data, err := tr.ReadWithin(root, p, ample, port.SoleName); !errors.Is(err, port.ErrManyNames) || data != nil {
			t.Errorf("ReadWithin(%q, SoleName) = %q, %v, want no bytes and ErrManyNames", p, data, err)
		}
	}
}

// manyNamesRead: Read reads a file with a second name by either name.
func manyNamesRead(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for p, want := range map[string]string{"rules/a.yaml": "a\n", "rules/twin.yaml": "a\n", "elsewhere.yaml": "c\n"} {
		if data, err := tr.Read(root, p); err != nil || string(data) != want {
			t.Errorf("Read(%q) = %q, %v, want %q", p, data, err, want)
		}
	}
}

// anyNameWithin: ReadWithin of AnyName, and of LinkedName, reads a file with a
// second name by either name, as Read does, where SoleName refuses it.
func anyNameWithin(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for p, want := range map[string]string{"rules/a.yaml": "a\n", "rules/twin.yaml": "a\n", "elsewhere.yaml": "c\n"} {
		for _, n := range []port.Names{port.AnyName, port.LinkedName} {
			if data, err := tr.ReadWithin(root, p, ample, n); err != nil || string(data) != want {
				t.Errorf("ReadWithin(%q, %s) = %q, %v, want %q", p, namesWord(n), data, err, want)
			}
		}
	}
}

// unknownNames: a names that is not SoleName, AnyName or LinkedName is no rule,
// and is refused with no bytes, never read as one of them.
func unknownNames(t *testing.T, tr port.Tree, root model.Root) {
	t.Helper()
	for _, n := range []port.Names{port.LinkedName + 1, 255} {
		if data, err := tr.ReadWithin(root, "rules/b.yaml", ample, n); err == nil || data != nil {
			t.Errorf("ReadWithin(rules/b.yaml, %s) = %q, %v, want no bytes and an error", namesWord(n), data, err)
		}
	}
}

// soleNameRead: a file with one name reads by ReadWithin of names as by Read.
func soleNameRead(t *testing.T, tr port.Tree, root model.Root, names port.Names) {
	t.Helper()
	if data, err := tr.ReadWithin(root, "rules/b.yaml", ample, names); err != nil || string(data) != "b\n" {
		t.Errorf("ReadWithin(rules/b.yaml, %s) = %q, %v, want %q", namesWord(names), data, err, "b\n")
	}
}

// withinBound: ReadWithin of names of rules/b.yaml (2 bytes) reads it at 2
// and at more, and at 1 answers no bytes and pluginbundle.ErrOverBound.
func withinBound(t *testing.T, tr port.Tree, root model.Root, names port.Names) {
	t.Helper()
	for _, max := range []int64{2, 3} {
		if data, err := tr.ReadWithin(root, "rules/b.yaml", max, names); err != nil || string(data) != "b\n" {
			t.Errorf("ReadWithin(rules/b.yaml, %d, %s) = %q, %v, want %q", max, namesWord(names), data, err, "b\n")
		}
	}
	for _, max := range []int64{1, 0} {
		if data, err := tr.ReadWithin(root, "rules/b.yaml", max, names); !errors.Is(err, pluginbundle.ErrOverBound) || data != nil {
			t.Errorf("ReadWithin(rules/b.yaml, %d, %s) = %q, %v, want no bytes and ErrOverBound", max, namesWord(names), data, err)
		}
	}
	// A bound outside [0, MaxInt64) is no bound: it is refused, with no bytes,
	// never read as unbounded or as an empty read.
	for _, max := range []int64{-1, math.MinInt64, math.MaxInt64} {
		if data, err := tr.ReadWithin(root, "rules/b.yaml", max, names); err == nil || data != nil {
			t.Errorf("ReadWithin(rules/b.yaml, %d, %s) = %q, %v, want no bytes and an error", max, namesWord(names), data, err)
		}
	}
}

// asRead: ReadWithin of names answers a missing file, a folder and a path
// that leaves the root as Read does.
func asRead(t *testing.T, tr port.Tree, root model.Root, names port.Names) {
	t.Helper()
	if _, err := tr.ReadWithin(root, "rules/gone.yaml", ample, names); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadWithin(rules/gone.yaml, %s) = %v, want fs.ErrNotExist", namesWord(names), err)
	}
	if data, err := tr.ReadWithin(root, "rules", ample, names); err == nil {
		t.Errorf("ReadWithin(rules, %s) = %q, want an error, since it is a folder", namesWord(names), data)
	}
	if _, err := tr.ReadWithin(root, "../away.yaml", ample, names); !errors.Is(err, port.ErrOutside) {
		t.Errorf("ReadWithin(../away.yaml, %s) = %v, want ErrOutside", namesWord(names), err)
	}
}

// namesWord is n as the port's constants are written, for a case's name.
func namesWord(n port.Names) string {
	switch n {
	case port.SoleName:
		return "SoleName"
	case port.AnyName:
		return "AnyName"
	case port.LinkedName:
		return "LinkedName"
	}
	return fmt.Sprintf("Names(%d)", uint8(n))
}
