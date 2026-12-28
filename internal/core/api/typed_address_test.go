package coreapi_test

import (
	"slices"
	"strings"
	"testing"

	coreapi "github.com/birdtable/gragas/internal/core/api"
)

// TestAnAddressTypedIsNamedByItsFlag: a command's words hold no address that
// may hold a login, and what is said of one names its flag and nothing of it.
// A flag that may hold a link takes one with a query or a fragment, and is
// refused only a user or a password before the host. Planted failures: every
// flag judged by the rule for a release's address, and none of the flags that
// may hold a link judged.
func TestAnAddressTypedIsNamedByItsFlag(t *testing.T) {
	t.Parallel()
	const bad = "https://someone:made-up@host.example/r"
	links := []string{"attribution", "baseline-owner", "decision", "docs-url", "licence", "locator", "owner", "param",
		"presets-licence", "reason", "rejected", "rule-owner", "statement", "text", "ticket", "title", "waiver-owner"}
	taken := [][]string{{"--path", "src/100%#a"}, {"--from", "ssh://git@host.example/r"}, {"--param", "name=https://host.example/x?id=3"}, {"rules/a#b"}, {"--", "--x"},
		{"//server/share"}, {"--path", "//server/share"}, {"--path=/books/a:b"}, {"--reason", "//server/share is full"}}
	refused := map[string][][]string{
		"an argument": {{bad}, {"--", bad}, {"--", "--" + bad}, {"--" + bad + "?a=b"}, {"-" + bad}, {"https://host.example/r?token=made-up"}, {"//someone:made-up/r"}, {"--//someone:made-up/r"}},
		"--path":      {{"--path", "//someone:made-up/r"}, {"--path=\\\\someone:made-up\\r"}, {"--path", bad}, {"--path=" + bad}, {"--path", "https:/made-up@host.example"}, {"--path", "https://host.example/r?token=made-up"}},
		"--from":      {{"--from", "made-up@host.example/r"}, {"--from=made-up@host.example/r"}, {"--from", "made-up@b=https://host.example/r"}},
		"--checker":   {{"--checker", "name=" + bad}, {"--checker=name=//someone:made-up/r"}},
		"--param":     {{"--param", "name=" + bad}},
	}
	for _, name := range links {
		flag := "--" + name
		refused[flag] = append(refused[flag], []string{flag, "//someone:made-up/r"})
		for _, link := range []string{"https://host.example/x?id=3", "https://host.example/x#c4", "https://host.example/@team", "someone@host.example",
			"https://host.example: the page is down", "https://host.example (ask a@b.example)", "https://localhost:3000, see", "https://localhost:3000.", "https://localhost:3000; and (https://localhost:3000)!"} {
			taken = append(taken, []string{flag, link}, []string{flag + "=" + link})
		}
		refused[flag] = append(refused[flag], []string{flag, bad}, []string{flag + "=" + bad}, []string{flag, bad + "?id=3"}, []string{flag, "https://made-up@host.example is it"},
			[]string{flag, "https://someone:made-up, see"}, []string{flag, "https://someone:made-up@host.example."}, []string{flag, "see " + bad},
			[]string{flag, "//someone:made-up/r"})
	}
	for _, words := range taken {
		if why := coreapi.AddressTyped(append([]string{"gragas", "some"}, words...)); why != "" {
			t.Errorf("%q: %s, want it taken", words, why)
		}
	}
	for named, all := range refused {
		for _, words := range all {
			why := coreapi.AddressTyped(append([]string{"gragas", "some"}, words...))
			if !strings.HasPrefix(why, named+" is ") || strings.Contains(why, "made-up") || strings.Contains(why, "host.example") {
				t.Errorf("%q: %q, want it to name %s and nothing typed", words, why, named)
			}
		}
	}
}

// TestAnAddressFurtherOnIsJudgedForALogin: an address with a login is refused
// wherever it stands in a value, the second of two too: after http and https a
// user alone is one, after any other scheme a user and a password. The refusal
// says how to write the address, and repeats nothing. Ordinary words with a
// colon, an @ or slashes of their own are taken, but for a few.
func TestAnAddressFurtherOnIsJudgedForALogin(t *testing.T) {
	t.Parallel()
	const way = ": write the address without a user or a password"
	for _, value := range []string{
		"see https://made-up@host.example/a.git", "see HTTPS://made-up@host.example/a.git", "see http://made-up@host.example", "(https://made-up@host.example)",
		"see https://someone:made-up@host.example/r for it", "see HTTPS://someone:made-up@host.example/r", "see git+https://made-up@host.example/r",
		"see ssh://someone:made-up@host.example/r", "see postgres://someone:made-up@host.example/r", "see //someone:made-up@host.example/r",
		`see https:\\made-up@host.example\r`, "see https:/made-up@host.example", "a\nhttps://made-up@host.example",
		"https://host.example/a and https://made-up@host.example/b", "https://host.example,https://made-up@host.example",
		"ssh://git@host.example/a, then ssh://someone:made-up@host.example/b", "ssh://git@host.example/a, then https://made-up@host.example/b",
		// a quote may stand in a password, so it ends no host, in a list of words too
		`["http://localhost:$PORT","me@x"]`,
	} {
		for named, words := range map[string][]string{
			"--reason": {"--reason", value}, "--statement": {"--statement=" + value}, "--expiry": {"--expiry", "on " + value}, "an argument": {"at " + value},
		} {
			why := coreapi.AddressTyped(append([]string{"gragas", "some"}, words...))
			if !strings.HasPrefix(why, named+" is ") || !strings.HasSuffix(why, way) || strings.Contains(why, "made-up") || strings.Contains(why, "host.example") {
				t.Errorf("%q: %q, want it to name %s, to say how to write it, and nothing typed", words, why, named)
			}
		}
	}
	// words that hold no login and read as one: a flag for a link takes none
	readAsOne := []string{"ssh://git@host.example/a", "http://localhost:$PORT/x", "http://host:port", coreapi.LoginWord(t, "scoped-at-root"), "src:/@types/x"}
	for _, value := range append(readAsOne,
		coreapi.LoginWord(t, "scoped-below"), "npm:alias@^1.2.3",
		"@latest", "std@1.2.3", "someone@host.example", "mailto:someone@host.example", "a:b", "10:30", "https://host.example/@ann/a", "https://host.example/a?by=ann@host.example",
		"https://host.example/a#ann@host.example", "https://host.example and ask ann@host.example", "//server/share", "a // b: c@d", "ratio 1:/2", "://", "https://", "file:///a/b",
	) {
		for _, words := range [][]string{{"--reason", "Old code, see " + value}, {"--statement=Old code (" + value + ")."}, {"--waiver-owner", "of " + value + ", for now"}, {"old " + value}} {
			refused := len(words) > 1 || strings.HasPrefix(words[0], "--")
			refused = refused && slices.Contains(readAsOne, value)
			why := coreapi.AddressTyped(append([]string{"gragas", "some"}, words...))
			if (why != "") != refused || refused && !strings.Contains(why, "what reads as a login") {
				t.Errorf("%q: %q, want it refused as what reads as a login: %t", words, why, refused)
			}
		}
	}
}

// TestALongReasonOfMarksIsJudged: a value of 64 KiB that is all one mark of an
// address is judged like a short one: taken as it is, and refused with a login
// behind it.
//
// Risk: a long value holds a run up, or its login goes into a plan.
func TestALongReasonOfMarksIsJudged(t *testing.T) {
	t.Parallel()
	for _, part := range []string{coreapi.LoginWord(t, "one-letter"), "https://host.example ", " //", "https:/", "a:b ", "/ ", "@ "} {
		long := "see " + strings.Repeat(part, (64<<10)/len(part))
		if why := coreapi.AddressTyped([]string{"gragas", "some", "--reason", long}); why != "" {
			t.Errorf("64 KiB of %q: %s, want it taken", part, why)
		}
		if why := coreapi.AddressTyped([]string{"gragas", "some", "--reason", long + " https://made-up@host.example/a"}); why == "" {
			t.Errorf("64 KiB of %q and a login behind it: taken, want it refused", part)
		}
	}
}

// TestASourceIsTakenAsTyped: each form of a release's source that init takes, a
// folder among them, is taken as --from.
func TestASourceIsTakenAsTyped(t *testing.T) {
	t.Parallel()
	for _, source := range []string{
		"https://host.example/a.git", "https://host.example:8443/a.git", "http://localhost:3000/a.git",
		"ssh://git@host.example/a.git", "ssh://git@host.example:22/a.git", "ssh://host.example/a.git", "file:///srv/a.git", coreapi.LoginWord(t, "source-rooted"), coreapi.LoginWord(t, "source-rooted-at"),
		coreapi.LoginWord(t, "source-drive"), "rulebook", "../demo",
	} {
		for _, words := range [][]string{{"--from", source}, {"--from=" + source}} {
			if why := coreapi.AddressTyped(append([]string{"gragas", "init"}, words...)); why != "" {
				t.Errorf("%q: %s, want it taken", words, why)
			}
		}
	}
}

// TestAPieceOfACutValueIsShownByItsLetters: the pieces of a value cut at a
// comma are repeated where each is a plain word or path, and none of them where one is
// not, as the pieces of a login are no address any more. Planted failure: each
// piece judged as an address.
func TestAPieceOfACutValueIsShownByItsLetters(t *testing.T) {
	t.Parallel()
	for typed, want := range map[string]string{
		"style": "style", "go,tool-config": "go,tool-config", "v1.2_x, B": "v1.2_x, B",
		"/none/style,src/go": "/none/style,src/go", "https://someone:made,up/too@host.example/r": "(not shown)", "made/up,too@host.example": "(not shown)",
		"https://someone:made,up@host.example": "(not shown)", "someone:made,up@host.example": "(not shown)",
		"https://someone:made,up,too@host.example": "(not shown)", "core,https://someone:made,up@host.example": "(not shown)",
	} {
		pieces := strings.Split(typed, ",")
		if got := strings.Join(coreapi.ShownPieces(pieces, pieces), ","); got != want {
			t.Errorf("%q is repeated as %q, want %q", typed, got, want)
		}
	}
	if got := strings.Join(coreapi.ShownPieces([]string{""}, []string{""}), ","); got != "" {
		t.Errorf("an empty value is repeated as %q, want it empty", got)
	}
}
