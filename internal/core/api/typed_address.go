package coreapi

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/core/project"
	"github.com/birdtable/gragas/internal/model"
)

// linkFlags are the flags whose value may rightly be a link, with a query or a
// fragment in it: words a person writes for a record, a name that a table of
// the person's own holds, and a value a query reads. The list is closed.
func linkFlags() []string {
	return []string{
		"attribution", "baseline-owner", "decision", "docs-url", "licence", "locator", "owner", "param",
		"presets-licence", "reason", "rejected", "rule-owner", "statement", "text", "ticket", "title", "waiver-owner",
	}
}

// AddressTyped is why the words of a command, argv, go in no plan, record or
// line to paste, "" when they may: one of them is an address that may hold a
// login, or reads as a login with no scheme (BareLogin). A word is judged as
// ShownArgs judges it, but for the value of a flag that may hold a link
// (linkFlags), whose address is refused only for a user or a password before
// its host, wherever it stands. An address further on in any of them is refused
// for a login too (loginTyped). It names the flag and nothing of the value.
func AddressTyped(argv []string) string { return typedIn(argv, loginHeld) }

// AddressRepeated is AddressTyped for a command line that was not understood,
// which writes nothing: an address alone, as the line's own error says the
// rest (BareLogin).
func AddressRepeated(argv []string) string { return typedIn(argv, addressHeld) }

// typedIn is why held takes no word of argv, "" when it takes them all.
func typedIn(argv []string, held func(flag, value string) string) string {
	before := ""
	for _, word := range argv {
		flag, value := "", word
		if name, given, ok := strings.Cut(word, "="); ok && strings.HasPrefix(name, "--") && urlAt(name) < 0 {
			flag, value = name, given
		} else if strings.HasPrefix(before, "--") && !strings.Contains(before, "=") {
			flag = before
		}
		if what := held(flag, value); what != "" {
			if len(flag) <= len("--") || urlAt(flag) >= 0 || holdsLogin(flag) || BareLogin(flag) {
				return "an argument is " + what
			}
			return flag + " is given " + what
		}
		before = word
	}
	return ""
}

// addressFault is what an address given as value, to flag or to none, holds
// that is not shown, "" when it holds nothing of the kind or is no address.
func addressFault(flag, value string) string {
	if !slices.Contains(linkFlags(), strings.TrimPrefix(flag, "--")) {
		if _, left := ShownArgs([]string{flag, value}); !left {
			return ""
		}
		if at := max(urlAt(value), listAt(flag, value)); at >= 0 && flag != "--from" { // a release's source is judged whole
			value = value[at:]
		}
		return model.SecretFault(value)
	}
	at := urlAt(value)
	if at < 0 {
		return ""
	}
	// an address in a sentence ends at a space, and a mark that closes before it
	// is the sentence's, as what follows is
	address, _, _ := strings.Cut(value[at:], " ")
	if !format.AddressLogin(strings.TrimRight(address, ",.;:!)")) {
		return ""
	}
	return addressLogin
}

// fileFault is why a file's name, as a person typed it, may not be shown, ""
// when it may: model.SecretFault, but a name with no colon may hold folders
// that start with an @, as src/@types does.
func fileFault(name string) string {
	if !strings.Contains(name, ":") {
		name = strings.ReplaceAll(name, "/@", "/")
	}
	return model.SecretFault(name)
}

// ShownFile is the name of a file or a folder a person typed, as a refusal
// repeats it: as typed, but for one that fileFault refuses.
func ShownFile(name string) string {
	if fileFault(name) != "" {
		return notShown
	}
	return name
}

// ShownPieces is pieces, some of the pieces all that a typed value was cut in,
// as an answer repeats them: as they are where every one of all is letters,
// digits, hyphens, dots, underscores and slashes alone, and else one word for
// the lot. A cut address is no address any more, so its pieces are judged by
// their letters: the piece that holds its colon or its @ hides them all.
func ShownPieces(pieces, all []string) []string {
	plain := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("-._/", r)
	}
	for _, piece := range all {
		if strings.ContainsFunc(strings.TrimSpace(piece), func(r rune) bool { return !plain(r) }) {
			return []string{notShown}
		}
	}
	return pieces
}

// ShownTags is ShownPieces for tags as a pin writes them: the colon between a
// dimension and its name hides nothing. A second colon, an @ or a name that
// begins with a slash still hides them all.
func ShownTags(pieces, all []string) []string {
	judged := make([]string, len(all))
	for i, tag := range all {
		judged[i] = tag
		if dimension, name, ok := strings.Cut(strings.TrimSpace(tag), ":"); ok && dimension != "" && name != "" && !strings.HasPrefix(name, "/") {
			judged[i] = dimension + "." + name
		}
	}
	return ShownPieces(pieces, judged)
}

// typedFile is what a refusal calls the file name, as typedFolder does a
// folder, and what it says of an error of the tree: the error, or for a name
// that is not shown its cause alone.
func typedFile(name string) (called string, cause func(error) error) {
	fault := fileFault(name)
	if fault == "" {
		return name, func(err error) error { return err }
	}
	return "(not shown: it " + fault + "; name a file here, never an address)", project.CauseOf
}

// FolderTyped is a word a command knows to be a folder, as a person typed it:
// what an answer calls it, and whether that is the word itself (shownFolder).
// A line to type holds no word that is not: AddressTyped reads a word of any
// kind, and finds a login only in one that begins as a URL does.
func FolderTyped(dir string) (name string, typed bool) {
	name = shownFolder(dir)
	return name, name == dir
}

// FolderUnkept is why the folder dir, as a person typed it, goes in no plan, no
// record and no history, "" when it may. It is judged as a file's name is, so a
// folder below one that starts with an @ is kept (fileFault).
func FolderUnkept(dir string) string {
	if fault := fileFault(dir); fault != "" {
		return "the folder " + fault + ", so it is not shown: name a folder here, never an address" + byFullPath("folder", dir)
	}
	return ""
}

// FileUnkept is the same of the file name given to flag, which it names.
func FileUnkept(flag, name string) string {
	if fault := fileFault(name); fault != "" {
		return "the file of " + flag + " " + fault + ", so it is not shown: name a file here, never an address" + byFullPath("file", name)
	}
	return ""
}

// byFullPath is the way out for a folder or a file, what, that is refused for a
// mark in its own name, as ../c# is: its full path is judged as a path. It is
// "" for a name that starts as a full path does, which has none.
func byFullPath(what, name string) string {
	if strings.HasPrefix(name, "/") || strings.HasPrefix(name, `\\`) {
		return ""
	}
	return "; for a " + what + " with such a name, give its full path"
}

// KeptArgs is argv as a record holds it, and whether a folder is left out: the
// value of each of flags, and each word that is one of folders, is left out
// where FolderUnkept refuses it, and any other word or value where it holds a
// login (holdsLogin, BareLogin, sayNoLogin). A name with a colon in it is no
// flag's, so that word is judged whole. argv is not changed.
func KeptArgs(argv, flags, folders []string) (kept []string, left bool) {
	kept = slices.Clone(argv)
	before := ""
	for i, word := range argv {
		at, folder := 0, false
		name, _, given := strings.Cut(word, "=")
		switch {
		case slices.Contains(flags, before), slices.Contains(folders, word):
			folder = true
		case given && slices.Contains(flags, name):
			at, folder = len(name)+1, true
		case given && strings.HasPrefix(name, "--") && !strings.Contains(name, ":"):
			at = len(name) + 1
		}
		if unkept(word[at:], folder) {
			kept[i], left = word[:at]+notShown, true
		}
		before = word
	}
	return kept, left
}

// unkept says whether no run record holds text: a folder is judged as
// FolderUnkept says it, any other word by the login it holds.
func unkept(text string, folder bool) bool {
	if folder {
		return FolderUnkept(text) != ""
	}
	// the user of a release's ssh address is no login
	source := strings.HasPrefix(text, "ssh://") && model.SecretFault(text) == ""
	return !source && holdsLogin(text) || BareLogin(text) || sayNoLogin(text) != text
}
