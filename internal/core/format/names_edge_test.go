package format

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
)

// The made-up rows of the list's one reading: in an entry with ^ or $ they say
// "no word character before" and "no word character after".
func TestAnAnchorSaysNoWordCharacterStandsBeside(t *testing.T) {
	t.Parallel()
	rows := []struct {
		entry      string
		found, not []string
	}{
		{`^quill$`, []string{"quill", "a quill b", `"quill"`, "quill, b", "x/quill.go", "quill\r", "QUILL b", "équill", "quillß", "\u212aquill", "\u017fquill", "refs/heads/quill", "a list\n\nsee quill"}, []string{"quills", "xquill", "quill_b", "quill9"}},
		{`^quill`, []string{"quill b", "quills", "a quill"}, []string{"xquill", "_quill"}},
		{`quill$`, []string{"a quill", "xquill", "quill b"}, []string{"quills", "quill_"}},
		{`^(quill|marrow)$`, []string{"a marrow b", "Quill:"}, []string{"marrows", "xquill"}},
		{`^quill|marrow$`, []string{"quills", "xmarrow b"}, []string{"xquill", "marrows"}},
		{`(^|\s)quill(\s|$)`, []string{"a quill, b", "(quill)", "quill"}, []string{"xquill", "quills"}},
		{`^élan$`, []string{"a élan b", "ÉLAN", "ßélan"}, []string{"xélan", "élans"}},
		{`^straß$`, []string{"a straß b", "straßé"}, []string{"straße", "xstraß"}},
		{`quill\$`, []string{"a quill$ b"}, []string{"quill"}},
		{`\^quill`, []string{"a ^quill b"}, []string{"quill"}},
		{`quill[^s]`, []string{"quill b", "quillx"}, []string{"quills", "quill"}},
		{`quill`, []string{"xquills"}, []string{"quil"}},
		{`^zork|zorkmid`, []string{"a zorkmid"}, nil},
		{`^zork|zork mid`, []string{"a zork mid"}, nil},
		{`[$]quill`, []string{"a $quill b"}, []string{"quill"}},
		{`[\[]quill`, []string{"a [quill"}, []string{"a quill"}},
		{`[\]x]quill`, []string{"a ]quill", "xquill"}, []string{"a quill"}},
		{`[\w\-]quill`, []string{"-quill"}, []string{"a quill"}},
		{`[\w.-]quill`, []string{".quill"}, []string{"a quill"}},
		{`[\W_]quill`, []string{"_quill"}, []string{"xquill"}},
		{`[\w\s]quill`, []string{"a quill"}, []string{"-quill"}},
		{`[\w\s-]quill`, []string{"-quill"}, []string{".quill"}},
		{`\x71uill$`, []string{"a quill b"}, []string{"quills"}},
		// Each side of an entry has its own mark, a mark is part of the match,
		// and one character stands between two hits.
		{`(quill|quills)$`, []string{"a quills b"}, []string{"quillsx"}},
		{`\bq*`, []string{"a qq"}, []string{"a b"}},
		// what \s takes, and \u.
		{`(?:zor)\sblax`, []string{"zor blax", "zor\u00a0blax", "zor\vblax", "zor\ufeffblax"}, []string{"zorblax"}},
		{`zor[\s-]blax`, []string{"zor\u00a0blax", "zor-blax"}, []string{"zorblax"}},
		{`\u0071uill`, []string{"a quill"}, nil},
		// An escape a finding's words are written with is a space to them too:
		// Mask hides the whole.
		{`^zorblax$`, []string{`a x\nzorblax`}, []string{`x-azorblax`}},
	}
	for _, row := range rows {
		n := mustNames(t, row.entry)
		for _, text := range row.found {
			// an escape is read by Mask alone
			if !strings.Contains(text, `\n`) && n.Find(text) == "" {
				t.Errorf("%q in %q: Find finds none", row.entry, text)
			}
			if got := n.Mask(text); !strings.Contains(got, MaskedName) {
				t.Errorf("%q in %q: not found", row.entry, text)
			}
		}
		for _, text := range row.not {
			if got := n.Find(text); got != "" {
				t.Errorf("%q in %q: Find = %q; want none", row.entry, text, got)
			}
			if got := n.Mask(text); got != text {
				t.Errorf("%q in %q: Mask = %q; want the text", row.entry, text, got)
			}
		}
	}
}

func TestMaskTakesOutWhatEitherReadingHolds(t *testing.T) {
	t.Parallel()
	for entry, row := range map[string][2]string{
		`^zork|zorkmid`:  {"a zorkmid", "a <name>"},
		`^zork|zork mid`: {"a zork mid", "a <name>"},
		`^quill$`:        {"a quill, quills, quill", "a <name>, quills, <name>"},
		`quill`:          {"xquills and QUILL", "x<name>s and <name>"},
		`^(quill)$`:      {"quill quill", "<name> <name>"},
		`zork|zorkmid`:   {"a zorkmid", "a <name>"},
	} {
		if got := mustNames(t, entry).Mask(row[0]); got != row[1] {
			t.Errorf("%q: Mask(%q) = %q; want %q", entry, row[0], got, row[1])
		}
	}
}

// The check reads a line as Mask does, so a name an anchored line of the list
// holds is found inside a line and inside a path.
func TestTheCheckReadsAnAnchoredLineInsideALine(t *testing.T) {
	t.Parallel()
	n := mustNames(t, `^zorbquux$`)
	got := NamesIn(n, nil, "docs/zorbquux.md", []byte("zorbquuxes\nask zorbquux first\n"))
	if len(got) != 2 || got[0].Msg != NamesPathMsg || got[1].Msg != NamesMsg || got[1].Line != 2 {
		t.Errorf("NamesIn = %+v", got)
	}
}

// A name found by its hash is looked for in the text as given, so a pattern
// that takes out a part of it does not leave the rest standing.
func TestMaskFindsAHashedNameAPatternCutsInto(t *testing.T) {
	t.Parallel()
	n := mustNames(t, "two\n"+hashTwoWords)
	if got := n.Mask("a two words b"); got != MaskedName {
		t.Errorf("Mask = %q", got)
	}
}

// A name found by its hash is looked for with each escape of the text read
// as a space, in the text as given.
func TestMaskFindsAHashedNameAcrossAnEscape(t *testing.T) {
	t.Parallel()
	n := mustNames(t, "two\n"+hashTwoWords)
	if got := n.Mask(`a two\nwords b`); got != MaskedName {
		t.Errorf("Mask = %q", got)
	}
}

// A backslash hides no more than the name: a path keeps its other parts, and
// a text of several lines its other words.
func TestMaskKeepsWhatStandsBesideABackslash(t *testing.T) {
	t.Parallel()
	n := mustNames(t, "zork")
	const bs = "\x5c"
	for text, want := range map[string]string{
		strings.Join([]string{"C:", "out", "zork", "1.2.0"}, bs): strings.Join([]string{"C:", "out", "<name>", "1.2.0"}, bs),
		"a " + bs + " b" + "\n" + "c, and the zork file is gone": "a " + bs + " b" + "\n" + "c, and the <name> file is gone",
	} {
		if got := n.Mask(text); got != want {
			t.Errorf("Mask(%q) = %q; want %q", text, got, want)
		}
	}
}

// A name that is percent encoded, or has a sign that shows nothing inside it,
// hides the whole text, and by its hash too. A name that stands plainly beside
// such a sign hides no more than itself.
func TestMaskFindsAnEncodedOrBrokenUpName(t *testing.T) {
	t.Parallel()
	n := mustNames(t, "zork\n"+hashTwoWords)
	for text, want := range map[string]string{
		"a zo%72k b":          MaskedName,
		"a zo\u200brk b":      MaskedName,
		"a two%20words b":     MaskedName,
		"a two wo\u00adrds b": MaskedName,
		"100% zork, and%20so": "100% <name>, and%20so",
	} {
		if got := n.Mask(text); got != want {
			t.Errorf("Mask(%q) = %q; want %q", text, got, want)
		}
	}
}

// A refused line stops the list by its number and says nothing of its text.
// The forms Go's regexp cannot compile are refused as such.
func TestARefusedLineIsSaidByItsNumberAlone(t *testing.T) {
	t.Parallel()
	for _, entry := range []string{
		`quill(?!$)`, `(?<!^)quill`, `(?<!(a|^))quill`, `(?!(?:x|y$))quill`, `^$`, `^`, `q*`,
		`(?>quill$|quill-)marrow`, `(?>x|(^))quill`, `(?(^)quill|marrow)`, `^quill(?(?=x)x|y)`,
		`(?=(^zo|zork))\1x`, `(^zork)\1`, `(?<n>zork)\k<n>$`, `(?<n>zork)\k'n'$`,
		`(quill)?(?(1)x|y)$`, `(?<n>quill)?(?(n)x|y)$`, `^(?<n>quill)(?<-n>x)`, `^(?<a>quill)(?<é-a>x)`,
		`\Aquill`, `(?:quill)\z`, `(?:quill)\Z`, `\Gquill`, `^quill\cA`, `^[[:alpha:]]quill`, `^[^[]quill`,
		`(?i)quill`, `(?-i)quill`, `(?m)^quill`, `(?s)quill.`, `(?U)quill+`, `(?i:quill)`, `zork(?i)quill`, `[\S]quill`, `\ud800quill`, `\p{L}quill`, `\Qquill\E`, `quill\x{41}`, `(zork)-\1`, `zor[[:alpha:]\s]blax`, `zor[[:digit:]\S]blax`, `zor[\s[:alpha:]]blax`, `[[:alpha:][]\s`, `[[:space:]]quill`, `[[:^alpha:]]quill`, `[a-z-[aeiou]]quill`, `[^[]quill`, `zor[[]blax`, `[]x]quill`, `[^]x]quill`, `[]quill`, `[^]quill`, `[\wé]quill`, `[^\w\u00e9]quill`, `[\Wq]uill`, `[^\Wq]uill`, `[\w\W]quill`, `[\W0-z]quill`, `[\--z]quill`, `[+-\-]quill`, `\uD83D\uDE00quill`, `\uD83Dquill`, `(?<=^|,)quill`, `(?#[)^quill`,
	} {
		_, err := ParseNames([]byte("# a comment\n" + entry + "\n"))
		if err == nil {
			t.Errorf("%q: read; want it refused", entry)
			continue
		}
		if msg := err.Error(); !strings.HasPrefix(msg, "line 2 of the names file ") || strings.Contains(msg, "quill") || strings.Contains(msg, "zork") {
			t.Errorf("%q: %q", entry, msg)
		}
	}
}

func mustNames(t *testing.T, lines string) *Names {
	t.Helper()
	n, err := ParseNames([]byte(lines + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAMarkAtTheStartOfTheListIsNoPartOfItsFirstLine: a list that begins with a
// byte order mark reads as it does without one, whether its first line is a
// name, a name's hash or a comment. So does a later line, as where two lists are
// joined. A second mark, or one further in, is a sign of its line.
//
// Risk: an editor saves the list with a mark, and the name on its first line is
// never found. Planted: the mark left on.
func TestAMarkAtTheStartOfTheListIsNoPartOfItsFirstLine(t *testing.T) {
	t.Parallel()
	const mark, text = "\ufeff", "a zorbquux b"
	for what, tc := range map[string]struct {
		list  string
		count int
		found bool
	}{
		"a name":                    {mark + "zorbquux\nother\n", 2, true},
		"a hash":                    {mark + digest.Hex([]byte("zorbquux")) + "\nother\n", 2, true},
		"a comment":                 {mark + "# zorbquux\n", 0, false},
		"the mark alone":            {mark, 0, false},
		"a comment, then a name":    {mark + "# first\nzorbquux\n", 1, true},
		"two marks":                 {mark + mark + "zorbquux\n", 1, false},
		"a mark on the second line": {"other\n" + mark + "zorbquux\n", 2, true},
		"no mark":                   {"zorbquux\nother\n", 2, true},
	} {
		names, err := ParseNames([]byte(tc.list))
		if err != nil {
			t.Errorf("%s: refused: %v", what, err)
			continue
		}
		if names.Len() != tc.count || (names.Find(text) != "") != tc.found || (names.Mask(text) != text) != tc.found {
			t.Errorf("%s: %d names, found %q, shown %q; want %d, found %v", what, names.Len(), names.Find(text), names.Mask(text), tc.count, tc.found)
		}
	}
}

// TestAMarkAtTheStartOfALaterLineIsNoPartOfIt: a line that a byte order mark
// starts reads as it does without one, under the file's own number.
//
// Risk: two lists are joined, the second one's first line is a hash, and its
// name is never found while the check passes. Planted: the mark left on.
func TestAMarkAtTheStartOfALaterLineIsNoPartOfIt(t *testing.T) {
	t.Parallel()
	const mark, text = "\ufeff", "a zorbquux b"
	for what, tc := range map[string]struct {
		line  string
		count int
		found bool
	}{
		"a hash":    {mark + digest.Hex([]byte("zorbquux")), 2, true},
		"a comment": {mark + "# zorbquux", 1, false},
		"a pattern": {mark + "zorb.uux", 2, true},
	} {
		names, err := ParseNames([]byte("# first\nplain\n" + tc.line + "\n"))
		if err != nil {
			t.Errorf("%s: refused: %v", what, err)
			continue
		}
		if names.Len() != tc.count || (names.Find(text) != "") != tc.found || len(names.Unsure()) != 0 {
			t.Errorf("%s: %d names, found %q, warned %q; want %d, found %v, no warning", what, names.Len(), names.Find(text), names.Unsure(), tc.count, tc.found)
		}
	}
	_, err := ParseNames([]byte("# first\nplain\n" + mark + digest.Hex([]byte("zorbquux")) + " 8\n"))
	if bad, ok := errors.AsType[*BadNames](err); !ok || bad.Line != 3 || !errors.Is(err, errHashTail) {
		t.Errorf("64 digits and more behind a mark: %v; want line 3 refused", err)
	}
}

// TestALineWithATabOrAnUnseenSignIsWarnedOfByItsNumber: a line of the list with
// a tab, or a space or sign that does not show, is taken, and warned of by its
// number alone. A plain line, a comment, a blank line, an escape written out, a
// CRLF line end and a byte order mark that starts the file are not warned of.
//
// Risk: a name is written with a sign nobody sees, is never found, and
// nothing says so; or the warning quotes the private list.
func TestALineWithATabOrAnUnseenSignIsWarnedOfByItsNumber(t *testing.T) {
	t.Parallel()
	for what, tc := range map[string]struct {
		line string
		warn bool
	}{
		"a tab before":        {"\tzorbquux", true},
		"a tab after":         {"zorbquux\t", true},
		"a tab inside":        {"zorb\tquux", true},
		"a no-break space":    {"zorb\u00a0quux", true},
		"a zero-width sign":   {"zorb\u200bquux", true},
		"a mark inside":       {"zorb\ufeffquux", true},
		"a plain line":        {"zorbquux", false},
		"plain spaces":        {"  zorb quux ", false},
		"an escape":           {`zorb` + `\tquux`, false},
		"a comment":           {"# zorb\tquux", false},
		"a line of tabs only": {"\t\t", false},
		"a CRLF line end":     {"zorbquux\r", false},
	} {
		names, err := ParseNames([]byte("\ufeff# first\nplain\n" + tc.line + "\nlast\n"))
		if err != nil {
			t.Errorf("%s: refused: %v", what, err)
			continue
		}
		got := names.Unsure()
		if !tc.warn {
			if len(got) != 0 {
				t.Errorf("%s: warned of: %q", what, got)
			}
			continue
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], "line 3 of the names file holds ") || strings.Contains(got[0], "zorb") || strings.Contains(got[0], "quux") {
			t.Errorf("%s: %q; want one warning that names line 3 and nothing of the line", what, got)
		}
	}
}

// TestTheFirstThreeUnsureLinesAreSaidAndTheOthersCounted: of the lines warned
// of, the first three are said one by one and the others by their count in one
// line. No count is said where there is no other.
//
// Risk: a list with a tab on every line fills the screen, or lines past the
// third are passed over in silence.
func TestTheFirstThreeUnsureLinesAreSaidAndTheOthersCounted(t *testing.T) {
	t.Parallel()
	for lines, want := range map[int][]string{
		3: {"line 1 of ", "line 2 of ", "line 3 of "},
		4: {"line 1 of ", "line 2 of ", "line 3 of ", "beside these three: 1"},
		5: {"line 1 of ", "line 2 of ", "line 3 of ", "beside these three: 2"},
	} {
		got := mustNames(t, strings.Repeat("\tzorb\n", lines)).Unsure()
		if len(got) != len(want) {
			t.Errorf("%d lines: %q, want %d warnings", lines, got, len(want))
			continue
		}
		for i := range want {
			if !strings.Contains(got[i], want[i]) || strings.Contains(got[i], "zorb") {
				t.Errorf("%d lines: warning %d is %q, want %q in it and nothing of the line", lines, i+1, got[i], want[i])
			}
		}
	}
}

// TestANameWrittenWithAnUnseenSignIsFoundByItsEscape: a name that is really
// written with a sign that does not show is listed by the sign's escape: it is
// found and not warned of, and the warning of the bare sign offers the escape.
//
// Risk: the warning has the sign taken out of a name that needs it, and the
// name is no longer found.
func TestANameWrittenWithAnUnseenSignIsFoundByItsEscape(t *testing.T) {
	t.Parallel()
	const text = "a zorb\u200cquux b"
	names := mustNames(t, `zorb`+`\u200cquux`)
	if names.Find(text) != "zorb\u200cquux" || names.Mask(text) == text || len(names.Unsure()) != 0 {
		t.Errorf("by its escape: found %q, warned of %q; want it found and not warned of", names.Find(text), names.Unsure())
	}
	if got := mustNames(t, "zorb\u200cquux").Unsure(); len(got) != 1 || !strings.Contains(got[0], "write its escape, \\uXXXX") {
		t.Errorf("by the bare sign: %q; want one warning that offers the escape", got)
	}
}

// TestTheAdviceFitsTheSignTheLineHolds: a sign that four digits can write is to
// be written by its escape, one past U+FFFF by .{1,2} in its place, and a line
// with both is given both. Nothing of the line is said.
//
// Risk: the warning advises an escape that cannot be written, and the line
// stays as it is or is refused.
func TestTheAdviceFitsTheSignTheLineHolds(t *testing.T) {
	t.Parallel()
	const short, long = `write its escape, \uXXXX`, `.{1,2} in its place, which may find a little more`
	for what, c := range map[string]struct{ line, ends string }{
		"four digits":          {"zorb\u200cquux", short},
		"the last of them":     {"zorb\ufff0quux", short},
		"past them":            {"zorb\U000e0061quux", "write " + long},
		"past them, two signs": {"zorb\U000e0061\U000e0101quux", "write " + long},
		"both":                 {"zorb\tquux\U000e0061", short + ", or, for a sign past U+FFFF, " + long},
	} {
		got := mustNames(t, c.line).Unsure()
		if len(got) != 1 || !strings.HasPrefix(got[0], "line 1 of the names file holds ") || !strings.HasSuffix(got[0], "where the name is written with it, "+c.ends) || strings.Contains(got[0], "zorb") {
			t.Errorf("%s: %q; want one warning that ends %q", what, got, c.ends)
		}
	}
}
