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
	taken := [][]string{{"--path", "src/100%#a"}, {"--from", "ssh://git@host.example/r"}, {"--param", "name=https://host.example/x?id=3"}, {"rules/a#b"}, {"--", "--x"}}
	refused := map[string][][]string{
		"an argument": {{bad}, {"--", bad}, {"--", "--" + bad}, {"--" + bad + "?a=b"}, {"-" + bad}, {"https://host.example/r?token=made-up"}},
		"--path":      {{"--path", bad}, {"--path=" + bad}, {"--path", "https:/made-up@host.example"}, {"--path", "https://host.example/r?token=made-up"}},
		"--from":      {{"--from", "made-up@host.example/r"}, {"--from=made-up@host.example/r"}, {"--from", "made-up@b=https://host.example/r"}},
		"--checker":   {{"--checker", "name=" + bad}},
		"--param":     {{"--param", "name=" + bad}},
	}
	for _, name := range links {
		flag := "--" + name
		for _, link := range []string{"https://host.example/x?id=3", "https://host.example/x#c4", "https://host.example/@team", "someone@host.example",
			"https://host.example: the page is down", "https://host.example (ask a@b.example)", "see " + bad, "https://localhost:3000, see", "https://localhost:3000.", "https://localhost:3000; and (https://localhost:3000)!"} {
			taken = append(taken, []string{flag, link}, []string{flag + "=" + link})
		}
		refused[flag] = append(refused[flag], []string{flag, bad}, []string{flag + "=" + bad}, []string{flag, bad + "?id=3"}, []string{flag, "https://made-up@host.example is it"},
			[]string{flag, "https://someone:made-up, see"}, []string{flag, "https://someone:made-up@host.example."})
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
