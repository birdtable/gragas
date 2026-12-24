package release_test

import (
	"maps"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// hides stands for a names list of one made-up name.
func hides(text string) string { return strings.ReplaceAll(text, "zorbquux", "<name>") }

// TestAReleaseWithAListedNameIsNotTagged: a release folder that holds a listed
// name, in a path or in a file of any ending, is refused in words that say
// neither the name nor the place. A file that is no text by its bytes is
// counted, and with no list nothing is asked.
//
// Risk: a tag is made of a folder that holds a listed name.
func TestAReleaseWithAListedNameIsNotTagged(t *testing.T) {
	t.Parallel()
	for label, c := range map[string]struct {
		put      map[string]string
		say      func(string) string
		refused  bool
		unjudged int
	}{
		"a folder's name":           {map[string]string{"go/zorbquux/a.yaml": "rules: []\n"}, hides, true, 0},
		"a file's name":             {map[string]string{"go/zorbquux.yaml": "rules: []\n"}, hides, true, 0},
		"the path of a binary file": {map[string]string{"go/zorbquux.bin": "\x00asm"}, hides, true, 0},
		"the changelog":             {map[string]string{"changelog.json": "{\"releases\":[],\"note\":\"zorbquux\"}\n"}, hides, true, 0},
		"a pair":                    {map[string]string{"pairs/go.errors.1/1/bad.go.txt": "package a\n\n// zorbquux\n"}, hides, true, 0},
		"a check's file":            {map[string]string{"checkers/no-loops/index.js": "// zorbquux\n"}, hides, true, 0},
		"text named as an image":    {map[string]string{"go/a.png": "zorbquux\n"}, hides, true, 0},
		"text that is not UTF-8":    {map[string]string{"go/a.txt": "\xff zorbquux\n"}, hides, true, 0},
		"no text named as text":     {map[string]string{"go/a.yaml": "\x00 zorbquux\n", "go/b.bin": "\x00asm"}, hides, false, 2},
		"no listed name":            {map[string]string{"go/a.txt": "zorb quux\n"}, hides, false, 0},
		"no list":                   {map[string]string{"go/zorbquux.txt": "zorbquux\n", "go/b.bin": "\x00asm"}, nil, false, 0},
	} {
		t.Run(label, func(t *testing.T) {
			t.Parallel()
			w := porttest.NewWorld(t)
			files := asPackage(t, releaseFiles(), name)
			maps.Copy(files, c.put)
			book := w.Seed("/releases/"+version, files)
			plan, err := release.PlanTag(w.Ports().Tree, book, walkedAs(t, w, book, aSum), c.say)
			if !c.refused {
				if err != nil || plan.Files != len(files) || plan.Unjudged != c.unjudged {
					t.Errorf("PlanTag = %+v, %v; want %d files, %d of them not judged", plan, err, len(files), c.unjudged)
				}
				return
			}
			refusedAs(t, err, release.ListedName)
			for at := range c.put {
				if said := err.Error(); strings.Contains(said, "zorbquux") || strings.Contains(said, "<name>") || strings.Contains(said, at) {
					t.Errorf("the refusal says the name or the place: %s", said)
				}
			}
		})
	}
}

// TestAFileTooLargeToReadIsNotPassedOver: a file past the bound a release file
// is read to is refused where a list is asked, not counted as one not judged.
//
// Risk: a large file goes out with a listed name in it.
func TestAFileTooLargeToReadIsNotPassedOver(t *testing.T) {
	t.Parallel()
	large := make([]byte, release.MaxFile+1)
	read := func(string) ([]byte, error) { return large, nil }
	_, err := release.Unlisted([]string{"go/a.bin"}, read, hides)
	refusedAs(t, err, release.FileNotPlain, "go/a.bin")
	if _, err := release.Unlisted([]string{"go/a.bin"}, read, nil); err != nil {
		t.Errorf("with no list: %v; want nothing asked", err)
	}
}
