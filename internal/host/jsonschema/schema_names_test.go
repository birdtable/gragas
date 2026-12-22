package jsonschema_test

import (
	"io/fs"
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestNoFormatSchemaNamesATool: a tool is a plugin's, so no schema of the
// format names one. The names are those of gate/tool-names.txt, each a whole
// word in any case, so none is written here.
func TestNoFormatSchemaNamesATool(t *testing.T) {
	t.Parallel()
	repo := os.DirFS("../../..")
	list, err := fs.ReadFile(repo, "gate/tool-names.txt")
	if err != nil {
		t.Fatal(err)
	}
	var spellings []string
	for line := range strings.Lines(string(list)) {
		if f := strings.Fields(line); len(f) > 1 && f[0] != "#" && f[0] != "!" {
			for _, s := range f[1:] {
				spellings = append(spellings, regexp.QuoteMeta(s))
			}
		}
	}
	files, err := fs.Glob(repo, "internal/host/assets/format/schema/v3/*.json")
	if err != nil || len(files) == 0 || len(spellings) == 0 {
		t.Fatalf("read %d schemas and %d spellings, %v: want some of each", len(files), len(spellings), err)
	}
	named := regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(` + strings.Join(spellings, "|") + `)(?:$|[^a-z0-9])`)
	for _, name := range files {
		body, err := fs.ReadFile(repo, name)
		if err != nil {
			t.Fatal(err)
		}
		if m := named.FindStringSubmatch(string(body)); m != nil {
			t.Errorf("%s names %s: a tool's name is its plugin's", name, m[1])
		}
	}
}
