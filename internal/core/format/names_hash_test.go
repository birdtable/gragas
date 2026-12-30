package format

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/digest"
	"github.com/birdtable/gragas/internal/model/plugin"
	"github.com/birdtable/hatch/namelist"
)

// These lines are what the names hasher gragas held before hatch's
// writes for the stand-in names below: the SHA-256 of
// the words folded to lower case and joined by a space, then of the words run
// together. They were made by that hasher, not by this package, so a reader
// that drifts from the push scan's form turns the test red.
const (
	hashAlex        = "4135aa9dc1b842a653dea846903ddb95bfb8c5a10c504a7fa16e10bc31d1fdf0"
	hashTwoWords    = "a03f1d611645eb53ad16c1af546ca0792dc884505bab57ede80f4dad6b911d3a"
	hashTwoWordsRun = "6875a6f9b0c997b6fe57911bd1e08c027a537eadd44fc4824bc4033719b0aba6"
	hashExampleCorp = "ed1b86576e743486a66278dfaaa58e98a3fc59d845b1d245e41776e89c4aa407"
	hashExampleRun  = "53410ed29282959d64b9cc36e0b47a955e01132d1c52e7c53bae381877453cc2"
	hashThreeWords  = "09388bd41376a6ae891623f1ab595a48345ae43d437e11253b425ce33ea31401"
)

// hashHyphened is the SHA-256 of a stand-in name of two words in lower case with
// its hyphen, made by shasum. The list holds no other line of that name.
const hashHyphened = "9419fabebd36e7a0bbbf887c812653f4c009afc9a7a605f2d4530e23004e73f1"

func hashedNames(t *testing.T) *Names {
	t.Helper()
	n, err := ParseNames([]byte(strings.Join([]string{
		"# made by gragas-dev names hash from stand-in names", hashAlex, hashTwoWords, hashTwoWordsRun, hashExampleCorp, hashExampleRun, hashThreeWords, hashHyphened, "",
	}, "\n")))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestAHashLineMadeByTheScansHasherIsFound: each line the scan's hasher wrote
// for a stand-in name finds that name in a text, in the spellings the scan
// finds it in, and finds nothing in a clean control. Risk: one hash file that
// the push scan reads and this check does not.
func TestAHashLineMadeByTheScansHasherIsFound(t *testing.T) {
	t.Parallel()
	n := hashedNames(t)
	for text, want := range map[string]bool{
		"Wrap the error, Alex.":              true,
		"ALEX":                               true,
		"two words":                          true,
		"the TwoWords type":                  true,
		"twowords":                           true,
		"the ExampleCorp plan":               true,
		"example_corp":                       true,
		"Example Host Name":                  true,
		"example-host-name stays":            true,
		"alexander and alexa":                false, // a name is a whole word, not a prefix
		"Wrap the error and return it.":      false,
		"two or three words":                 false,
		"example host":                       false, // a part of a name is not the name
		"Example Host Name Of Five Words So": true,
		// a hyphenated name hashed in lower case with its hyphen; red while the words alone were hashed
		"the Paper-Lantern plan": true,
		"the paper lantern plan": false, // the list holds it with its hyphen alone
		// a name against a letter of another script; red while the two were one word
		"by Alex\u306f": true,
	} {
		got := n.Find(text)
		if (got != "") != want {
			t.Errorf("Find(%q) = %q, found %v want %v", text, got, got != "", want)
		}
		if got != "" && got != MaskedName {
			t.Errorf("Find(%q) = %q: a hashed name is never printed, only %q", text, got, MaskedName)
		}
	}
}

// TestAHashedAndARegexLineLiveInOneFile: a file holds both forms, comments
// and blanks, and a hash line is not compiled as a pattern (a 64-digit line
// as a regex would match its own digits).
func TestAHashedAndARegexLineLiveInOneFile(t *testing.T) {
	t.Parallel()
	n, err := ParseNames([]byte("# c\n\n" + hashAlex + "\n\\bacme\\b\n" + strings.ToUpper(hashExampleCorp) + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"by Acme":                    "Acme",
		"by Alex":                    MaskedName,
		"the ExampleCorp":            MaskedName, // an upper-case digest is the same hash
		"the " + hashAlex + " digit": "",         // the digits of a hash are not a name
		"nothing here":               "",
	} {
		if got := n.Find(text); got != want {
			t.Errorf("Find(%q) = %q, want %q", text, got, want)
		}
	}
}

// TestAFindingNeverHoldsAHashedName: the finding a hashed name makes has the
// mask where the name was and nothing of the name.
func TestAFindingNeverHoldsAHashedName(t *testing.T) {
	t.Parallel()
	n := hashedNames(t)
	m := n.Find("only Alex would write this")
	if m != MaskedName || strings.Contains(strings.ToLower(m), "alex") {
		t.Errorf("Find = %q, want the mask", m)
	}
}

// A name the list holds only run together is found in text that writes it in
// camel case, where the words are split by the case turning.
func TestANameHeldOnlyRunTogetherIsFoundWrittenInCamelCase(t *testing.T) {
	t.Parallel()
	n, err := ParseNames([]byte(hashExampleRun + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{"made by ExampleCorp": MaskedName, "made by example corp": ""} {
		if got := n.Find(text); got != want {
			t.Errorf("Find(%q) = %q, want %q", text, got, want)
		}
	}
}

// TestANameIsFoundAtTheWordCapAndNotOneOver holds the most words a hashed name
// holds: a name of namelist.MaxWords stand-in words is found by its hash, and one
// of a word more is not, though its text is written out in full. The hash
// lines are made here with SHA-256, not by this package.
// Risk: a cap that drifts, so a long name on the list is never found, or every
// text is hashed in runs of any length.
func TestANameIsFoundAtTheWordCapAndNotOneOver(t *testing.T) {
	t.Parallel()
	stand := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf", "hotel"}[:namelist.MaxWords+1]
	for _, c := range []struct {
		name  string
		words []string
		want  string
	}{
		{"at the cap", stand[:namelist.MaxWords], MaskedName},
		{"one over", stand, ""},
	} {
		n, err := ParseNames([]byte(digest.Hex([]byte(strings.Join(c.words, " "))) + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		text := "made by " + strings.ToUpper(strings.Join(c.words, " ")[:1]) + strings.Join(c.words, " ")[1:]
		if got := n.Find(text); got != c.want {
			t.Errorf("%s: Find(%q) = %q, want %q", c.name, text, got, c.want)
		}
	}
}

// TestMaskFindsANameAgainstAnEscape: an error's words are escaped where the
// error is made, as a plugin that does not open is, so a name after a line end
// or a control character stands against the escape's letters. Mask reads past
// the escape, once or twice written; Find, which judges what a file holds,
// does not.
//
// Risk: the escape and the name read as one word, and the name is printed.
// Planted: Mask asks Find alone.
func TestMaskFindsANameAgainstAnEscape(t *testing.T) {
	t.Parallel()
	const name = "zorbquux"
	const hash = "686869264faf15f92223468b7ace456406cc169c0c12362bc20410dd8c7bbd87"
	for how, line := range map[string]string{"hash": hash, "pattern": string(rune(92)) + "b" + name + string(rune(92)) + "b"} {
		names, err := ParseNames([]byte(line + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		for _, before := range []string{"\n", "\t", "\r", "\a", "\x01", "\u202e", "\U000e0001", "\xff", string(rune(92)) + "\n"} {
			once := plugin.Shown("cannot read:" + before + name)
			for _, said := range []string{once, plugin.Shown(once)} {
				if got := names.Mask(said); strings.Contains(got, name) {
					t.Errorf("%s: Mask(%q) = %q, which says the name", how, said, got)
				}
			}
		}
		if said := plugin.Shown("cannot read:\n" + name); names.Find(said) != "" {
			t.Errorf("%s: Find(%q) = %q, want none", how, said, names.Find(said))
		}
	}
}
