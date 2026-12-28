package coreapi

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/birdtable/gragas/internal/core/format"
	"github.com/birdtable/gragas/internal/model"
)

// wordsHidden stands where the database's own words are left out.
const wordsHidden = "the database's words may repeat an address that holds a user or a password before its host, so they are not shown"

// outOfTime is the refusal of q, which err says its time limit ended: in the
// store's words where it gave some.
func outOfTime(q model.QueryAsk, err error) *model.QueryRefused {
	why := "the query ran longer than a query may"
	if stop, ok := errors.AsType[*model.QueryStopped](err); ok {
		why = shownWhy(q, stop.Why)
	}
	return &model.QueryRefused{Err: context.DeadlineExceeded, Msg: why}
}

// shownWhy is why, what the store says of q when it stopped it, as a refusal
// says it: as it is, or the database's kind of error alone where its words may
// repeat a login. The database quotes a value, a row or a piece of the query,
// and a piece may be cut where no @ is left to know a login by, so what was
// typed is judged too. A limit's words are gragas's own, name no kind and quote
// nothing.
func shownWhy(q model.QueryAsk, why string) string {
	kind, _, found := strings.Cut(why, ": ")
	if !found || !strings.HasSuffix(kind, " Error") || strings.ContainsFunc(kind, func(r rune) bool { return r != ' ' && (r|0x20 < 'a' || r|0x20 > 'z') }) {
		kind = ""
	}
	switch {
	case !textLogin(why) && (kind == "" || !typedLogin(q)):
		return why
	case kind == "":
		return wordsHidden
	}
	return kind + ": " + wordsHidden
}

// typedLogin says whether the SELECT of q, or a value given to it by name,
// holds a login, with a scheme before it or with none. A value is judged as one
// word too.
func typedLogin(q model.QueryAsk) bool {
	return textLogin(q.SQL) || slices.ContainsFunc(q.Params, func(p model.QueryParam) bool { return textLogin(p.Value) || saysLogin(p.Value) })
}

// textLogin says whether a login stands in text, a SELECT or a sentence, with a
// scheme before it or with none. One with none is known by its word alone, as
// sayNoLogin knows it: a colon and an @ of two words are no login.
func textLogin(text string) bool { return holdsLogin(text) || sayNoLogin(text) != text }

// holdsLogin says whether an address with a user or a password before its host
// stands anywhere in text. An address is known by the colon and the slash after
// its scheme, as the scheme itself may be cut off. Its host ends at a space, a
// slash, a query or a fragment. A quote ends it too, but for an @ after the
// quote, as a login may hold one. A host that has a colon with a number or
// nothing after it may be a user and the start of a password that holds one of
// those marks (pastLogins).
func holdsLogin(text string) bool {
	past := pastLogins{after: len(text) + 1, at: -1}
	for {
		_, after, found := strings.Cut(text, ":")
		if !found {
			return false
		}
		text = after
		host := strings.TrimLeft(after, `/\`)
		if host == after {
			continue
		}
		rest := host
		if end := strings.IndexAny(host, "/\\?# \t\r\n\v\f"); end >= 0 {
			host = host[:end]
		}
		if strings.Contains(host, "@") || past.login(host, rest) || strings.HasPrefix(after, "//") && userHoldsBackslash(rest) {
			return true
		}
		if quote := strings.IndexAny(host, "'\"`"); quote >= 0 {
			host = host[:quote]
		}
		if format.AddressLogin("https://" + strings.TrimRight(host, ",.;:!)>")) {
			return true
		}
	}
}

// userHoldsBackslash says whether an @ stands in rest before its first slash,
// query, fragment or space: a user may be written with a backslash.
func userHoldsBackslash(rest string) bool {
	if end := strings.IndexAny(rest, "/?# \t\r\n\v\f"); end >= 0 {
		rest = rest[:end]
	}
	return strings.Contains(rest, "@")
}

// pastLogins holds, for the word now read, the last @ in it that a host
// follows, so that a word of many addresses is looked through once. Both are
// lengths up to the end of the text: after of what follows the word, and at of
// what follows that @, -1 where the word has none.
type pastLogins struct{ after, at int }

// login says whether the login of an address stands past where its host seemed
// to end: authority is what stands there, and rest all that follows the scheme.
// Only an authority with a colon and a number, or nothing, after it may be the
// start of a password, and only an @ with a host after it, in the same word,
// ends one: a scoped package or a folder's name after an @ is none. Each rest
// asked about starts after the one before it.
func (p *pastLogins) login(authority, rest string) bool {
	_, port, found := strings.Cut(authority[strings.LastIndex(authority, "]")+1:], ":")
	if !found || strings.Trim(port, "0123456789") != "" {
		return false
	}
	if len(rest) < p.after {
		p.read(rest)
	}
	return p.at >= 0 && p.at < len(rest)
}

// read looks through the word rest starts in, from its end.
func (p *pastLogins) read(rest string) {
	word := rest
	if end := strings.IndexAny(word, " \t\r\n\v\f"); end >= 0 {
		word = word[:end]
	}
	p.after, p.at = len(rest)-len(word), -1
	for end := len(word); ; {
		at := strings.LastIndexByte(word[:end], '@')
		if at < 0 {
			return
		}
		if namesHost(word[at+1 : end]) {
			p.at = len(rest) - at - 1
			return
		}
		end = at
	}
}

// namesHost says whether text starts as a host does: localhost, an address in
// brackets, a name with a dot whose last part starts with a letter, four
// numbers, or any name with a port.
func namesHost(text string) bool {
	if strings.HasPrefix(text, "[") {
		return true
	}
	name, after := text, ""
	if end := strings.IndexAny(text, "/\\?#:'\"`,;)"); end >= 0 {
		name, after = text[:end], text[end:]
	}
	name = strings.TrimRight(name, ".")
	if name == "" {
		return false
	}
	if name == "localhost" || len(after) > 1 && after[0] == ':' && '0' <= after[1] && after[1] <= '9' {
		return true
	}
	parts := strings.Split(name, ".")
	last := parts[len(parts)-1]
	if len(parts) == 4 && strings.Trim(name, "0123456789.") == "" {
		return true
	}
	return len(parts) > 1 && last != "" && 'a' <= last[0]|0x20 && last[0]|0x20 <= 'z'
}
