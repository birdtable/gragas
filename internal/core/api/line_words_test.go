package coreapi_test

import (
	"os"
	"strconv"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	porttest "github.com/birdtable/gragas/internal/port/testing"
)

// TestALineToTypeIsAskedForPartByPart: a line of the names list that is
// anchored matches no whole argument, and still hides the line to type when a
// part of one is the name: a part of a folder, in either system's form, the
// name or the folder of a checker, a word of a sentence, which ends at any white
// space. A name that quoting
// splits, and one that goes over two arguments, hide it too. An argument with
// none is given, and under a list that cannot be read no line is, with that said
// as the error and not as a name found.
//
// Risk: a screen that hides a folder's part and gives it in the line below.
// Planted: each argument asked for whole, each mark a part ends at left out,
// the line alone asked for, the arguments alone, a sentence's words not asked for
// as folders, and an unread list let by or not told.
func TestALineToTypeIsAskedForPartByPart(t *testing.T) {
	t.Parallel()
	const anchored = "^zorblax$\n"
	other := otherForm(t)
	for _, c := range []struct {
		list, arg, line string
		hidden          bool
	}{
		{anchored, "/out/zorblax", "", true},
		{anchored, "/out/zorblax/1.2.0", "", true},
		{anchored, other[0], "", true},
		{anchored, other[1], "", true},
		{anchored, "zorblax=/owner/a", "", true},
		{anchored, "a=zorblax", "", true},
		{anchored, "a=/owner/zorblax/b", "", true},
		{"^/owner/a b$\n", "c=/owner/a b", "", true},
		{"^Zor Blax$\n", "/out/Zor Blax/1.2.0", "", true},
		{anchored, "Ask zorblax first.", "", true},
		{anchored, "See zorblax/a.md first.", "", true},
		{anchored, "Ask first:\tzorblax\tand then", "", true},
		{anchored, "Ask zorblax\nfirst.", "", true},
		{anchored, "Ask first zorblax\r\n", "", true},
		{"^Ask zorblax$\n", "Ask zorblax\n", "", true},
		{"zor'blax\n", "/out/zor'blax", `gragas release --releases '/out/zor'\''blax'`, true},
		{"--releases /out\n", "/out/a", "", true},
		{anchored, "/out/zorblaxes/a b=c", "", false},
		{"(\n", "/out/a", "", true},
	} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", c.list)
		argv := []string{"gragas", "release", "--releases", c.arg}
		line := c.line
		if line == "" {
			line = strings.Join(argv, " ")
		}
		got, err := coreapi.HidesLine(w.Ports().Owned, "/names", argv, line)
		if unread := c.list == "(\n"; got != c.hidden || (err != nil) != unread {
			t.Errorf("under %q a line with %q is hidden: %v, err %v; want %v, and an error %v", c.list, c.arg, got, err, c.hidden, unread)
		}
	}
}

// TestAReleasesFolderIsSaidPartByPartInEitherForm: a folder and an owner's
// input typed in the form of the other system each hide a listed name and keep
// the parts around it, and a name that goes over a mark is hidden whole.
//
// Risk: a person who is told of a hidden name and not where the release went.
// Planted: the folder, and the input, split at one mark alone.
func TestAReleasesFolderIsSaidPartByPartInEitherForm(t *testing.T) {
	t.Parallel()
	other := otherForm(t)
	plan := coreapi.ReleasePlan{Inputs: []coreapi.ReleaseInput{{At: "checkers/a/", From: other[2] + madeUpName}}}
	got := releaseUnder(t, plan, other[3]+madeUpName+other[4], hashOf(madeUpName))
	if from := got.Plan.Inputs[0].From; got.Folder != other[5] || from != other[6] {
		t.Errorf("the folder is said as %s, and the input as from %s", got.Folder, from)
	}
	if over := releaseUnder(t, plan, other[7], "^C:.out.made.up$\n"); over.Folder != "<name>" {
		t.Errorf("a name over a mark is said as %s", over.Folder)
	}
}

// TestANoteIsSaidWordByWord: a ready note of a plan, which can hold another
// program's words over more than one line, hides an anchored name wherever white
// space ends it, and every white space in it stands as it was.
//
// Risk: a name said raw because a tab or a newline stands beside it. Planted: a
// note parted at spaces alone, white space joined to one space, and the white
// space around a note lost.
func TestANoteIsSaidWordByWord(t *testing.T) {
	t.Parallel()
	w := porttest.NewWorld(t)
	w.SeedOutside("/names", "^zorblax$\n")
	say, err := coreapi.MaskWords(w.Ports().Owned, "/names")
	if err != nil {
		t.Fatal(err)
	}
	for note, want := range map[string]string{
		noNote:                         "",
		blankNote:                      " \t\n",
		"a zorblax":                    "a <name>",
		"zorblax\n":                    "<name>\n",
		"  zorblax\tb  c\r\n":          "  <name>\tb  c\r\n",
		"a\nzorblax\nb":                "a\n<name>\nb",
		"a\u00a0zorblax\u2028b \xff c": "a\u00a0<name>\u2028b \xff c",
		"zorblaxes azorblax":           "zorblaxes azorblax",
	} {
		if got := coreapi.NoteSaid(note, say); got != want {
			t.Errorf("%q is said as %q, want %q", note, got, want)
		}
	}
}

// TestALineOfAFileIsSaidValueByValue: an anchored name is hidden in a line of a
// file wherever the marks of a config file end it, a name that holds such a mark
// or a space is hidden whole, and the marks stand. A word that only holds the
// name stays, and with no names list the line comes out as it was. The line is
// cut after it was asked for, and one with a login is not said at all.
//
// Risk: a person's own file printed with the name in it, for the quote mark
// beside it. Planted: the line asked for at white space alone, each kind of mark
// left out, what is between two marks not asked for whole, and the line cut
// first.
func TestALineOfAFileIsSaidValueByValue(t *testing.T) {
	t.Parallel()
	const anchored = "^zorblax$\n"
	long := strings.Repeat("a", 52)
	other := otherForm(t)
	for _, c := range []struct{ list, line, want string }{
		{anchored, "owner: zorblax", "owner: <name>"},
		{anchored, `owner: "zorblax"`, `owner: "<name>"`},
		{anchored, "owner = 'zorblax'", "owner = '<name>'"},
		{anchored, `"owner": "zorblax",`, `"owner": "<name>",`},
		{anchored, "extends: ./zorblax/a.yml", "extends: ./<name>/a.yml"},
		{anchored, "- zorblax, b", "- <name>, b"},
		{anchored, `["zorblax", "b"]`, `["<name>", "b"]`},
		{anchored, `{"owner":"zorblax"}`, `{"owner":"<name>"}`},
		{anchored, "owner=zorblax", "owner=<name>"},
		{anchored, "[zorblax]", "[<name>]"},
		{anchored, "{zorblax}", "{<name>}"},
		{anchored, "use(zorblax)", "use(<name>)"},
		{anchored, "`zorblax`", "`<name>`"},
		{anchored, other[8], other[9]},
		{"^Zor Blax$\n", `{owner: "Zor Blax", b}`, `{owner: "<name>", b}`},
		{"^Zor Blax$\n", "owner: Zor Blax\n", "owner: <name>\n"},
		{"^zor:blax$\n", `["zor:blax"]`, `["<name>"]`},
		{"^zor/blax$\n", `owner="zor/blax"`, `owner="<name>"`},
		{"^zor,blax$\n", "a zor,blax b", "a <name> b"},
		{anchored, "[zorblaxes,azorblax,a-zorblax,zorblax_b,zorblax.c,d@zorblax]", "[zorblaxes,azorblax,a-<name>,zorblax_b,<name>.c,d@<name>]"},
		{noList, "\t\"a\":  ['zorblax' ,{b=c}]\t\r\n", ""},
		{noList, noLine, ""},
		{anchored, long + `"zorblax"`, long + `"<name>"`},
	} {
		w := porttest.NewWorld(t)
		w.SeedOutside("/names", c.list)
		say, err := coreapi.MaskWords(w.Ports().Owned, "/names")
		if err != nil {
			t.Fatal(err)
		}
		want := strconv.Quote(c.want)
		if c.want == "" {
			want = strconv.Quote(c.line)
			if len(c.line) > 60 {
				want = strconv.Quote(c.line[:60]) + "…"
			}
		}
		if got := coreapi.SaidLine(c.line, say); got != want {
			t.Errorf("under %q a line is said as\n%s, want\n%s", c.list, got, want)
		}
	}
	const login = "at: \"https://zorblax:b@example.com\""
	if got := coreapi.SaidLine(login, func(string) string { return "" }); !strings.HasPrefix(got, "(not shown: it may hold a login)") {
		t.Errorf("a line with a login is said as %s", got)
	}
}

// noList, noLine, noNote and blankNote name the rows that give nothing.
const (
	noList    = ""
	noLine    = ""
	noNote    = ""
	blankNote = " \t\n"
)

// otherForm is the paths written in the other system's form, one a line: a
// test's input and want, so a file and never a literal.
func otherForm(t *testing.T) []string {
	t.Helper()
	b, err := os.ReadFile("testdata/other-form-paths.txt")
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}
