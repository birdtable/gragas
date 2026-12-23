package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/model"
)

// notShown stands where an address is left out.
const notShown = "(not shown)"

// ShownArgs is a run's arguments as its record holds them, and whether an
// address is left out: as typed, but for what model.SecretFault refuses of
// the value of a --from, and of any word, or value after an = in it, that
// begins as a URL does. A list of init (listAt) is judged at each of its commas
// too, and kept up to the first address refused. A word that only mentions a URL
// is kept whole. args is not changed.
func ShownArgs(args []string) (shown []string, left bool) {
	const flag = "--from"
	shown = slices.Clone(args)
	before := ""
	for i, a := range args {
		at := urlAt(a)
		switch {
		case before == flag:
			at = 0
		case strings.HasPrefix(a, flag+"="):
			at = len(flag) + 1
		}
		if at >= 0 && model.SecretFault(a[at:]) != "" {
			shown[i], left = a[:at]+notShown, true
		} else if name, list, ok := strings.Cut(a, "="); ok && listAt(name, list) >= 0 {
			shown[i], left = a[:len(name)+1+listAt(name, list)]+notShown, true
		} else if at := listAt(before, a); at >= 0 {
			shown[i], left = a[:at]+notShown, true
		}
		before = a
	}
	return shown, left
}

// listAt is where in list, the value of flag, the first address starts that
// model.SecretFault refuses, or -1: for the flags of init that take a list cut at
// its commas, and -1 for any other. An address runs to the end of the list, as its
// login may hold a comma, and a piece may stand in quotes.
func listAt(flag, list string) int {
	if flag != "--parts" && flag != "--kinds" && flag != "--tools" {
		return -1
	}
	for at := 0; ; {
		rest := strings.TrimLeft(list[at:], " \t\"")
		from := len(list) - len(rest)
		if url := urlAt(rest); url >= 0 && model.SecretFault(rest[url:]) != "" {
			return from + url
		}
		comma := strings.IndexByte(rest, ',')
		if comma < 0 {
			return -1
		}
		at = from + comma + 1
	}
}

// ShownWord is a word a person typed as an answer repeats it: as ShownArgs
// holds it.
func ShownWord(word string) string {
	shown, _ := ShownArgs([]string{word})
	return shown[0]
}

// noAddress is an *UnknownRule for a rule, a path or an entry asked for by an
// address that ShownArgs leaves out, which none of them is, and nil for any
// other.
func noAddress(asked ...string) error {
	if shown, left := ShownArgs(asked); left {
		return &UnknownRule{Asked: strings.Join(shown, " ")}
	}
	return nil
}

// urlAt is where the URL that word begins with starts, or -1 for none: at its
// first letter, or after names that each end in an =, as in
// --checker=name=https://host. Dashes before it are passed over, for an address
// typed as a flag, and one slash or backslash after the scheme's colon is
// enough, as a browser takes it. Two of either kind with no scheme before them
// begin one as well. A path at a drive or at a server reads as one too, and
// model.SecretFault says whether it has a fault.
func urlAt(word string) int {
	const (
		space   = " \t\r\n"
		slashes = `/\`
	)
	for at := 0; ; {
		rest := word[at:]
		url := strings.TrimLeft(rest, space+"-")
		if scheme, after, ok := strings.Cut(url, ":"); ok && isScheme(scheme) && strings.IndexAny(after, slashes) == 0 ||
			len(url)-len(strings.TrimLeft(url, slashes)) >= 2 {
			return at + len(rest) - len(url)
		}
		name, _, ok := strings.Cut(rest, "=")
		if !ok || strings.ContainsAny(name, space+":/") {
			return -1
		}
		at += len(name) + 1
	}
}

// isScheme is whether s is a URL's scheme: a letter, then letters, digits, +,
// . and -.
func isScheme(s string) bool {
	letter := func(r rune) bool { return 'a' <= r|0x20 && r|0x20 <= 'z' }
	return s != "" && letter(rune(s[0])) && strings.IndexFunc(s, func(r rune) bool {
		return !letter(r) && (r < '0' || r > '9') && !strings.ContainsRune("+.-", r)
	}) < 0
}
