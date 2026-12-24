package coreapi_test

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model"
)

// TestAProjectOnAReleaseIsNeverRefusedForItsCheckersRows: a release whose row
// of checkers.jsonl has no tests and a publisher no owner allows, from before
// gragas release asked for either, is fetched, taken by init and checked, and
// no check says a word of it: the refusals judge a rulebook being
// released, never a project that uses a finished one.
func TestAProjectOnAReleaseIsNeverRefusedForItsCheckersRows(t *testing.T) {
	t.Parallel()
	const code = "package house\n"
	sum, err := release.CodeDigest([]model.File{{Path: "check.go", Data: []byte(code)}})
	if err != nil {
		t.Fatal(err)
	}
	row := `{"name":"house","tool":"golangci-lint","publisher":"nobody","licence":"MIT","digest":"` + sum + `"}` + "\n"
	refused := []string{"it has no tests", "checker publishers", "second reviewer"}
	unsaid := func(when string, got any) {
		t.Helper()
		data, err := json.Marshal(got)
		if err != nil {
			t.Fatalf("%s: %v", when, err)
		}
		for _, words := range refused {
			if strings.Contains(string(data), words) {
				t.Errorf("%s says %q of a finished release:\n%s", when, words, data)
			}
		}
	}

	// init, which fetches the release
	w, root, f := projectInitWorldOf(t, map[string]string{format.RulebookFile: releaseJSON(followed(t)), "checkers.jsonl": row, "checkers/house/check.go": code}, "")
	// a check by a publisher the project has not said yes to is refused
	f.Publishers = []string{"nobody"}
	out := newProjectInit(t, w, root, f, true).Apply(t.Context(), "")
	if out.Word != model.Done {
		t.Fatalf("init = %+v; want it done: %+v", out, out.Refusal)
	}

	// check
	files := map[string]string{"a.json": "{}\n", ".git": "gitdir: elsewhere\n"}
	pw, l, a := releaseWorldOf(t, testedAt("0.1.0"), "2.5.0", "v1.0.0", files)
	pw.SeedAssets(realContractSchemas(t))
	pw.Seed(releasesCache, nil)
	a.Releases = coreapi.Releases{Cache: releasesCache, Contracts: pw.Ports().Schema}
	bundle := boundBundle(t, "1.1.0", "k")
	tree := releaseBook(testedAt("0.1.0"), "k")
	tree[format.RulebookFile], tree["checkers.jsonl"] = bundle, row
	tree["checkers/house/check.go"] = code
	readStandIns(pw.World)
	pw.SeedRelease(bookFrom, "v1.1.0", tree)
	copied, err := releasedRoot(t.Context(), pw.Ports().Medium, bookFrom, "v1.1.0")
	if err != nil {
		t.Fatal(err)
	}
	treeSum, err := pw.Ports().Remote.Sum(t.Context(), copied)
	if err != nil {
		t.Fatal(err)
	}
	files[".gragas/pin.json"] = `{"content_hash":"` + treeSum + `","format":1,"rulebook":"example","source":"` + bookFrom + `","tags":["part:go"],"version":"1.1.0"}` + "\n"
	const locked = "1111111111111111111111111111111111111111"
	pw.SeedTag(bookFrom, "v1.1.0", "2222222222222222222222222222222222222222", "release example 1.1.0\n\nfingerprint: "+treeSum+"\n")
	files[".gragas/lock.json"] = lockJSON("example", "1.1.0", digest.Prefixed([]byte(bundle)), locked, treeSum)
	pw.Seed(string(l.Root), files)
	got, err := coreapi.CheckProjectAt(t.Context(), pw.Ports(), string(l.Root), ".gragas/pin.json", a)
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	// only a check that read release 1.1.0 and went to its end says its tag moved
	if !slices.ContainsFunc(got.NotChecked, func(n model.NotChecked) bool { return strings.Contains(n.Msg, "the tag for 1.1.0 moved") }) {
		t.Fatalf("check did not answer of release 1.1.0: %+v", got.NotChecked)
	}
	unsaid("check", got)
}
