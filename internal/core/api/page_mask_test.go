package coreapi

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// TestAFileHidesAListedNameHoweverItIsSpelled: a name only an escape spells is
// hidden in a value and in a key, in .json and .jsonl, a file with no name
// stays byte for byte, and two keys or paths that hiding makes one, and a
// .json or .jsonl that does not decode to its end, are not ready.
func TestAFileHidesAListedNameHoweverItIsSpelled(t *testing.T) {
	t.Parallel()
	names, err := format.ParseNames([]byte("zorbquux\nblivet\n"))
	if err != nil {
		t.Fatal(err)
	}
	const plain = "{ \"b\":1.50,  \"a\":\"<kept>\" }\n\n{\"a\":2}\n"
	for _, ext := range []string{".json", ".jsonl", ".JSON", ".JsonL"} {
		out, err := maskedFiles([]model.File{
			{Path: "value" + ext, Data: []byte(`{"a":"zorb\u0071uux"}`)},
			{Path: "key" + ext, Data: []byte(`{"zorb\u0071uux":1}`)},
			{Path: "plain" + ext, Data: []byte(plain)},
		}, names)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range out[:2] {
			if s := string(f.Data); strings.Contains(s, "zorb") || !strings.Contains(s, format.MaskedName) {
				t.Errorf("%s: %s", f.Path, s)
			}
		}
		if string(out[2].Data) != plain {
			t.Errorf("%s with no name changed: %q", ext, out[2].Data)
		}
	}
	// a page with a backslash far from a name keeps every other word
	const bs = "\x5c"
	page := "a " + bs + "| b" + "\n\n" + "the zorbquux file stays"
	guide, err := maskedFiles([]model.File{{Path: "guide.md", Data: []byte(page)}}, names)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := string(guide[0].Data), strings.Replace(page, "zorbquux", format.MaskedName, 1); got != want {
		t.Errorf("a page with a backslash: %q", got)
	}
	// a key given twice keeps one value, so only the text as written still holds
	// the name behind its escape, here under an anchored line
	anchored, err := format.ParseNames([]byte("^zorbquux$\n"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := maskedFiles([]model.File{{Path: "twice.json", Data: []byte(`{"a":"one zorb\u0071uux now","a":"x"}`)}}, anchored)
	if err != nil {
		t.Fatal(err)
	}
	if s := string(out[0].Data); strings.Contains(s, "zorb") {
		t.Errorf("a key given twice: %s", s)
	}
	// the value a key given twice drops is read as any other
	for _, first := range []string{"zorb" + bs + "u200bquux", "zorb%71uux"} {
		out, err := maskedFiles([]model.File{{Path: "twice.json", Data: []byte(`{"a":"` + first + `","a":"x"}`)}}, anchored)
		if err != nil {
			t.Fatal(err)
		}
		if s := string(out[0].Data); strings.Contains(s, "zorb") {
			t.Errorf("a key given twice, %s first: %s", first, s)
		}
	}
	for said, files := range map[string][]model.File{
		"two keys":  {{Path: "rules.jsonl", Data: []byte(`{"zorbquux":1,"blivet":2}`)}},
		"two files": {{Path: "tests/zorbquux.txt"}, {Path: "tests/blivet.txt"}},
		// a file the names list cannot be held against to its end
		"cut.json is not JSON to its end": {{Path: "cut.json", Data: []byte(`{"a":"zorb\u0071uux"`)}},
		".jsonl is not JSON to its end":   {{Path: "zorbquux.jsonl", Data: []byte("{}\n{\"a\":\"zorb\\u0071uux\"}x\n")}},
	} {
		out, err := maskedFiles(files, names)
		if !errors.Is(err, ErrNotReady) || out != nil || !strings.Contains(err.Error(), said) {
			t.Errorf("%s: %v %v", said, out, err)
			continue
		}
		if s := err.Error(); strings.Contains(s, "zorbquux") || strings.Contains(s, "blivet") {
			t.Errorf("the error says a name: %s", s)
		}
	}
}
