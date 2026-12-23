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
		"baseline-owner", "decision", "docs-url", "licence", "owner", "param", "presets-licence",
		"reason", "rule-owner", "statement", "ticket", "waiver-owner",
	}
}

// AddressTyped is why the words of a command, argv, go in no plan, record or
// line to paste, "" when they may: one of them is an address that may hold a
// login. A word is judged as ShownArgs judges it, but for the value of a flag
// that may hold a link (linkFlags), which is refused only for a user or a
// password before its host. It names the flag and nothing of the value.
func AddressTyped(argv []string) string {
	before := ""
	for _, word := range argv {
		flag, value := "", word
		if name, given, ok := strings.Cut(word, "="); ok && strings.HasPrefix(name, "--") && urlAt(name) < 0 {
			flag, value = name, given
		} else if strings.HasPrefix(before, "--") && !strings.Contains(before, "=") {
			flag = before
		}
		if why := addressFault(flag, value); why != "" {
			if len(flag) <= len("--") || urlAt(flag) >= 0 || holdsLogin(flag) {
				return "an argument is an address that " + why + ", so it is not shown"
			}
			return flag + " is given an address that " + why + ", so it is not shown"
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
	return "holds a user or a password before its host"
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
// where FolderUnkept refuses it. argv is not changed.
func KeptArgs(argv, flags, folders []string) (kept []string, left bool) {
	kept = slices.Clone(argv)
	for i, word := range argv {
		at := -1
		name, _, given := strings.Cut(word, "=")
		switch {
		case i > 0 && slices.Contains(flags, argv[i-1]), slices.Contains(folders, word):
			at = 0
		case given && slices.Contains(flags, name):
			at = len(name) + 1
		}
		if at >= 0 && FolderUnkept(word[at:]) != "" {
			kept[i], left = word[:at]+notShown, true
		}
	}
	return kept, left
}
