package coreapi

import (
	"slices"
	"strings"
)

// quoteMarks are the marks that part a word from what a sentence puts around it.
const quoteMarks = "\"'`"

// sayNoLogin is text, a sentence of a run, with each login in it hidden
// (saysLogin) and every other word as it is. A login between quote marks is
// hidden without them, and one that holds a mark or an escape with the whole
// word around it. Where a login's password was cut by a space, a mail address as
// its user or not, what follows is the rest of it, and the whole text is hidden.
// What is no secret where one could stand (noSecretAt) is read as none.
func sayNoLogin(text string) string {
	if !strings.Contains(text, ":") {
		return text
	}
	return wordsNoLogin(text)
}

// linesNoLogin is text with sayNoLogin laid on each of its lines, so a password
// cut by a space hides the line it stands in and no other.
func linesNoLogin(text string) string {
	if !strings.Contains(text, ":") {
		return text
	}
	var said strings.Builder
	for line := range strings.SplitAfterSeq(text, "\n") {
		words, ended := strings.CutSuffix(line, "\n")
		said.WriteString(sayNoLogin(words))
		if ended {
			said.WriteByte('\n')
		}
	}
	return said.String()
}

// wordsNoLogin is sayNoLogin, each word of text judged. Every login has a colon.
func wordsNoLogin(text string) string {
	var said strings.Builder
	rest := text
	for word := range strings.FieldsSeq(text) {
		space, after, _ := strings.Cut(rest, word)
		shown, cut := wordNoLogin(word)
		if cut {
			return loginNotShown
		}
		said.WriteString(space + shown)
		rest = after
	}
	return said.String() + rest
}

// wordNoLogin is word, which holds no white space, with a login in it hidden,
// and whether that login ends at the word's end with its password cut.
func wordNoLogin(word string) (shown string, cut bool) {
	var said strings.Builder
	for rest := word; rest != ""; {
		piece, mark := rest, ""
		rest = ""
		if i := strings.IndexAny(piece, quoteMarks); i >= 0 {
			piece, mark, rest = piece[:i], piece[i:i+1], piece[i+1:]
		}
		if judged := withoutNoSecret(piece); saysLogin(judged) || saysLogin(unescaped(judged)) {
			cut = cut || !strings.Contains(piece, "@") || opensNoPort(judged)
			piece = loginNotShown
		}
		said.WriteString(piece + mark)
	}
	if !strings.ContainsAny(word, quoteMarks) {
		return said.String(), cut
	}
	if marksLogin(unescaped(strings.ReplaceAll(said.String(), loginNotShown, ""))) {
		return loginNotShown, cut
	}
	return said.String(), cut
}

// opensNoPort says whether the host after the last @ of an address, in word, is
// followed by a colon that opens what is no port: the @ is the user's own then,
// and what the colon opens is the start of a password. A number and a variable
// alone are ports.
func opensNoPort(word string) bool {
	word = strings.ReplaceAll(word, `\`, "")
	if at := strings.LastIndex(word, "://"); at >= 0 {
		word = word[at+len("://"):]
	} else if _, after, found := strings.Cut(word, ":/"); found {
		word = after
	}
	if end := strings.IndexAny(word, "/?#"); end >= 0 {
		word = word[:end]
	}
	at := strings.LastIndex(word, "@")
	if at < 0 {
		return false
	}
	host := word[at+1:]
	if strings.HasPrefix(host, "[") { // an address of numbers has colons of its own
		host = host[strings.Index(host, "]")+1:]
	}
	_, port, _ := strings.Cut(host, ":")
	port, _, _ = strings.Cut(port, ":")
	port = strings.TrimRight(port, ",.;!)>")
	if name, found := strings.CutPrefix(port, "$"); found {
		if braced, open := strings.CutPrefix(name, "{"); open {
			if name, found = strings.CutSuffix(braced, "}"); !found {
				return true
			}
		}
		return strings.TrimFunc(name, inName) != ""
	}
	return strings.Trim(port, "0123456789") != ""
}

// withoutNoSecret is word as it is judged: without what stands where a user or a
// password does and is none (noSecretAt).
func withoutNoSecret(word string) string {
	var kept strings.Builder
	lastAt := strings.LastIndexByte(word, '@')
	for i := 0; i < len(word); {
		if n := noSecretAt(word, i, i < lastAt); n > 0 {
			i += n
			continue
		}
		kept.WriteByte(word[i])
		i++
	}
	return kept.String()
}

// noSecretAt is how many bytes of word at i are no secret where one could stand:
// the opening of a plant marker; a mail address's scheme; the user of an ssh
// address with no password, the account a host serves a repository from, which a
// source may name; and a port that a variable gives, where no @ is left in the
// word: what the colon opens may then be a password.
func noSecretAt(word string, i int, atLeft bool) int {
	const marker, mail, ssh = "@@plant:", "mailto:", "ssh://"
	before, rest := word[:i], word[i:]
	switch {
	case strings.HasPrefix(rest, marker):
		return len(marker)
	case len(rest) >= len(mail) && strings.EqualFold(rest[:len(mail)], mail) && nameEnd(before) == 0:
		return len(mail)
	case strings.HasSuffix(before, ssh) && nameEnd(strings.TrimSuffix(before, ssh)) == 0:
		host := strings.TrimLeftFunc(rest, func(r rune) bool { return inName(r) || r == '.' || r == '-' })
		if user := len(rest) - len(host); user > 0 && strings.HasPrefix(host, "@") {
			return user + 1
		}
	case !atLeft && strings.HasPrefix(rest, ":$"):
		return variablePort(before, rest)
	}
	return 0
}

// variablePort is how long the port that opens rest is, a colon and a variable as
// $PORT or ${PORT}, or 0 where before does not end in an address's host.
func variablePort(before, rest string) int {
	host := strings.LastIndexAny(before, "/@:") + 1
	if host == len(before) || !strings.HasSuffix(before[:host], "://") {
		return 0
	}
	name := rest[len(":$"):]
	if braced, found := strings.CutPrefix(name, "{"); found {
		end := strings.IndexAny(braced, "{}")
		if end < 0 || braced[end] == '{' {
			return 0
		}
		return len(":${}") + end
	}
	if n := len(name) - len(strings.TrimLeftFunc(name, inName)); n > 0 {
		return len(":$") + n
	}
	return 0
}

// nameEnd is how many bytes of a name text ends on.
func nameEnd(text string) int { return len(text) - len(strings.TrimRightFunc(text, inName)) }

// inName is whether r may stand in the name of a variable or a scheme.
func inName(r rune) bool {
	return r == '_' || '0' <= r && r <= '9' || 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'
}

// marksLogin is whether a login that holds a quote mark stands in word. A word
// that is a JSON text is parted where a quote mark opens or closes a value, so no
// key and no value beside it is read as a user, and each part is judged without
// what is no secret in it.
func marksLogin(word string) bool {
	parted := []byte(word)
	for i := 0; i+1 < len(parted); i++ {
		if one, two := parted[i], parted[i+1]; isMark(two) && strings.IndexByte(":,([{", one) >= 0 || isMark(one) && strings.IndexByte(":,)]}", two) >= 0 {
			parted[i], parted[i+1] = ' ', ' '
			i++
		}
	}
	return slices.ContainsFunc(strings.Fields(string(parted)), func(part string) bool { return saysLogin(withoutNoSecret(part)) })
}

func isMark(sign byte) bool { return strings.IndexByte(quoteMarks, sign) >= 0 }

// unescaped is word with each escape of a quoted text as one sign: a backslash
// and a quote as they are, and x for a sign by its number, since only its place
// counts.
func unescaped(word string) string {
	var said strings.Builder
	for i := 0; i < len(word); i++ {
		sign, n := escapeAt(word[i:])
		said.WriteByte(sign)
		i += n
	}
	return said.String()
}

// escapeAt is the sign that text opens on, and how many bytes past the first its
// escape takes: none where it opens on no escape.
func escapeAt(text string) (sign byte, more int) {
	if text[0] != '\\' || len(text) == 1 {
		return text[0], 0
	}
	if strings.IndexByte(`\`+quoteMarks, text[1]) >= 0 {
		return text[1], 1
	}
	digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[text[1]]
	if digits == 0 || len(text) < 2+digits || strings.Trim(text[2:2+digits], "0123456789abcdefABCDEF") != "" {
		return text[0], 0
	}
	return 'x', 1 + digits
}
