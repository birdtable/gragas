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
			if len(flag) <= len("--") || urlAt(flag) >= 0 {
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
		if at := urlAt(value); at >= 0 && flag != "--from" { // a release's source is judged whole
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
