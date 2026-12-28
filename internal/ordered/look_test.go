package ordered_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/ordered"
)

func readers() map[string]func([]byte) (any, error) {
	return map[string]func([]byte) (any, error){
		"ParseYAML": ordered.ParseYAML, "ParseTextKeys": ordered.ParseTextKeys, "ParseStrict": ordered.ParseStrict,
		"ParseAliased": ordered.ParseAliased, "ParseAliasedTextKeys": ordered.ParseAliasedTextKeys,
	}
}

func tagLines(n int, end string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("%TAG !t" + strconv.Itoa(i) + "! tag:example.com,2000:" + end)
	}
	return b.String() + "---" + end + "a: 1" + end
}

// deeper is n mappings, each a column deeper, under keys written as key.
func deeper(n int, key string) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(strings.Repeat(" ", i) + key + ":\n")
	}
	return b.String()
}

// long is a document of 8 MiB within the limits.
func long() string { return "a: |\n" + strings.Repeat("  [[[\n", 8<<20/6) }

// stairs is n mappings, each one column deeper than the one over it.
func stairs(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString(strings.Repeat(" ", i) + "k:\n")
	}
	return b.String()
}

// TestADocumentOverALimitIsRefused: more than 16 %TAG lines or
// more than 200 open levels are refused by every reader, naming the line and
// the limit and no text of the document.
func TestADocumentOverALimitIsRefused(t *testing.T) {
	t.Parallel()
	over := strings.Repeat("[", 201)
	for name, c := range map[string]struct{ src, want string }{
		"17 tag lines":                     {tagLines(17, "\n"), "line 17: more than 16 %TAG lines"},
		"17 tag lines, CR":                 {tagLines(17, "\r"), "line 17: more than 16 %TAG lines"},
		"17 tag lines, U+2028":             {tagLines(17, "\u2028"), "line 17: more than 16 %TAG lines"},
		"tag lines after the end":          {"a: 1\n...\n" + tagLines(17, "\n"), "more than 16 %TAG lines"},
		"by indentation":                   {stairs(201), "line 201: more than 200 open levels"},
		"by dashes on a line":              {"secret:\n " + strings.Repeat("- ", 201) + "x\n", "line 2: more than 200 open levels"},
		"by question marks":                {strings.Repeat("? ", 201) + "x\n", "line 1: more than 200 open levels"},
		"by brackets":                      {"a: " + strings.Repeat("[", 201), "line 1: more than 200 open levels"},
		"after a quoted text":              {"a: \"q\n  r\"\nb:\n " + strings.Repeat("- ", 201) + "x\n", "more than 200 open levels"},
		"after a block text":               {"a: |\n  r\nb:\n " + strings.Repeat("- ", 201) + "x\n", "more than 200 open levels"},
		"after a quote in a word":          {"a: it's - \"so\nb:\n " + strings.Repeat("- ", 201) + "x\n", "more than 200 open levels"},
		"levels after an anchor":           {"a: [&x," + over, "more than 200 open levels"},
		"levels after an alias":            {"a: [&x 1, *x," + over, "more than 200 open levels"},
		"levels after a text run on":       {"a: [w\n  \"," + over, "more than 200 open levels"},
		"levels after a key with a colon":  {":k: |\n \"\nb: " + over, "more than 200 open levels"},
		"levels after a quoted key in ?":   {"a: [?\"w\n \"," + over, "more than 200 open levels"},
		"levels after an empty root block": {"--- |\n---\na: " + over, "more than 200 open levels"},
		"tag lines after a comment":        {"a # c\n" + tagLines(17, "\n"), "more than 16 %TAG lines"},
		"tag lines after a run on text":    {"a\n b # c\n" + tagLines(17, "\n"), "more than 16 %TAG lines"},
		"keys with an anchor":              {deeper(201, "&x k"), "more than 200 open levels"},
		"keys with a tag":                  {deeper(201, "!!str k"), "more than 200 open levels"},
		"keys that are lists":              {deeper(201, "[]"), "more than 200 open levels"},
		"keys that are mappings":           {deeper(201, "{}"), "more than 200 open levels"},
		"keys that are an anchor":          {deeper(201, "&x "), "more than 200 open levels"},
		"keys that are a tag":              {deeper(201, "!!null "), "more than 200 open levels"},
		"brackets after a list as a key":   {"a:\n  []: w\n  b: " + over, "more than 200 open levels"},
		"brackets after a block under it":  {"a:\n  []: |\n   w\n  b: " + over, "more than 200 open levels"},
		"tag lines after a mapping":        {"a: b\n" + strings.ReplaceAll(tagLines(17, "\n"), "2000:\n", "2000/\n"), "more than 16 %TAG lines"},
		"8 MiB, then 17 tag lines":         {long() + "...\n" + tagLines(17, "\n"), "more than 16 %TAG lines"},
		"8 MiB, then 201 levels":           {long() + "b: " + over, "more than 200 open levels"},
	} {
		for reader, parse := range readers() {
			_, err := parse([]byte(c.src))
			if !errors.Is(err, ordered.ErrSyntax) || !strings.Contains(err.Error(), c.want) || strings.Contains(err.Error(), "secret") {
				t.Errorf("%s of %s: err = %v, want %q", reader, name, err, c.want)
			}
		}
	}
}

// TestTheLevelLimitHoldsUnderEveryKey: 201 mappings are refused and 200 are
// not, however their keys are written. Risk: a ':' inside a key moves the level
// to where the next line drops it.
func TestTheLevelLimitHoldsUnderEveryKey(t *testing.T) {
	t.Parallel()
	for _, key := range []string{
		"k", "&x k", "!!str k", "[]", "{}", "[a]", "\"a: b\"", "&x ", "!!null ",
		"{a: b}", "[a: b]", "[? a]", "[? a, b]", "&x {a: b}",
	} {
		for n, over := range map[int]bool{200: false, 201: true} {
			_, err := ordered.ParseYAML([]byte(deeper(n, key)))
			if errors.Is(err, ordered.ErrOverLimit) != over {
				t.Errorf("%d levels under %q: err = %v", n, key, err)
			}
		}
	}
}

// TestSixteenTagLinesAreReadAtEveryLineEnd: each line end the parser knows ends
// a line here too. Risk: two tag lines are counted as one.
// boundary: maxTagLines (16 are read, the 17th is refused by its line)
func TestSixteenTagLinesAreReadAtEveryLineEnd(t *testing.T) {
	t.Parallel()
	for _, end := range []string{"\n", "\r", "\r\n", "\u0085", "\u2028", "\u2029"} {
		if _, err := ordered.ParseYAML([]byte(tagLines(16, end))); err != nil {
			t.Errorf("16 lines ending %q: %v", end, err)
		}
		const want = "line 17: more than 16 %TAG lines"
		if _, err := ordered.ParseYAML([]byte(tagLines(17, end))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("17 lines ending %q: err = %v", end, err)
		}
	}
}

// TestADocumentWithinTheLimitsIsNotRefused: what is written in a text or a
// comment opens no level and is no tag line. Risk: a good file is refused.
func TestADocumentWithinTheLimitsIsNotRefused(t *testing.T) {
	t.Parallel()
	dashes, brackets := strings.Repeat("- ", 300), strings.Repeat("[", 300)
	deep := strings.Repeat(" ", 300)
	tags := strings.Repeat("%TAG ! x\n", 20)
	in := func(indent string) string {
		return indent + strings.ReplaceAll(strings.TrimSuffix(tags, "\n"), "\n", "\n"+indent)
	}
	var deeper strings.Builder
	for i := range 250 {
		deeper.WriteString(strings.Repeat(" ", i+2) + "w\n")
	}
	for name, src := range map[string]string{
		"8 MiB within":           long(),
		"16 tag lines":           tagLines(16, "\n"),
		"200 levels":             stairs(200),
		"a literal block":        "a: |\n  " + dashes + brackets + "\n" + deep + "x: 1\n\n" + in("  ") + "\nb: 1\n",
		"a folded block":         "a:\n  - >2-\n    " + dashes + "\n" + deep + brackets + "\nb: 1\n",
		"a block in a list":      "- k: |\n    " + brackets + "\n- 1\n",
		"a block that is all":    "--- |\n  " + brackets + "\n  " + dashes + "\n",
		"a double quoted text":   "a: \"x\n  " + dashes + "\n" + brackets + " \\\" # \n" + in(" ") + "\"\nb: 1\n",
		"a single quoted text":   "a: 'it''s\n  " + dashes + brackets + "\n" + tags + "'\n",
		"a quoted key":           "\"" + brackets + "\": 1\n",
		"a comment":              "# " + dashes + brackets + "\n" + deep + "# x\na: 1 # " + brackets + "\n",
		"a continued plain text": "a: word\n" + deeper.String() + "b: 1\n",
		"a continued quote sign": "a: word\n  \"" + brackets + "\n  | x\nb: 1\n",
		"dashes in a text":       "a: x " + dashes + brackets + "\n",
		"brackets in flow text":  "a: [\"" + brackets + "\", 'b]', c # " + brackets + "\n]\n",
		"many items":             strings.Repeat("- a: 1\n  b: [2]\n", 500),
	} {
		if _, err := ordered.ParseYAML([]byte(src)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}
