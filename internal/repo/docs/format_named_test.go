package docs

import (
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// What the prose of docs/format names outside its field tables exists: a
// field written as a path is a field of a schema, and a file of the fixture
// is there. A path the page of rules writes under a key of a rule line is in no
// schema: a test of internal/core/api holds it.

// ruleLinePage is the page of rules.
const ruleLinePage = formatDocsDir + "rules.md"

var (
	namedField  = regexp.MustCompile("`([a-z_]+(?:\\[\\])?(?:\\.[a-z_]+(?:\\[\\])?)+|[a-z_]+\\[\\])`")
	namedSpan   = regexp.MustCompile("`(internal/host/assets/fixture/[^`]*)`")
	namedLinked = regexp.MustCompile(`\]\(([^)#]*assets/fixture/[^)#]*)`)
)

// notations are the dotted words that are no field: the shape of a path, of an
// id and of a version.
func notations() []string {
	return []string{"a.b", "a[].b", "part.concern.number", "name.part.concern.number", "major.minor.patch"}
}

// ofRuleLine says f is a path under a key of a rule line that holds others.
func ofRuleLine(f string) bool {
	first, _, _ := strings.Cut(f, ".")
	return slices.Contains([]string{"reasoning", "sources[]", "exemptions[]", "pairs[]", "bindings[]"}, first)
}

func fileName(s string) bool {
	return slices.Contains([]string{".yaml", ".json", ".jsonl"}, path.Ext(s))
}

// namedProblems says what the pages of w name that does not exist. A field is
// a schema's path, or the end of one as a page about that object writes it.
func namedProblems(w docWorld, s schemaSet) []string {
	var fields []string
	for n := range s.byName {
		for _, f := range s.fields(n) {
			fields = append(fields, "."+f.path)
		}
	}
	var out []string
	for _, name := range w.names() {
		if !strings.HasPrefix(name, formatDocsDir) {
			continue
		}
		text := w.docs[name]
		for _, m := range namedField.FindAllStringSubmatch(text, -1) {
			f := m[1]
			if fileName(f) || slices.Contains(notations(), f) || name == ruleLinePage && ofRuleLine(f) {
				continue
			}
			if !slices.ContainsFunc(fields, func(have string) bool { return strings.HasSuffix(have, "."+f) }) {
				out = append(out, name+": "+f+" is no field of a schema")
			}
		}
		var files []string
		for _, m := range namedSpan.FindAllStringSubmatch(text, -1) {
			files = append(files, m[1])
		}
		for _, m := range namedLinked.FindAllStringSubmatch(text, -1) {
			files = append(files, path.Join(path.Dir(name), m[1]))
		}
		for _, f := range files {
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(f))); err != nil {
				out = append(out, name+": "+f+" is no file of the fixture")
			}
		}
	}
	return out
}

func TestEveryFieldAndFixtureFileTheFormatSpecNamesExists(t *testing.T) {
	t.Parallel()
	w := readDocWorld(t)
	s, err := loadSchemas()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range namedProblems(w, s) {
		t.Error(p)
	}
	terms := w.docs["docs/format/terms.md"]
	tests := []struct{ name, extra, says string }{
		{"a field no schema has", "\nSee `terms[].colour`.\n", "terms[].colour is no field of a schema"},
		{"a fixture file that is not there", "\nSee `internal/host/assets/fixture/base/none.yaml`.\n", "base/none.yaml is no file of the fixture"},
		{"a link to a fixture file that is not there", "\n[it](../../internal/host/assets/fixture/base/gone.md)\n", "base/gone.md is no file of the fixture"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := namedProblems(w.planted("docs/format/terms.md", terms+tc.extra), s)
			if !slices.ContainsFunc(got, func(p string) bool { return strings.Contains(p, tc.says) }) {
				t.Errorf("said %q, want a problem saying %q", got, tc.says)
			}
		})
	}
}
