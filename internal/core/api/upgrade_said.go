package coreapi

import (
	"errors"
	"github.com/birdtable/gragas/internal/model"
	"strconv"
	"strings"

	"github.com/birdtable/gragas/internal/apply"
	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/pluginbundle"
	"github.com/birdtable/gragas/internal/port"
)

// sayer is a word as upgrade may say it, asked before the word is quoted or cut
// into a sentence: a name is not found behind an escape. A nil one leaves it.
type sayer func(string) string

func (s sayer) say(word string) string {
	if s == nil {
		return word
	}
	return s(word)
}

// upgradeWord is memberSaid for upgrade's words, which name installed builds
// by their paths: the "@" that opens a package's scope there is no login, nor
// is a word that is such a package's name (scopedName). A path in a text with an
// address in it is read as it stands.
func upgradeWord(names *format.Names, text string) string {
	read := text
	if !strings.Contains(read, "://") {
		read = strings.ReplaceAll(read, "node_modules/@", "node_modules/")
	}
	plain, decoded, let := withoutScoped(read)
	// a word let through is spared model.SecretFault alone: the text is still
	// read by what stands beside the word, as typed and as the word decodes.
	// Where the decoded text tells a login, none of it is said: memberSaid
	// reads the typed one, and would hide only what that one tells. As for
	// hideLogins, the words that stand for a login tell of none
	tells := func(text string) bool { return tellsLogin(strings.ReplaceAll(text, loginNotShown, "x")) }
	if let && tells(decoded) {
		return loginNotShown
	}
	if _, hid := hideLogins(plain); hid || let && tells(read) {
		return memberSaid(names, text)
	}
	return names.Mask(text)
}

// withoutScoped is text twice with each word that scopedName lets through
// replaced, as a plain word in plain and as it decodes, without its "@", in
// decoded, and whether there was such a word. No word after one that opens a
// password is let through, as a space may have cut the password there.
func withoutScoped(text string) (plain, decoded string, let bool) {
	var one, other strings.Builder
	cut := false
	for rest := text; rest != ""; {
		word, gap := rest, ""
		rest = ""
		if i := strings.IndexAny(word, wordGaps); i >= 0 {
			word, gap, rest = word[:i], word[i:i+1], word[i+1:]
		}
		cut = cut || opensPassword(word)
		as, said := word, word
		if !cut && scopedName(word) {
			read, _ := percentDecoded(word)
			as, said, let = "x", read[1:], true
		}
		one.WriteString(as + gap)
		other.WriteString(said + gap)
	}
	return one.String(), other.String(), let
}

// scopedName is whether word is a name under a package's scope that can hold no
// login: as typed and percent-decoded once it opens with "@", a name and a
// slash, and past that "@" holds only what scopedMarks and ASCII letters and
// digits spell: typed a "%" too, decoded a space. Every other mark hides it, a
// second "@", ":", "?", "=" and each that parts a command line among them. A
// word that cannot be decoded, or still holds a "%" when it is, is not one.
func scopedName(word string) bool {
	decoded, ok := percentDecoded(word)
	// one still written with a "%" was written twice, and is not read through
	return ok && !strings.Contains(decoded, "%") &&
		scopeSpelled(word, scopedMarks+"%") && scopeSpelled(decoded, scopedMarks+" ")
}

// scopedMarks are the marks a name under a package's scope is let to hold.
const scopedMarks = "._-~+/#"

// scopeSpelled is whether word opens with "@", a name and a slash, and past
// the "@" holds only ASCII letters, digits and marks.
func scopeSpelled(word, marks string) bool {
	scope, _, slashed := strings.Cut(word, "/")
	if !slashed || len(scope) < 2 || scope[0] != '@' {
		return false
	}
	return !strings.ContainsFunc(word[1:], func(r rune) bool {
		letterOrDigit := 'a' <= r && r <= 'z' || 'A' <= r && r <= 'Z' || '0' <= r && r <= '9'
		return !letterOrDigit && !strings.ContainsRune(marks, r)
	})
}

// percentDecoded is word with each "%" and its two hex digits read as the byte
// they write, and whether every "%" of it is so followed.
func percentDecoded(word string) (string, bool) {
	var out strings.Builder
	for i := 0; i < len(word); i++ {
		if word[i] != '%' {
			out.WriteByte(word[i])
			continue
		}
		if i+2 >= len(word) {
			return "", false
		}
		b, err := strconv.ParseUint(word[i+1:i+3], 16, 8)
		if err != nil {
			return "", false
		}
		out.WriteByte(byte(b))
		i += 2
	}
	return out.String(), true
}

// saidStop is what command, an upgrade or a switch, ends on as it may be said:
// its sentence and its hint with each login and each name of the list at
// namesFile hidden, its word kept, and so for a refusal beneath it. A line to
// type that would lose a word gives way to the command's help. Nothing to
// upgrade is no refusal, and is left as it is.
func saidStop(owned port.Owned, namesFile string, names *format.Names, command string, err error) error {
	word := func(text string) string { return upgradeWord(names, text) }
	way := func(hint string, advice bool) string {
		said := word(hint)
		if approvalLine(hint) {
			said = names.Mask(hint)
		}
		if !advice && said != hint {
			return command + " --help"
		}
		return said
	}
	if err == nil || errors.Is(err, ErrNothingToUpgrade) {
		return err
	}
	if stop, ok := errors.AsType[*upgradeStop](err); ok {
		out := *stop
		out.msg, out.hint = word(stop.msg), way(stop.hint, stop.advice)
		// the plan under the lock hands a stop on whole, its cause with it
		out.cause = saidBeneath(stop.cause, memberSay(names))
		return &out
	}
	if ref, ok := errors.AsType[*apply.RefusedError](err); ok {
		return &apply.RefusedError{Reason: word(ref.Reason), Hint: way(ref.Hint, ref.Advice), Advice: ref.Advice}
	}
	if nr, ok := errors.AsType[*apply.NotReadyError](err); ok {
		return &apply.NotReadyError{Reason: word(nr.Reason), Hint: way(nr.Hint, nr.Advice), Advice: nr.Advice}
	}
	return fetchSaid(owned, namesFile, err)
}

// approvalLine is whether line is the one that approves a plugin (PluginNext):
// the "@" between a plugin's name and its version, each in its closed form, is
// no login.
func approvalLine(line string) bool {
	ref, approves := strings.CutPrefix(line, "gragas plugin approve ")
	name, version, _ := strings.Cut(ref, "@")
	return approves && pluginbundle.NameFormed(name) && pluginbundle.VersionShaped(version)
}

// upgradeEnding is err as the refusal an upgrade ends on, a stop in its own
// words, and whether it is one; any other error is passed on.
func upgradeEnding(err error) (*model.Refusal, bool, error) {
	stop, ok := errors.AsType[*upgradeStop](err)
	if ref, refused := errors.AsType[*apply.RefusedError](err); refused {
		stop, ok = &upgradeStop{word: model.Refused, msg: ref.Reason, wayOn: wayOn{ref.Hint, ref.Advice}}, true
	}
	if nr, notReady := errors.AsType[*apply.NotReadyError](err); notReady {
		stop, ok = &upgradeStop{word: model.NotReady, msg: nr.Reason, wayOn: wayOn{nr.Hint, nr.Advice}}, true
	}
	if !ok {
		return nil, false, err
	}
	// A harness file's refusal may name no line, so status is the hint.
	way := stop.wayOn
	if way.hint == "" {
		way = toType(statusLine)
	}
	return way.refusal(stop.word, stop.msg)
}
