package coreapi_test

import (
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
	links := []string{"baseline-owner", "decision", "docs-url", "licence", "owner", "param", "presets-licence",
		"reason", "rule-owner", "statement", "ticket", "waiver-owner"}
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
