package coreapi

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

const fileLogin = "https://someone:kumquat@host.example/r"

// TestAPagesFilesSayNoLoginInAnAddress: the files a page is made from hide a
// login in path and text, with a names list and with none. A file with no
// login, and one that is no text, keeps its bytes.
//
// Risk: a password in a rulebook's file is published with its page.
func TestAPagesFilesSayNoLoginInAnAddress(t *testing.T) {
	t.Parallel()
	listed, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	const hidden = loginNotShown
	kept := map[string]string{
		"clean.md":    "see ssh://git@host.example/r  and me@host.example: now\n",
		"clean.json":  "{ \"z\": \"<b>\",\n  \"a\": [1.50, \"me@host.example\"] }\n",
		"clean.jsonl": "{\"b\":1,\"a\":2}\n{ }\n",
		"bytes.wasm":  "\x00caf\xe9 " + fileLogin,
	}
	changed := map[string]struct{ was, is string }{
		"latin.txt":   {"caf\xe9 " + fileLogin + "\n", "caf\xe9 " + hidden + "\n"},
		"guide.md":    {"see " + fileLogin + "  now\n", "see " + hidden + "  now\n"},
		"a.json":      {`{"url":"` + fileLogin + `","` + fileLogin + `":1}`, `{"` + hidden + `":1,"url":"` + hidden + `"}` + "\n"},
		"a.jsonl":     {"{\"x\":1}\n{\"url\":\"" + fileLogin + "\"}\n", "{\"x\":1}\n{\"url\":\"" + hidden + "\"}\n"},
		"escape.json": {`{"url":"https:\/\/someone:kumquat@host.example\/r"}`, `{"url":"` + hidden + `"}` + "\n"},
		"two.json": {`{"https://a:kumquat@host.example":1,"https://b:kumquat@host.example":2,"https://c:kumquat@host.example":3}`,
			`{"` + hidden + `":1,"` + hidden + ` 2":2,"` + hidden + ` 3":3}` + "\n"},
	}
	for _, names := range []*format.Names{nil, listed} {
		for path, data := range kept {
			got, err := shownFiles([]model.File{{Path: path, Data: []byte(data)}}, names)
			if err != nil || got[0].Path != path || string(got[0].Data) != data {
				t.Errorf("list %v: %s is shown as %q, %v; want it as it stands", names != nil, path, got, err)
			}
		}
		for path, want := range changed {
			got, err := shownFiles([]model.File{{Path: path, Data: []byte(want.was)}}, names)
			if err != nil || string(got[0].Data) != want.is {
				t.Errorf("list %v: %s is shown as %q, %v; want %q", names != nil, path, got, err, want.is)
			}
		}
		got, err := shownFiles([]model.File{
			{Path: "p/https:/a:kumquat@example.invalid" + ".json", Data: []byte(`{"n":"zorbquux"}`)},
			{Path: "p/https:/b:kumquat@example.invalid" + ".json", Data: []byte(`{}`)},
		}, names)
		if err != nil || got[0].Path != hidden+".json" || got[1].Path != hidden+" 2.json" {
			t.Errorf("list %v: two paths of one login are shown as %q, %v", names != nil, got, err)
		}
		if names != nil && (err != nil || strings.Contains(string(got[0].Data), "zorbquux")) {
			t.Errorf("a path's login takes the listed name's step from its file: %q, %v", got, err)
		}
		got, err = shownFiles([]model.File{{Path: "p/https:/a:kumquat@host.example x.json", Data: []byte(`{}`)}}, names)
		if err != nil || got[0].Path != hidden+" x.json" {
			t.Errorf("list %v: a path that keeps its ending is shown as %q, %v", names != nil, got, err)
		}
	}
}

// TestAPagesFileThatIsNotJSONIsJudgedAsText: with no names list a file of JSON
// that does not read to its end is judged as text, and the page is made; with a
// list it is refused.
//
// Risk: a page that was made is refused, or a password in a broken file shown.
func TestAPagesFileThatIsNotJSONIsJudgedAsText(t *testing.T) {
	t.Parallel()
	listed, err := format.ParseNames([]byte("zorbquux\n"))
	if err != nil {
		t.Fatal(err)
	}
	files := []model.File{{Path: "a.json", Data: []byte("// " + fileLogin + "\n{}")}}
	got, err := shownFiles(files, nil)
	if want := "// " + loginNotShown + "\n{}"; err != nil || string(got[0].Data) != want {
		t.Errorf("with no list: %q, %v; want %q", got, err, want)
	}
	if _, err := shownFiles(files, listed); err == nil {
		t.Error("with a list: a file that is not JSON was taken")
	}
}
