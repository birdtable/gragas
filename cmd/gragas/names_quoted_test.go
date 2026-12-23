package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/go-shell/shell"

	coreapi "github.com/birdtable/gragas/internal/core/api"
	hosttrust "github.com/birdtable/gragas/internal/host/trust"
)

// inJSON is s as a JSON string holds it: these rows' words need no more than
// a backslash before each backslash and double quote.
func inJSON(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func pasted(t *testing.T, d shell.Dialect, s string) string {
	t.Helper()
	line, err := shell.Quote(d, []string{"x", s})
	if err != nil {
		t.Fatal(err)
	}
	return line
}

// maskOf is the masking of a list of one line.
func maskOf(t *testing.T, line string) func(string) string {
	t.Helper()
	mask, err := coreapi.MaskWords(namesAt(line+"\n"), "/names")
	if err != nil {
		t.Fatal(err)
	}
	return mask
}

// TestAnApostropheIsReadInAQuotedWord: a name with an apostrophe is found in a
// word quoted for a POSIX shell, also inside JSON or %q, by a line of the list
// and by its hash.
//
// Risk: a message says a listed name.
func TestAnApostropheIsReadInAQuotedWord(t *testing.T) {
	t.Parallel()
	// the hash of the two words the apostrophe parts
	const hashed = "68ba51f4ea8412a4c9099b002e4322069736a8b69f40e15812e5549b4a637aac"
	for name, lines := range map[string][]string{
		"zorb'quux": {"zorb'quux", hashed}, "zo'rb'quux": {"zo'rb'quux"}, "'zorbquux": {"'zorbquux"},
		"zorbquux'": {"zorbquux'"}, "zorb''quux": {"zorb''quux", hashed},
		`zorb'quux"x`: {`zorb'quux"x`}, "zorb'quux" + `\x`: {"zorb'quux" + `\` + `\x`},
	} {
		quoted := hosttrust.Quote("srv/" + name + "/pin")
		for _, line := range lines {
			mask := maskOf(t, line)
			for how, text := range map[string]string{
				"quoted": quoted, "in JSON": inJSON(quoted), "quoted by %q": fmt.Sprintf("%q", quoted),
				"%q quoted": hosttrust.Quote(fmt.Sprintf("%q", name)),
			} {
				if got := mask("the folder " + text); got == "the folder "+text {
					t.Errorf("%q by %q, %s: %q stays", name, line, how, got)
				}
			}
		}
	}
}

// TestAQuotedTextWithNoListedNameStays: quoting with no listed name in it is
// left byte for byte.
func TestAQuotedTextWithNoListedNameStays(t *testing.T) {
	t.Parallel()
	mask := maskOf(t, "zorbquux")
	for _, text := range []string{
		hosttrust.Quote("srv/it's here/pin"), `'a'\''b'`, `it''s`, `say \"no\"`, `a^b`, `at out\\pin`,
	} {
		if got := mask(text); got != text {
			t.Errorf("%q is masked %q", text, got)
		}
	}
}

// TestAListedNameIsReadInEachShellsAndEncodersQuoting: a name with a mark
// that PowerShell doubles, cmd sets a caret before, or %q and JSON set a
// backslash before, is found in what they write.
//
// Risk: a line to paste, or a quoted error, says a listed name.
func TestAListedNameIsReadInEachShellsAndEncodersQuoting(t *testing.T) {
	t.Parallel()
	for _, mark := range []string{"'", "‘", "’", "‚", "‛"} {
		name := "zorb" + mark + "quux"
		for _, d := range []shell.Dialect{shell.POSIX, shell.PowerShell} {
			if text := pasted(t, d, name); maskOf(t, name)(text) == text {
				t.Errorf("%v: %q stays", d, text)
			}
		}
	}
	for _, name := range []string{`zorb"quux`, "zorb&quux", "zorb^quux", "zorb<quux"} {
		if text := pasted(t, shell.Cmd, name); maskOf(t, strings.ReplaceAll(name, "^", `\^`))(text) == text {
			t.Errorf("cmd: %q stays", text)
		}
	}
	for name, line := range map[string]string{`zorb"quux`: `zorb"quux`, "zorb" + `\` + "quux": `zorb\\quux`} {
		mask := maskOf(t, line)
		for how, text := range map[string]string{"%q": fmt.Sprintf("%q", name), "JSON": inJSON(name), "%q quoted": hosttrust.Quote(fmt.Sprintf("%q", name))} {
			if mask(text) == text {
				t.Errorf("%s: %q stays", how, text)
			}
		}
	}
}
