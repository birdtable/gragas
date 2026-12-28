package publish

import (
	"strings"
	"testing"
)

// TestARulebooksTextChangesNoStructureOfAPage: Markdown, HTML, a pipe, a line
// break and front matter marks in a rulebook's text stay text.
func TestARulebooksTextChangesNoStructureOfAPage(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"# not a heading":       `\# not a heading`,
		"a | b":                 `a \| b`,
		"one\ntwo\r\n\u2028end": "one two end",
		"<script>x</script>":    `\<script\>x\</script\>`,
		"---":                   `\---`,
		"- not a list":          `\- not a list`,
		"1. not a number":       `1\. not a number`,
		":::note":               `\:::note`,
		"[a](b) `c` *d* &amp;":  "\\[a\\](b) \\`c\\` \\*d\\* \\&amp;",
		"wrap an error.":        "wrap an error.",
		"import x from \"y\"":   `&#x69;mport x from "y"`,
		"  export const a = 1":  "&#x65;xport const a = 1",
		"important":             "important",
		// where the word ends, in text, as in code (bodyPlants)
		"import":   "&#x69;mport",
		"import a": "&#x69;mport a",
		"import_a": `&#x69;mport\_a`,
		"import1":  "import1",
		"importé":  "importé",
	} {
		if got := docsInline(in); got != want {
			t.Errorf("docsInline(%q) = %q, want %q", in, got, want)
		}
	}
	want := `title: "a\" --- evil: 1"` + "\n"
	if line := docsFront("title", []string{"a\"\n---\u2028evil: 1"}, false); line != want {
		t.Errorf("front matter = %q, want %q", line, want)
	}
}

// TestAStandingIsShownAsItsSymbolsBesideItsWords: the marks of spec 17.3 stand
// after the standing of 17.2.
func TestAStandingIsShownAsItsSymbolsBesideItsWords(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		in   docsStanding
		want string
	}{
		{docsStanding{Word: "enforced", Trial: true}, `+^ enforced, trial`},
		{docsStanding{Word: "planned", Blocked: true, Unproven: true}, `o\!\* planned, blocked, unproven`},
		{docsStanding{Word: "advisory"}, `- advisory`},
		{docsStanding{Word: "reviewed"}, `\~ reviewed`},
	} {
		if got := c.in.shown(); got != c.want {
			t.Errorf("%+v is shown %q, want %q", c.in, got, c.want)
		}
	}
}

// TestNoTwoIdsGiveOnePagePath: not where case is ignored, and no id leads out
// of its folder.
func TestNoTwoIdsGiveOnePagePath(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for _, id := range []string{
		"go.errors.1", "Go.errors.1", "part:go", "part~go", "part_3ago", "a_b", "a_5fb",
		"..", ".", "../x", "x__41", "_41", "A", "a/b", `a\ b`, "con", "con.x", "_63on", "com1", "é",
	} {
		path, err := docsPath("rules", id)
		if err != nil {
			t.Fatalf("docsPath(%q): %v", id, err)
		}
		name, ok := strings.CutPrefix(path, "rules/")
		if !ok || strings.ContainsAny(name, `/\:`) || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name != strings.ToLower(name) {
			t.Errorf("docsPath(%q) = %q, no plain file of the folder", id, path)
		}
		if stem, _, _ := strings.Cut(name, "."); windowsDevice(stem) {
			t.Errorf("docsPath(%q) = %q names a device", id, path)
		}
		if other, taken := seen[path]; taken {
			t.Errorf("%q and %q give the one path %q", id, other, path)
		}
		seen[path] = id
	}
	if _, err := docsPath("rules", ""); err == nil {
		t.Error("an empty id: no error")
	}
}
