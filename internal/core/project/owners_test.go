package project_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/port"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

func ownersFile(lines ...string) []byte {
	return []byte(`{"format":1,"owners":[` + strings.Join(lines, ",") + `]}` + "\n")
}

func ownerLine(rule, key, at string) string {
	return `{"at":` + strconv.Quote(at) + `,"key":` + strconv.Quote(key) + `,"rule":` + strconv.Quote(rule) + `}`
}

func TestAnOwnersFileIsReadWholeOrRefused(t *testing.T) {
	t.Parallel()
	one := ownerLine("r.one", "lint:a", "made-up/auth.ts")
	got, err := project.ParseOwners("owners.json", ownersFile(one, ownerLine("r.one", "lint:b", "made-up/auth.ts"), ownerLine("r.two", "lint:a", "made-up/retry")))
	if err != nil || len(got.Owners) != 3 || got.Owners[0].Rule != "r.one" || got.Owners[0].Key != "lint:a" || got.Owners[2].At != "made-up/retry" {
		t.Fatalf("a whole file: %v %+v", err, got)
	}
	for claim, tc := range map[string]struct{ file, says string }{
		"a part is refused always":          {file: `{"at":"a","key":"k","part":"p","rule":"r.one"}`, says: "part"},
		"a line with no rule":               {file: `{"at":"a","key":"k"}`, says: "rule"},
		"a line with no key":                {file: `{"at":"a","rule":"r.one"}`, says: "key"},
		"a line with no place":              {file: `{"key":"k","rule":"r.one"}`, says: "at"},
		"the root of the project":           {file: ownerLine("r.one", "k", "."), says: "one path"},
		"a path from the root":              {file: ownerLine("r.one", "k", "/a"), says: "one path"},
		"a path that climbs":                {file: ownerLine("r.one", "k", "a/../b"), says: "one path"},
		"a path that ends in a slash":       {file: ownerLine("r.one", "k", "a/"), says: "one path"},
		"a backslash":                       {file: ownerLine("r.one", "k", "a"+`\`+"b"), says: "one path"},
		"a star":                            {file: ownerLine("r.one", "k", "a/*.ts"), says: "one path"},
		"a question mark":                   {file: ownerLine("r.one", "k", "a/?"), says: "one path"},
		"a brace":                           {file: ownerLine("r.one", "k", "a/{b,c}"), says: "one path"},
		"a bracket":                         {file: ownerLine("r.one", "k", "a/[id]"), says: "one path"},
		"the same rule and key twice":       {file: one + "," + ownerLine("r.one", "lint:a", "other.ts"), says: "owner 1"},
		"the same line twice is not joined": {file: one + "," + one, says: "owner 1"},
	} {
		if _, err := project.ParseOwners("owners.json", ownersFile(tc.file)); err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v", claim, err)
		}
	}
	for claim, file := range map[string]string{
		"a file with no owners": `{"format":1}`,
		"a newer format":        `{"format":2,"owners":[]}`,
		"an unknown member":     `{"format":1,"more":1,"owners":[]}`,
	} {
		if _, err := project.ParseOwners("owners.json", []byte(file+"\n")); err == nil {
			t.Errorf("%s is read", claim)
		}
	}
}

// boundary: maxOwnerLines
func TestAnOwnersFileHoldsSoManyLinesAndNotOneMore(t *testing.T) {
	t.Parallel()
	// the cap is the one the package declares
	for n, refused := range map[int]bool{200: false, 201: true} {
		lines := make([]string, n)
		for i := range lines {
			lines[i] = ownerLine("r.one", "lint:"+strconv.Itoa(i), "a")
		}
		// a line past the cap is counted before any is judged
		if refused {
			lines[0] = ownerLine("r.one", "lint:0", "*")
		}
		_, err := project.ParseOwners("owners.json", ownersFile(lines...))
		if (err != nil) != refused || refused && !strings.Contains(err.Error(), "200") {
			t.Errorf("an owners file of %d lines: %v", n, err)
		}
	}
}

// boundary: maxOwnerFile
func TestAnOwnersFileIsReadUpToItsCapAndNotOneByteOver(t *testing.T) {
	t.Parallel()
	const head, tail = `{"format":1,"owners":[{"at":"a","key":"k","rule":"`, `"}]}` + "\n"
	named := names()
	named.Owners = ".gragas/owners.json"
	// the cap is the one the package declares
	for size, refused := range map[int]bool{1 << 20: false, 1<<20 + 1: true} {
		w := porttest.NewWorld(t)
		w.Seed(repoDir, git(map[string]string{
			".gragas/pin.json": cleanPin, "rulebook/parts.yaml": "root\n",
			".gragas/owners.json": head + strings.Repeat("r", size-len(head)-len(tail)) + tail,
		}))
		tree := w.Ports().Tree
		l, err := project.Load(t.Context(), tree, w.Ports().FileNames, port.Readers{Medium: w.Ports().Medium, Remote: w.Ports().Remote}, repoDir, pinName)
		if err != nil {
			t.Fatal(err)
		}
		got, err := project.ReadRecords(tree, l, named)
		_, said := errors.AsType[*project.FileError](err)
		if said != refused || !refused && (err != nil || got.Owners == nil) {
			t.Errorf("an owners file of %d bytes: %v", size, err)
		}
	}
}

// FuzzParseOwners: a file is read as lines that each name one literal path,
// one a rule and key, or refused with none.
func FuzzParseOwners(f *testing.F) {
	for _, doc := range [][]byte{ownersFile(ownerLine("r.one", "lint:a", "a/b")), ownersFile(), []byte("{}\n"), []byte("null\n")} {
		f.Add(doc)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		got, err := project.ParseOwners("owners.json", data)
		if err != nil && got.Owners != nil {
			t.Fatalf("ParseOwners(%q) = %+v, %v; a refusal has no lines", data, got, err)
		}
		seen := map[[2]string]bool{}
		for _, o := range got.Owners {
			k := [2]string{o.Rule, o.Key}
			if seen[k] || o.At == "." || strings.ContainsAny(o.At, `*?[]{}\:`) {
				t.Fatalf("ParseOwners(%q) takes the line %+v", data, o)
			}
			seen[k] = true
		}
	})
}
