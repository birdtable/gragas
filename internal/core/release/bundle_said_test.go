package release_test

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas/internal/core/release"
	"github.com/birdtable/gragas/internal/model"
)

// listed is a made-up listed name, found only as a whole word.
var listed = regexp.MustCompile(`\bzorbquux\b`)

// maskSaid masks the made-up listed name, and a whole text that is a URL with
// a login.
func maskSaid(s string) string {
	if strings.Contains(s, "://") && strings.Contains(s, "@") {
		return "<login>"
	}
	return listed.ReplaceAllString(s, "<name>")
}

// refusedBundle is the refusal of a release whose bundle holds the two members
// given, each as JSON.
func refusedBundle(t *testing.T, contract, format string) *release.Refused {
	t.Helper()
	files := releaseFiles()
	files["bundle.json"] = "{\"contract\":" + contract + ",\"format\":" + format + "}\n"
	_, err := fetch(t, world(t, files), "", nil)
	r, ok := errors.AsType[*release.Refused](err)
	if !ok || r.Cause != release.FileNotPlain {
		t.Fatalf("%v; want it refused as %s", err, release.FileNotPlain)
	}
	return r
}

// TestARefusedBundlesWordIsMaskedBeforeItIsCutOrEscaped: a refusal of a
// bundle's contract or format is masked on the word as it was read, then
// escaped and cut.
//
// Risk: a listed name or a login is said because the cut or the escape came
// before the mask. Planted: the word handed to the refusal cut or escaped.
func TestARefusedBundlesWordIsMaskedBeforeItIsCutOrEscaped(t *testing.T) {
	t.Parallel()
	const version, format = `"` + model.ContractVersion + `"`, `1`
	pad := strings.Repeat("a", 71)
	// each long word is over the cut as it was read, and within it masked
	long := `"` + strings.Repeat("a", 73) + ` zorbquux"`
	repr := `"` + pad + ` zorbquux"`
	login := `"https://bob:` + strings.Repeat("q", 90) + `@example.com/x"`
	for name, c := range map[string]struct{ contract, format, says, not string }{
		"a contract's name across the cut": {long, format, pad + `aa <name>"`, "zorb"},
		"a format's name across the cut":   {version, repr, pad + " <name>'", "zorb"},
		"a contract's login past the cut":  {login, format, `"<login>"`, "qqq"},
		"a format's login past the cut":    {version, login, "'<login>'", "qqq"},
		"a format behind an escape":        {version, `"x\tzorbquux"`, `'x\t<name>'`, "zorb"},
		"a list's word behind an escape":   {version, `["x\tzorbquux"]`, `['x\t<name>']`, "zorb"},
		"a map's words behind an escape":   {version, `{"x\tzorbquux":["y\nzorbquux"]}`, `{'x\t<name>': ['y\n<name>']}`, "zorb"},
		"a login in two words of a list":   {version, `["https://bob:zq","@example.com/x"]`, "format <login> is", "zq"},
	} {
		got, ok := refusedBundle(t, c.contract, c.format).Masked(maskSaid)
		if !ok || !strings.Contains(got, c.says) || strings.Contains(got, c.not) {
			t.Errorf("%s: masked = %q, %v; want it to say %q", name, got, ok, c.says)
		}
	}
}

// TestALongWordOfABundleIsSaidCut: a refusal says an ordinary long word
// cut between two words within eighty bytes, and Masked with nothing to mask says the same.
func TestALongWordOfABundleIsSaidCut(t *testing.T) {
	t.Parallel()
	const version = `"` + model.ContractVersion + `"`
	word := `"` + strings.Repeat("aaaa ", 20) + `"`
	said := strings.Repeat("aaaa ", 15) + "aaaa..."
	for name, c := range map[string]struct{ contract, format, says string }{
		"a contract": {word, `1`, `contract "` + said + `" is not`},
		"a format":   {version, word, "format '" + said + " is not"},
	} {
		r := refusedBundle(t, c.contract, c.format)
		if !strings.Contains(r.Msg, c.says) {
			t.Errorf("%s: %q; want it to say %q", name, r.Msg, c.says)
		}
		if got, ok := r.Masked(maskSaid); !ok || got != r.Msg {
			t.Errorf("%s: masked = %q, %v; want %q", name, got, ok, r.Msg)
		}
	}
}

func TestAWithdrawnListsUnknownKeyIsNotSaidWithALogin(t *testing.T) {
	t.Parallel()
	for name, list := range map[string]string{
		"at the top":     "\"https://bob:zq@example.com/x\": 1\n",
		"in the archive": "format: 1\narchived:\n  \"https://bob:zq@example.com/x\": 1\n",
		"in an entry":    "format: 1\nwithdrawn:\n  - \"https://bob:zq@example.com/x\": 1\n",
	} {
		_, err := release.ParseWithdrawn([]byte(list))
		if err == nil || strings.Contains(err.Error(), "zq@") || !strings.Contains(err.Error(), "is no key of the withdrawn list here") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
