package coreapi

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// whyNotShown stands where a reason would repeat a word that is not shown.
const whyNotShown = "the reason is not shown, since it would repeat a name of the names list or a login"

// commandShown is a command of the project's as a row says it, empty where it
// may hold a login and only its place is told. The list goes over the raw
// text: once cut or escaped, a name is not found again. It goes over it a
// second time with its spaces joined, as the row joins them.
func commandShown(names *format.Names, text string) string {
	if holdsLoginWord(text) {
		return ""
	}
	return names.Mask(strings.Join(strings.Fields(names.Mask(text)), " "))
}

// sayBy is commandShown over one names list, as the tier table's rows take it.
func sayBy(names *format.Names) func(text string) string {
	return func(text string) string { return commandShown(names, text) }
}

// whyShown is a reason as a row says it, hidden whole where it, or one of the
// raw texts it quotes cut or escaped, holds a word that is not shown.
func whyShown(names *format.Names, why string, quoted ...string) string {
	hides := func(text string) bool { return commandShown(names, text) != strings.Join(strings.Fields(text), " ") }
	if hides(why) || slices.ContainsFunc(quoted, hides) {
		return whyNotShown
	}
	return model.Shown(why)
}

// wordGaps are the characters that part a text's words.
const wordGaps = " \t\r\n\"'`"

// holdsLoginWord is whether a command may hold a login: a word that
// model.SecretFault refuses, one that names a login, a user and password after
// a user option, or the word login or sshpass. It fails to the safe side: a
// version after an @ counts too. It is no scan: a login with nothing to name
// it, as a bare word, in a webhook's path or joined to its option (mysql
// -pzq1x, which reads as make -p4 does), is not told.
func holdsLoginWord(text string) bool {
	return slices.ContainsFunc(splitAt(text, wordGaps), func(w string) bool { return model.SecretFault(w) != "" }) || tellsLogin(text)
}

// tellsLogin is every reading of holdsLoginWord but model.SecretFault's.
func tellsLogin(text string) bool {
	before := ""
	// A user is read both before and after the word is parted further: the one
	// finds ${CI_USER}:pass, the other a user in escaped quotes or a list.
	for _, w := range splitAt(text, wordGaps) {
		low := strings.ToLower(w)
		if givesUser(low, before) {
			return true
		}
		before = low
	}
	words := splitAt(strings.ToLower(text), wordGaps+";&|()<>{},\\")
	for i, w := range words {
		before, after := "", ""
		if i > 0 {
			before = words[i-1]
		}
		if i+1 < len(words) {
			after = words[i+1]
		}
		if program := path.Base(w); program == "login" || program == "sshpass" || givesUser(w, before) || namesLogin(w, before, after) {
			return true
		}
	}
	return false
}

func splitAt(text, chars string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune(chars, r) })
}

// namesLogin is whether a word, in lower case, names a login: an option, a
// variable, a header, a setting or a key by its name. Where the word holds an =,
// which a value may hold too, each piece that ends at an = or a colon is a name
// (--header=X-Key:); where it holds a colon alone, only what stands before the
// first is, so that npm run test:auth names none. The short names count only as
// a name's last part: they are in many a plain word.
func namesLogin(w, before, after string) bool {
	if strings.Contains(w, "_auth") || strings.Contains(w, "_password") {
		return true
	}
	pieces, named := []string{w}, strings.HasPrefix(w, "-") || strings.HasPrefix(after, ":") || slices.Contains([]string{"-h", "--header", "set"}, before)
	if strings.Contains(w, "=") {
		pieces, named = strings.Split(strings.ReplaceAll(w, ":", "="), "="), true
		pieces = pieces[:len(pieces)-1]
	} else if head, _, ok := strings.Cut(w, ":"); ok {
		pieces, named = []string{head}, true
	}
	if !named {
		return false
	}
	return slices.ContainsFunc(pieces, func(name string) bool {
		return slices.Contains([]string{"pass", "pwd", "pat", "key", "login", "sshpass"}, name[strings.LastIndexAny(name, "-_.")+1:]) ||
			slices.ContainsFunc([]string{
				"token", "password", "passwd", "passphrase", "secret", "auth", "credential", "cookie", "api-key", "api_key", "apikey",
			}, func(s string) bool { return strings.Contains(name, s) })
	})
}

// givesUser is whether a word, in lower case, holds a user and a password: a
// colon in it, and an option that takes a user before it or at its start.
func givesUser(w, before string) bool {
	return strings.Contains(w, ":") && (userOption(before) || userOption(w))
}

// userOption is whether a word, in lower case, is an option that takes a user:
// -u, alone or among joined ones, or a long one that ends in user.
func userOption(w string) bool {
	name, _, _ := strings.Cut(w, "=")
	if strings.HasPrefix(name, "--") {
		return strings.HasSuffix(name, "user")
	}
	return strings.HasPrefix(name, "-") && strings.Contains(name, "u")
}
